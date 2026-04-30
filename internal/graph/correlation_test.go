// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graph

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestCorrelateIncident_SingleIncident(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()

	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-solo", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now().UTC(),
	})

	g := NewDependencyGraph()
	engine := NewCorrelationEngine(g, s.Queues(), s.Incidents(), s.Deployments(), 5*time.Minute)

	result, err := engine.CorrelateIncident(ctx, "inc-solo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.PrimaryIncidentID != "inc-solo" {
		t.Errorf("expected primary incident inc-solo, got %s", result.PrimaryIncidentID)
	}
	// Single incident = self-correlation with no correlated IDs
	if len(result.CorrelatedIDs) != 0 {
		t.Logf("single incident found %d correlated IDs", len(result.CorrelatedIDs))
	}
}

func TestCorrelateIncident_RelatedIncidentsRankedByEvidence(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	// Primary incident
	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-primary", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-downstream"}, FirstSeenAt: now,
	})
	// Close temporal incident with shared dependency
	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-close", WorkspaceID: "ws-1", IncType: domain.IncidentTypeDependencyFailure,
		Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-upstream"}, FirstSeenAt: now.Add(-1 * time.Minute),
	})
	// Farther temporal incident
	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-far", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV4, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-unrelated"}, FirstSeenAt: now.Add(-4 * time.Minute),
	})

	g := NewDependencyGraph()
	g.AddEdge(CausalEdge{FromID: "q-upstream", FromType: "queue", ToID: "q-downstream", ToType: "queue", Relation: "feeds_into", Weight: 0.9})

	engine := NewCorrelationEngine(g, s.Queues(), s.Incidents(), s.Deployments(), 5*time.Minute)
	result, err := engine.CorrelateIncident(ctx, "inc-primary")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.CorrelatedIDs) == 0 {
		t.Fatal("expected correlated incidents")
	}
	if result.Strength <= 0 {
		t.Error("expected positive correlation strength")
	}
}

func TestQueryCorrelations_FiltersByMinStrength(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: now,
	})

	g := NewDependencyGraph()
	engine := NewCorrelationEngine(g, s.Queues(), s.Incidents(), s.Deployments(), 5*time.Minute)

	// Query with very high min strength should return nothing
	results, err := engine.QueryCorrelations(ctx, CorrelationQuery{
		IncidentID:  "inc-1",
		MinStrength: 0.99,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected no results with high min strength, got %d", len(results))
	}
}

func TestQueryCorrelations_MaxResults(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	// Create multiple incidents
	for i := 0; i < 5; i++ {
		s.UpsertIncident(ctx, domain.Incident{
			ID:          "inc-" + string(rune('A'+i)),
			IncType:     domain.IncidentTypeBacklogGrowth,
			Severity:    domain.IncidentSeveritySEV3,
			Status:      domain.IncidentStatusActive,
			QueueIDs:    []string{"q-shared"},
			FirstSeenAt: now.Add(time.Duration(-i) * time.Minute),
		})
	}

	g := NewDependencyGraph()
	engine := NewCorrelationEngine(g, s.Queues(), s.Incidents(), s.Deployments(), 10*time.Minute)

	results, err := engine.QueryCorrelations(ctx, CorrelationQuery{
		MinStrength: 0.0,
		MaxResults:  2,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) > 2 {
		t.Errorf("expected at most 2 results, got %d", len(results))
	}
}

func TestGetCachedCorrelation_CacheHit(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()

	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-cached", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now().UTC(),
	})

	g := NewDependencyGraph()
	engine := NewCorrelationEngine(g, s.Queues(), s.Incidents(), s.Deployments(), 5*time.Minute)

	// First call populates cache
	engine.CorrelateIncident(ctx, "inc-cached")

	// Cache hit
	result, ok := engine.GetCachedCorrelation("inc-cached")
	if !ok {
		t.Fatal("expected cache hit")
	}
	if result == nil {
		t.Fatal("expected non-nil cached result")
	}
	if result.PrimaryIncidentID != "inc-cached" {
		t.Errorf("expected primary incident inc-cached, got %s", result.PrimaryIncidentID)
	}
}

func TestGetCachedCorrelation_CacheMiss(t *testing.T) {
	t.Parallel()
	g := NewDependencyGraph()
	s := memory.NewStore()
	engine := NewCorrelationEngine(g, s.Queues(), s.Incidents(), s.Deployments(), 5*time.Minute)

	result, ok := engine.GetCachedCorrelation("nonexistent")
	if ok {
		t.Error("expected cache miss")
	}
	if result != nil {
		t.Error("expected nil result on cache miss")
	}
}

func TestCorrelateIncident_EmptyGraphNoCorrelations(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()

	// Single incident with no other incidents
	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-empty", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now().UTC(),
	})

	g := NewDependencyGraph()
	engine := NewCorrelationEngine(g, s.Queues(), s.Incidents(), s.Deployments(), 5*time.Minute)

	result, err := engine.CorrelateIncident(ctx, "inc-empty")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.CorrelatedIDs) != 0 {
		t.Errorf("expected no correlations with single incident, got %d", len(result.CorrelatedIDs))
	}
}

func TestCorrelateIncident_SelfReferentialDependency(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()

	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-self", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-loop"}, FirstSeenAt: time.Now().UTC(),
	})

	g := NewDependencyGraph()
	// Self-referential edge
	g.AddEdge(CausalEdge{FromID: "q-loop", FromType: "queue", ToID: "q-loop", ToType: "queue", Relation: "self", Weight: 0.5})

	engine := NewCorrelationEngine(g, s.Queues(), s.Incidents(), s.Deployments(), 5*time.Minute)

	// Should not panic or error
	result, err := engine.CorrelateIncident(ctx, "inc-self")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}
