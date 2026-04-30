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

func TestDependencyGraph_Upstream(t *testing.T) {
	t.Parallel()
	g := NewDependencyGraph()
	g.AddEdge(CausalEdge{FromID: "dep-db", FromType: "dependency", ToID: "queue-a", ToType: "queue", Relation: "depends_on", Weight: 0.8})
	g.AddEdge(CausalEdge{FromID: "queue-a", FromType: "queue", ToID: "queue-b", ToType: "queue", Relation: "feeds_into", Weight: 0.9})

	upstream := g.Upstream("queue-b")
	if len(upstream) != 2 {
		t.Fatalf("expected 2 upstream edges, got %d", len(upstream))
	}
}

func TestCorrelator_AnalyzeRootCause(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()

	now := time.Now().UTC()
	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-dep", IncType: domain.IncidentTypeDependencyFailure,
		Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"queue-a"}, FirstSeenAt: now.Add(-2 * time.Minute),
		Findings: []domain.Finding{{Summary: "DB latency spike", Confidence: 0.9}},
	})
	s.UpsertIncident(ctx, domain.Incident{
		ID: "inc-backlog", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"queue-b"}, FirstSeenAt: now,
		Findings: []domain.Finding{{Summary: "Backlog growing", Confidence: 0.8}},
	})

	g := NewDependencyGraph()
	g.AddEdge(CausalEdge{FromID: "queue-a", FromType: "queue", ToID: "queue-b", ToType: "queue", Relation: "feeds_into", Weight: 0.85})

	c := NewCorrelator(g, s.Queues(), s.Incidents(), 5*time.Minute)
	rc, err := c.AnalyzeRootCause(ctx, "inc-backlog")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rc.Confidence < 0.3 {
		t.Errorf("expected reasonable confidence, got %f", rc.Confidence)
	}
	if rc.IncidentID != "inc-backlog" {
		t.Errorf("expected incident ID inc-backlog, got %s", rc.IncidentID)
	}
}

func TestComputeChainConfidence(t *testing.T) {
	t.Parallel()
	edges := []CausalEdge{
		{Weight: 0.9},
		{Weight: 0.8},
	}
	c := computeChainConfidence(edges)
	if c < 0.5 || c > 1.0 {
		t.Errorf("unexpected confidence %f", c)
	}

	empty := computeChainConfidence(nil)
	if empty != 0 {
		t.Errorf("expected 0 for empty chain, got %f", empty)
	}
}
