// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package graph implements the operational dependency graph and correlation queries.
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

// CausalEdge represents a causal link between two entities in the dependency graph.
type CausalEdge struct {
	FromID   string  `json:"from_id"`
	FromType string  `json:"from_type"`
	ToID     string  `json:"to_id"`
	ToType   string  `json:"to_type"`
	Relation string  `json:"relation"`
	Weight   float64 `json:"weight"`
}

// CausalChain represents a sequence of causal edges leading to an incident.
type CausalChain struct {
	Edges      []CausalEdge `json:"edges"`
	Confidence float64      `json:"confidence"`
}

// RootCause represents the identified root cause of an incident.
type RootCause struct {
	IncidentID   string        `json:"incident_id"`
	EntityID     string        `json:"entity_id"`
	EntityType   string        `json:"entity_type"`
	Summary      string        `json:"summary"`
	Confidence   float64       `json:"confidence"`
	CausalChains []CausalChain `json:"causal_chains"`
	AnalyzedAt   time.Time     `json:"analyzed_at"`
}

// DependencyGraph maintains the operational dependency graph used for
// topological traversal and root cause analysis.
type DependencyGraph struct {
	mu    sync.RWMutex
	edges map[string][]CausalEdge // from_id -> edges
}

// NewDependencyGraph creates an empty dependency graph.
func NewDependencyGraph() *DependencyGraph {
	return &DependencyGraph{edges: make(map[string][]CausalEdge)}
}

// AddEdge adds a causal relationship to the graph.
func (g *DependencyGraph) AddEdge(edge CausalEdge) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.edges[edge.FromID] = append(g.edges[edge.FromID], edge)
}

// Upstream returns all upstream entities reachable from the given entity
// using reverse traversal with cycle detection.
func (g *DependencyGraph) Upstream(entityID string) []CausalEdge {
	g.mu.RLock()
	defer g.mu.RUnlock()

	reverse := make(map[string][]CausalEdge)
	for _, edges := range g.edges {
		for _, e := range edges {
			reverse[e.ToID] = append(reverse[e.ToID], e)
		}
	}

	visited := make(map[string]bool)
	var result []CausalEdge
	var walk func(id string)
	walk = func(id string) {
		if visited[id] {
			return
		}
		visited[id] = true
		for _, e := range reverse[id] {
			result = append(result, e)
			walk(e.FromID)
		}
	}
	walk(entityID)
	return result
}

// Correlator links incidents within configurable time windows and performs
// root cause analysis using the dependency graph.
type Correlator struct {
	graph     *DependencyGraph
	queues    store.QueueStore
	incidents store.IncidentStore
	window    time.Duration
}

// NewCorrelator creates a correlator with the given time window.
func NewCorrelator(graph *DependencyGraph, queues store.QueueStore, incidents store.IncidentStore, window time.Duration) *Correlator {
	if window <= 0 {
		window = 5 * time.Minute
	}
	return &Correlator{graph: graph, queues: queues, incidents: incidents, window: window}
}

// AnalyzeRootCause performs root cause analysis for a given incident by
// correlating temporally-related incidents and traversing upstream dependencies.
func (c *Correlator) AnalyzeRootCause(ctx context.Context, incidentID string) (*RootCause, error) {
	incident, err := c.incidents.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, fmt.Errorf("graph: get incident: %w", err)
	}

	allIncidents, err := c.incidents.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		return nil, fmt.Errorf("graph: list incidents: %w", err)
	}

	correlated := c.findCorrelatedIncidents(incident, allIncidents)

	// Build edges from correlated incidents (queue dependencies)
	for _, inc := range correlated {
		for _, srcQ := range inc.QueueIDs {
			for _, dstQ := range incident.QueueIDs {
				if srcQ != dstQ {
					c.graph.AddEdge(CausalEdge{
						FromID:   srcQ,
						FromType: "queue",
						ToID:     dstQ,
						ToType:   "queue",
						Relation: "temporal_correlation",
						Weight:   0.7,
					})
				}
			}
		}
	}

	// Find upstream root causes via topological traversal
	var chains []CausalChain
	bestConfidence := 0.0
	bestEntityID := ""
	bestEntityType := ""
	bestSummary := ""

	for _, queueID := range incident.QueueIDs {
		upstream := c.graph.Upstream(queueID)
		if len(upstream) > 0 {
			chain := CausalChain{Edges: upstream, Confidence: computeChainConfidence(upstream)}
			chains = append(chains, chain)
			if chain.Confidence > bestConfidence {
				bestConfidence = chain.Confidence
				root := upstream[len(upstream)-1]
				bestEntityID = root.FromID
				bestEntityType = root.FromType
				bestSummary = fmt.Sprintf("%s %s identified as upstream root cause via %s", root.FromType, root.FromID, root.Relation)
			}
		}
	}

	if bestEntityID == "" && len(incident.QueueIDs) > 0 {
		bestEntityID = incident.QueueIDs[0]
		bestEntityType = "queue"
		bestConfidence = 0.5
		bestSummary = fmt.Sprintf("queue %s is the primary affected entity", incident.QueueIDs[0])
	}

	// Check for dependency-induced incidents (latency spikes)
	depChains := c.analyzeDependencyChains(ctx, incident, correlated)
	chains = append(chains, depChains...)
	for _, dc := range depChains {
		if dc.Confidence > bestConfidence {
			bestConfidence = dc.Confidence
			if len(dc.Edges) > 0 {
				root := dc.Edges[len(dc.Edges)-1]
				bestEntityID = root.FromID
				bestEntityType = root.FromType
				bestSummary = fmt.Sprintf("dependency %s caused cascading failure via %s", root.FromID, root.Relation)
			}
		}
	}

	return &RootCause{
		IncidentID:   incidentID,
		EntityID:     bestEntityID,
		EntityType:   bestEntityType,
		Summary:      bestSummary,
		Confidence:   bestConfidence,
		CausalChains: chains,
		AnalyzedAt:   time.Now().UTC(),
	}, nil
}

func (c *Correlator) findCorrelatedIncidents(target domain.Incident, all []domain.Incident) []domain.Incident {
	var correlated []domain.Incident
	windowStart := target.FirstSeenAt.Add(-c.window)
	windowEnd := target.FirstSeenAt.Add(c.window)

	for _, inc := range all {
		if inc.ID == target.ID {
			continue
		}
		if inc.FirstSeenAt.After(windowStart) && inc.FirstSeenAt.Before(windowEnd) {
			correlated = append(correlated, inc)
		}
	}

	sort.Slice(correlated, func(i, j int) bool {
		return correlated[i].FirstSeenAt.Before(correlated[j].FirstSeenAt)
	})
	return correlated
}

func (c *Correlator) analyzeDependencyChains(_ context.Context, incident domain.Incident, correlated []domain.Incident) []CausalChain {
	var chains []CausalChain

	// Look for classic patterns: dependency_failure → backlog_growth → retry_storm
	patternOrder := map[domain.IncidentType]int{
		domain.IncidentTypeDependencyFailure: 0,
		domain.IncidentTypeBacklogGrowth:     1,
		domain.IncidentTypeRetryStorm:        2,
		domain.IncidentTypeStalledQueue:      3,
	}

	ordered := make([]domain.Incident, 0, len(correlated)+1)
	ordered = append(ordered, correlated...)
	ordered = append(ordered, incident)

	sort.Slice(ordered, func(i, j int) bool {
		pi, oki := patternOrder[ordered[i].IncType]
		pj, okj := patternOrder[ordered[j].IncType]
		if !oki {
			pi = 99
		}
		if !okj {
			pj = 99
		}
		return pi < pj
	})

	if len(ordered) >= 2 {
		var edges []CausalEdge
		for i := 0; i < len(ordered)-1; i++ {
			fromQ := ""
			toQ := ""
			if len(ordered[i].QueueIDs) > 0 {
				fromQ = ordered[i].QueueIDs[0]
			}
			if len(ordered[i+1].QueueIDs) > 0 {
				toQ = ordered[i+1].QueueIDs[0]
			}
			if fromQ == "" || toQ == "" {
				continue
			}
			edges = append(edges, CausalEdge{
				FromID:   fromQ,
				FromType: "queue",
				ToID:     toQ,
				ToType:   "queue",
				Relation: fmt.Sprintf("%s_causes_%s", ordered[i].IncType, ordered[i+1].IncType),
				Weight:   0.6,
			})
		}
		if len(edges) > 0 {
			chains = append(chains, CausalChain{
				Edges:      edges,
				Confidence: computeChainConfidence(edges),
			})
		}
	}

	return chains
}

func computeChainConfidence(edges []CausalEdge) float64 {
	if len(edges) == 0 {
		return 0
	}
	confidence := 1.0
	for _, e := range edges {
		confidence *= e.Weight
	}
	// Shorter chains are more confident
	lengthPenalty := 1.0 / (1.0 + float64(len(edges)-1)*0.1)
	return confidence * lengthPenalty
}
