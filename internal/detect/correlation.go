// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// CascadeCorrelation describes a relationship between two correlated incidents.
type CascadeCorrelation struct {
	UpstreamIncidentID   string  `json:"upstream_incident_id"`
	DownstreamIncidentID string  `json:"downstream_incident_id"`
	UpstreamQueueIDs     []string `json:"upstream_queue_ids"`
	DownstreamQueueIDs   []string `json:"downstream_queue_ids"`
	Score                float64 `json:"score"`
	CascadeType          string  `json:"cascade_type"`
	Explanation          string  `json:"explanation"`
}

// RootCauseResult summarizes the root cause analysis for a set of incidents.
type RootCauseResult struct {
	RootIncidentID string               `json:"root_incident_id"`
	RootQueueIDs   []string             `json:"root_queue_ids"`
	Cascades       []CascadeCorrelation `json:"cascades"`
	Confidence     float64              `json:"confidence"`
	Summary        string               `json:"summary"`
}

// CorrelationEngine analyzes cross-queue anomalies to identify cascading
// failures and root causes. It examines temporal patterns, queue
// dependencies, and incident co-occurrence to surface correlated events.
type CorrelationEngine struct {
	mu              sync.RWMutex
	queues          store.QueueStore
	incidents       store.IncidentStore
	workers         store.WorkerStore
	correlationWindow time.Duration
	// queueDeps maps downstream queue IDs to upstream queue IDs
	queueDeps       map[string][]string
}

// NewCorrelationEngine creates a new cross-queue correlation engine.
func NewCorrelationEngine(queues store.QueueStore, incidents store.IncidentStore, workers store.WorkerStore) *CorrelationEngine {
	return &CorrelationEngine{
		queues:            queues,
		incidents:         incidents,
		workers:           workers,
		correlationWindow: 10 * time.Minute,
		queueDeps:         make(map[string][]string),
	}
}

// RegisterDependency records that downstream depends on upstream.
func (ce *CorrelationEngine) RegisterDependency(upstream, downstream string) {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	deps := ce.queueDeps[downstream]
	for _, d := range deps {
		if d == upstream {
			return
		}
	}
	ce.queueDeps[downstream] = append(deps, upstream)
}

// AnalyzeIncidents examines all active incidents and finds cascading failure patterns.
func (ce *CorrelationEngine) AnalyzeIncidents(ctx context.Context) ([]CascadeCorrelation, error) {
	incidents, err := ce.incidents.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		return nil, fmt.Errorf("correlation: list incidents: %w", err)
	}

	active := make([]domain.Incident, 0, len(incidents))
	for _, inc := range incidents {
		if inc.Status != domain.IncidentStatusResolved {
			active = append(active, inc)
		}
	}

	if len(active) < 2 {
		return nil, nil
	}

	var correlations []CascadeCorrelation

	// Temporal correlation: incidents occurring close together
	for i := 0; i < len(active); i++ {
		for j := i + 1; j < len(active); j++ {
			corr := ce.correlateIncidentPair(active[i], active[j])
			if corr != nil {
				correlations = append(correlations, *corr)
			}
		}
	}

	sort.Slice(correlations, func(i, j int) bool {
		return correlations[i].Score > correlations[j].Score
	})

	return correlations, nil
}

// FindRootCause analyzes a specific incident and traces upstream to find the root cause.
func (ce *CorrelationEngine) FindRootCause(ctx context.Context, incidentID string) (*RootCauseResult, error) {
	target, err := ce.incidents.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, fmt.Errorf("correlation: get incident: %w", err)
	}

	incidents, err := ce.incidents.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		return nil, fmt.Errorf("correlation: list incidents: %w", err)
	}

	// Find all related incidents
	var related []domain.Incident
	for _, inc := range incidents {
		if inc.ID == incidentID || inc.Status == domain.IncidentStatusResolved {
			continue
		}
		timeDiff := math.Abs(target.FirstSeenAt.Sub(inc.FirstSeenAt).Seconds())
		if timeDiff <= ce.correlationWindow.Seconds() {
			related = append(related, inc)
		}
	}

	if len(related) == 0 {
		return &RootCauseResult{
			RootIncidentID: incidentID,
			RootQueueIDs:   target.QueueIDs,
			Confidence:     0.5,
			Summary:        fmt.Sprintf("Isolated incident on %s - no correlated events found", strings.Join(target.QueueIDs, ", ")),
		}, nil
	}

	// Score each related incident as a potential root cause
	type candidate struct {
		incident domain.Incident
		score    float64
	}
	var candidates []candidate
	for _, inc := range related {
		score := ce.rootCauseScore(target, inc)
		candidates = append(candidates, candidate{incident: inc, score: score})
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].score > candidates[j].score
	})

	// Build cascade chain
	var cascades []CascadeCorrelation
	rootInc := target
	rootScore := 0.5

	if len(candidates) > 0 && candidates[0].score > 0.3 {
		best := candidates[0]
		rootInc = best.incident
		rootScore = best.score

		cascades = append(cascades, CascadeCorrelation{
			UpstreamIncidentID:   best.incident.ID,
			DownstreamIncidentID: incidentID,
			UpstreamQueueIDs:     best.incident.QueueIDs,
			DownstreamQueueIDs:   target.QueueIDs,
			Score:                best.score,
			CascadeType:          ce.classifyCascade(best.incident, target),
			Explanation:          ce.cascadeExplanation(best.incident, target, best.score),
		})
	}

	return &RootCauseResult{
		RootIncidentID: rootInc.ID,
		RootQueueIDs:   rootInc.QueueIDs,
		Cascades:       cascades,
		Confidence:     rootScore,
		Summary:        ce.rootCauseSummary(rootInc, target, cascades),
	}, nil
}

func (ce *CorrelationEngine) correlateIncidentPair(a, b domain.Incident) *CascadeCorrelation {
	timeDiff := math.Abs(a.FirstSeenAt.Sub(b.FirstSeenAt).Seconds())
	if timeDiff > ce.correlationWindow.Seconds() {
		return nil
	}

	score := ce.pairCorrelationScore(a, b)
	if score < 0.2 {
		return nil
	}

	// Determine direction: the earlier incident is upstream
	upstream, downstream := a, b
	if b.FirstSeenAt.Before(a.FirstSeenAt) {
		upstream, downstream = b, a
	}

	return &CascadeCorrelation{
		UpstreamIncidentID:   upstream.ID,
		DownstreamIncidentID: downstream.ID,
		UpstreamQueueIDs:     upstream.QueueIDs,
		DownstreamQueueIDs:   downstream.QueueIDs,
		Score:                score,
		CascadeType:          ce.classifyCascade(upstream, downstream),
		Explanation:          ce.cascadeExplanation(upstream, downstream, score),
	}
}

func (ce *CorrelationEngine) pairCorrelationScore(a, b domain.Incident) float64 {
	score := 0.0

	// Temporal proximity (0-0.4)
	timeDiff := math.Abs(a.FirstSeenAt.Sub(b.FirstSeenAt).Seconds())
	maxWindow := ce.correlationWindow.Seconds()
	score += 0.4 * (1.0 - math.Min(timeDiff/maxWindow, 1.0))

	// Same incident type (0.15)
	if a.IncType == b.IncType {
		score += 0.15
	}

	// Queue dependency relationship (0-0.3)
	ce.mu.RLock()
	depScore := ce.queueDepScore(a.QueueIDs, b.QueueIDs)
	ce.mu.RUnlock()
	score += 0.3 * depScore

	// Severity alignment (0-0.15)
	sevDiff := math.Abs(float64(severityRank(a.Severity) - severityRank(b.Severity)))
	if sevDiff <= 1 {
		score += 0.15
	}

	return math.Min(score, 1.0)
}

func (ce *CorrelationEngine) rootCauseScore(target, candidate domain.Incident) float64 {
	score := 0.0

	// Earlier incidents are more likely root causes
	if candidate.FirstSeenAt.Before(target.FirstSeenAt) {
		timeDiff := target.FirstSeenAt.Sub(candidate.FirstSeenAt).Seconds()
		score += 0.4 * (1.0 - math.Min(timeDiff/ce.correlationWindow.Seconds(), 1.0))
	}

	// Higher severity incidents are more likely root causes
	if severityRank(candidate.Severity) < severityRank(target.Severity) {
		score += 0.2
	}

	// Queue dependency
	depScore := ce.queueDepScore(candidate.QueueIDs, target.QueueIDs)
	score += 0.3 * depScore

	// Same workspace suggests correlation
	if candidate.WorkspaceID == target.WorkspaceID && candidate.WorkspaceID != "" {
		score += 0.1
	}

	return math.Min(score, 1.0)
}

func (ce *CorrelationEngine) queueDepScore(upstreamQueues, downstreamQueues []string) float64 {
	for _, dq := range downstreamQueues {
		if deps, ok := ce.queueDeps[dq]; ok {
			for _, dep := range deps {
				for _, uq := range upstreamQueues {
					if dep == uq {
						return 1.0
					}
				}
			}
		}
	}

	// Check for shared workspace prefix as a heuristic
	for _, uq := range upstreamQueues {
		for _, dq := range downstreamQueues {
			if sharedPrefix(uq, dq) {
				return 0.3
			}
		}
	}

	return 0.0
}

func (ce *CorrelationEngine) classifyCascade(upstream, downstream domain.Incident) string {
	if upstream.IncType == domain.IncidentTypeBacklogGrowth &&
		downstream.IncType == domain.IncidentTypeStalledQueue {
		return "backlog_to_stall"
	}
	if upstream.IncType == domain.IncidentTypeRetryStorm {
		return "retry_cascade"
	}
	if upstream.IncType == domain.IncidentTypeDeadLetterSurge {
		return "dlq_overflow"
	}
	if upstream.IncType == downstream.IncType {
		return "parallel_failure"
	}
	return "temporal_correlation"
}

func (ce *CorrelationEngine) cascadeExplanation(upstream, downstream domain.Incident, score float64) string {
	confidence := "Low"
	if score >= 0.7 {
		confidence = "High"
	} else if score >= 0.4 {
		confidence = "Medium"
	}
	return fmt.Sprintf("%s confidence: %s on %s likely caused %s on %s (time delta: %s)",
		confidence,
		upstream.IncType,
		strings.Join(upstream.QueueIDs, ","),
		downstream.IncType,
		strings.Join(downstream.QueueIDs, ","),
		downstream.FirstSeenAt.Sub(upstream.FirstSeenAt).Round(time.Second),
	)
}

func (ce *CorrelationEngine) rootCauseSummary(root, target domain.Incident, cascades []CascadeCorrelation) string {
	if len(cascades) == 0 {
		return fmt.Sprintf("Incident %s appears to be an isolated event affecting %s",
			target.ID, strings.Join(target.QueueIDs, ", "))
	}
	return fmt.Sprintf("Root cause: %s (%s) on %s cascaded to %d downstream incident(s)",
		root.IncType, root.Severity, strings.Join(root.QueueIDs, ", "), len(cascades))
}

func sharedPrefix(a, b string) bool {
	parts_a := strings.SplitN(a, ":", 2)
	parts_b := strings.SplitN(b, ":", 2)
	if len(parts_a) > 0 && len(parts_b) > 0 && parts_a[0] == parts_b[0] && parts_a[0] != "" {
		return true
	}
	return false
}
