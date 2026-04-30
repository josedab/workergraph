// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graph

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// CorrelationResult represents a set of correlated incidents.
type CorrelationResult struct {
	ID                string               `json:"id"`
	PrimaryIncidentID string               `json:"primary_incident_id"`
	CorrelatedIDs     []string             `json:"correlated_ids"`
	Strength          float64              `json:"strength"`
	CorrelationType   string               `json:"correlation_type"` // "temporal", "causal", "shared_dependency"
	EvidenceChain     []CorrelationEvidence `json:"evidence_chain"`
	RootCauseGuess    string               `json:"root_cause_guess,omitempty"`
	Confidence        float64              `json:"confidence"`
	AnalyzedAt        time.Time            `json:"analyzed_at"`
}

// CorrelationEvidence represents a piece of evidence in a correlation chain.
type CorrelationEvidence struct {
	Type        string  `json:"type"` // "temporal_proximity", "shared_queue", "causal_edge", "deployment"
	Description string  `json:"description"`
	Weight      float64 `json:"weight"`
	SourceID    string  `json:"source_id"`
	TargetID    string  `json:"target_id"`
}

// CorrelationQuery represents a query for incident correlations.
type CorrelationQuery struct {
	IncidentID  string        `json:"incident_id,omitempty"`
	TimeWindow  time.Duration `json:"time_window,omitempty"`
	MinStrength float64       `json:"min_strength,omitempty"`
	MaxResults  int           `json:"max_results,omitempty"`
}

// CorrelationEngine links concurrent anomalies across queue systems
// using temporal proximity, causal graph analysis, and shared dependency detection.
type CorrelationEngine struct {
	mu          sync.RWMutex
	graph       *DependencyGraph
	queues      store.QueueStore
	incidents   store.IncidentStore
	deployments store.DeploymentStore
	window      time.Duration
	cache       map[string]*CorrelationResult
}

// NewCorrelationEngine creates a correlation engine.
func NewCorrelationEngine(graph *DependencyGraph, queues store.QueueStore, incidents store.IncidentStore, deployments store.DeploymentStore, window time.Duration) *CorrelationEngine {
	if window <= 0 {
		window = 5 * time.Minute
	}
	return &CorrelationEngine{
		graph:       graph,
		queues:      queues,
		incidents:   incidents,
		deployments: deployments,
		window:      window,
		cache:       make(map[string]*CorrelationResult),
	}
}

// CorrelateIncident analyzes correlations for a specific incident.
func (ce *CorrelationEngine) CorrelateIncident(ctx context.Context, incidentID string) (*CorrelationResult, error) {
	incident, err := ce.incidents.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, fmt.Errorf("correlation: get incident: %w", err)
	}

	allIncidents, err := ce.incidents.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		return nil, fmt.Errorf("correlation: list incidents: %w", err)
	}

	now := time.Now().UTC()
	var evidence []CorrelationEvidence
	var correlatedIDs []string

	// 1. Temporal proximity analysis
	temporalCorrelated := ce.findTemporalCorrelations(incident, allIncidents)
	for _, tc := range temporalCorrelated {
		correlatedIDs = append(correlatedIDs, tc.ID)
		proximity := ce.window - absTimeDiff(incident.FirstSeenAt, tc.FirstSeenAt)
		weight := float64(proximity) / float64(ce.window)
		if weight < 0 {
			weight = 0
		}
		evidence = append(evidence, CorrelationEvidence{
			Type:        "temporal_proximity",
			Description: fmt.Sprintf("incident %s occurred within %s of target (%s)", tc.ID, absTimeDiff(incident.FirstSeenAt, tc.FirstSeenAt), tc.IncType),
			Weight:      weight,
			SourceID:    tc.ID,
			TargetID:    incidentID,
		})
	}

	// 2. Shared dependency detection
	sharedDeps := ce.findSharedDependencies(incident, temporalCorrelated)
	for _, sd := range sharedDeps {
		evidence = append(evidence, sd)
	}

	// 3. Causal graph traversal
	causalEvidence := ce.analyzeCausalLinks(incident, temporalCorrelated)
	evidence = append(evidence, causalEvidence...)

	// 4. Deployment correlation
	if ce.deployments != nil {
		deployEvidence := ce.findDeploymentCorrelation(ctx, incident)
		evidence = append(evidence, deployEvidence...)
	}

	// Compute overall correlation strength
	strength := computeCorrelationStrength(evidence)
	rootCause := ce.inferRootCause(incident, temporalCorrelated, evidence)

	// Deduplicate correlated IDs
	correlatedIDs = uniqueStringsSlice(correlatedIDs)

	result := &CorrelationResult{
		ID:                fmt.Sprintf("corr_%s_%d", incidentID, now.UnixNano()),
		PrimaryIncidentID: incidentID,
		CorrelatedIDs:     correlatedIDs,
		Strength:          strength,
		CorrelationType:   ce.dominantCorrelationType(evidence),
		EvidenceChain:     evidence,
		RootCauseGuess:    rootCause,
		Confidence:        strength,
		AnalyzedAt:        now,
	}

	ce.mu.Lock()
	ce.cache[incidentID] = result
	ce.mu.Unlock()

	return result, nil
}

// QueryCorrelations returns correlations matching the query.
func (ce *CorrelationEngine) QueryCorrelations(ctx context.Context, query CorrelationQuery) ([]CorrelationResult, error) {
	if query.IncidentID != "" {
		result, err := ce.CorrelateIncident(ctx, query.IncidentID)
		if err != nil {
			return nil, err
		}
		if result != nil && result.Strength >= query.MinStrength {
			return []CorrelationResult{*result}, nil
		}
		return nil, nil
	}

	// Analyze all active incidents
	incidents, err := ce.incidents.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		return nil, fmt.Errorf("correlation: list incidents: %w", err)
	}

	var results []CorrelationResult
	for _, inc := range incidents {
		if inc.Status == domain.IncidentStatusResolved {
			continue
		}
		result, err := ce.CorrelateIncident(ctx, inc.ID)
		if err != nil {
			continue
		}
		if result != nil && result.Strength >= query.MinStrength && len(result.CorrelatedIDs) > 0 {
			results = append(results, *result)
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Strength > results[j].Strength
	})

	if query.MaxResults > 0 && len(results) > query.MaxResults {
		results = results[:query.MaxResults]
	}

	return results, nil
}

// GetCachedCorrelation returns a previously computed correlation result.
func (ce *CorrelationEngine) GetCachedCorrelation(incidentID string) (*CorrelationResult, bool) {
	ce.mu.RLock()
	defer ce.mu.RUnlock()
	r, ok := ce.cache[incidentID]
	return r, ok
}

func (ce *CorrelationEngine) findTemporalCorrelations(target domain.Incident, all []domain.Incident) []domain.Incident {
	windowStart := target.FirstSeenAt.Add(-ce.window)
	windowEnd := target.FirstSeenAt.Add(ce.window)

	var correlated []domain.Incident
	for _, inc := range all {
		if inc.ID == target.ID {
			continue
		}
		if inc.Status == domain.IncidentStatusResolved {
			continue
		}
		if inc.FirstSeenAt.After(windowStart) && inc.FirstSeenAt.Before(windowEnd) {
			correlated = append(correlated, inc)
		}
	}

	sort.Slice(correlated, func(i, j int) bool {
		return absTimeDiff(target.FirstSeenAt, correlated[i].FirstSeenAt) <
			absTimeDiff(target.FirstSeenAt, correlated[j].FirstSeenAt)
	})
	return correlated
}

func (ce *CorrelationEngine) findSharedDependencies(target domain.Incident, correlated []domain.Incident) []CorrelationEvidence {
	var evidence []CorrelationEvidence

	targetQueues := make(map[string]bool)
	for _, q := range target.QueueIDs {
		targetQueues[q] = true
	}

	for _, inc := range correlated {
		for _, q := range inc.QueueIDs {
			if targetQueues[q] {
				evidence = append(evidence, CorrelationEvidence{
					Type:        "shared_queue",
					Description: fmt.Sprintf("incidents %s and %s share queue %s", target.ID, inc.ID, q),
					Weight:      0.8,
					SourceID:    inc.ID,
					TargetID:    target.ID,
				})
			}
		}
	}

	return evidence
}

func (ce *CorrelationEngine) analyzeCausalLinks(target domain.Incident, correlated []domain.Incident) []CorrelationEvidence {
	var evidence []CorrelationEvidence

	for _, queueID := range target.QueueIDs {
		upstream := ce.graph.Upstream(queueID)
		if len(upstream) == 0 {
			continue
		}

		upstreamQueues := make(map[string]bool)
		for _, edge := range upstream {
			upstreamQueues[edge.FromID] = true
		}

		for _, inc := range correlated {
			for _, incQ := range inc.QueueIDs {
				if upstreamQueues[incQ] {
					evidence = append(evidence, CorrelationEvidence{
						Type:        "causal_edge",
						Description: fmt.Sprintf("incident %s on upstream queue %s may cause %s", inc.ID, incQ, target.ID),
						Weight:      0.85,
						SourceID:    inc.ID,
						TargetID:    target.ID,
					})
				}
			}
		}
	}

	return evidence
}

func (ce *CorrelationEngine) findDeploymentCorrelation(ctx context.Context, incident domain.Incident) []CorrelationEvidence {
	var evidence []CorrelationEvidence

	deployments, err := ce.deployments.ListDeployments(ctx)
	if err != nil {
		return evidence
	}

	for _, dep := range deployments {
		timeDiff := absTimeDiff(incident.FirstSeenAt, dep.DeployedAt)
		if timeDiff <= ce.window {
			weight := float64(ce.window-timeDiff) / float64(ce.window)
			evidence = append(evidence, CorrelationEvidence{
				Type:        "deployment",
				Description: fmt.Sprintf("deployment %s (%s) occurred %s before incident", dep.Service, dep.SHA[:minLen(len(dep.SHA), 8)], timeDiff),
				Weight:      weight * 0.7,
				SourceID:    dep.ID,
				TargetID:    incident.ID,
			})
		}
	}

	return evidence
}

func (ce *CorrelationEngine) inferRootCause(target domain.Incident, correlated []domain.Incident, evidence []CorrelationEvidence) string {
	// Find the earliest correlated incident as likely root cause
	var earliest domain.Incident
	for _, inc := range correlated {
		if earliest.ID == "" || inc.FirstSeenAt.Before(earliest.FirstSeenAt) {
			earliest = inc
		}
	}

	// Check for causal edges pointing to a root
	for _, ev := range evidence {
		if ev.Type == "causal_edge" {
			return fmt.Sprintf("upstream dependency issue: %s", ev.Description)
		}
	}

	// Check for deployment correlation
	for _, ev := range evidence {
		if ev.Type == "deployment" {
			return fmt.Sprintf("possible deployment-induced: %s", ev.Description)
		}
	}

	if earliest.ID != "" {
		return fmt.Sprintf("earliest correlated incident: %s (%s) at %s",
			earliest.ID, earliest.IncType, earliest.FirstSeenAt.Format(time.RFC3339))
	}

	return fmt.Sprintf("primary incident on queue(s): %v", target.QueueIDs)
}

func (ce *CorrelationEngine) dominantCorrelationType(evidence []CorrelationEvidence) string {
	typeCounts := make(map[string]float64)
	for _, ev := range evidence {
		typeCounts[ev.Type] += ev.Weight
	}

	bestType := "temporal"
	bestWeight := 0.0
	for t, w := range typeCounts {
		if w > bestWeight {
			bestWeight = w
			bestType = t
		}
	}
	return bestType
}

func computeCorrelationStrength(evidence []CorrelationEvidence) float64 {
	if len(evidence) == 0 {
		return 0
	}
	totalWeight := 0.0
	for _, ev := range evidence {
		totalWeight += ev.Weight
	}
	// Normalize: more evidence = higher strength, capped at 1.0
	normalized := totalWeight / float64(len(evidence))
	// Boost for multiple types of evidence
	types := make(map[string]bool)
	for _, ev := range evidence {
		types[ev.Type] = true
	}
	diversityBonus := float64(len(types)) * 0.05
	result := normalized + diversityBonus
	if result > 1.0 {
		result = 1.0
	}
	return result
}

func absTimeDiff(a, b time.Time) time.Duration {
	d := a.Sub(b)
	if d < 0 {
		return -d
	}
	return d
}

func minLen(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func uniqueStringsSlice(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(values))
	var result []string
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			result = append(result, v)
		}
	}
	sort.Strings(result)
	return result
}
