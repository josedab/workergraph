// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graph

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestDependencyDiscovery_CorrelationIDs(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q-orders", Name: "orders"}))
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q-payments", Name: "payments"}))

	// Jobs sharing correlation IDs across queues
	for i := 0; i < 5; i++ {
		corrID := "txn-100"
		require.NoError(t, store.UpsertJob(ctx, domain.Job{
			ID: "j-order-" + string(rune('0'+i)), QueueID: "q-orders",
			CorrelationID: corrID, CreatedAt: time.Now().Add(-time.Duration(10-i) * time.Second),
		}))
		require.NoError(t, store.UpsertJob(ctx, domain.Job{
			ID: "j-pay-" + string(rune('0'+i)), QueueID: "q-payments",
			CorrelationID: corrID, CreatedAt: time.Now().Add(-time.Duration(5-i) * time.Second),
		}))
	}

	dd := NewDependencyDiscovery(store.Jobs(), store.Queues())
	deps, err := dd.DiscoverFromCorrelationIDs(ctx)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(deps) == 0 {
		t.Fatal("expected at least 1 dependency")
	}

	allDeps := dd.GetDependencies()
	if len(allDeps) != len(deps) {
		t.Fatal("GetDependencies mismatch")
	}
}

func TestDependencyDiscovery_ManualDependency(t *testing.T) {
	t.Parallel()
	dd := NewDependencyDiscovery(nil, nil)
	dd.AddManualDependency(DiscoveredDependency{
		FromQueueID: "q1", ToQueueID: "q2", Confidence: 1.0,
	})
	deps := dd.GetDependencies()
	if len(deps) != 1 {
		t.Fatalf("expected 1 dependency, got %d", len(deps))
	}
	if deps[0].Evidence != "manual" {
		t.Fatal("expected manual evidence")
	}
}

func TestHealthPropagator_HealthyQueues(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", Status: domain.QueueStatusHealthy}))
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "payments", Status: domain.QueueStatusHealthy}))

	hp := NewHealthPropagator(store.Queues())
	deps := []DiscoveredDependency{
		{FromQueueID: "q1", ToQueueID: "q2", Confidence: 0.9},
	}

	hm, err := hp.ComputeHealthMap(ctx, deps)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	if len(hm.Nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(hm.Nodes))
	}
	for _, n := range hm.Nodes {
		if n.DirectHealth != HealthStatusHealthy {
			t.Fatalf("expected healthy for %s, got %s", n.QueueName, n.DirectHealth)
		}
	}
}

func TestHealthPropagator_UpstreamFailure(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", Status: domain.QueueStatusStalled, RiskScore: 0.9, RetryRate: 0.6}))
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "payments", Status: domain.QueueStatusHealthy}))

	hp := NewHealthPropagator(store.Queues())
	deps := []DiscoveredDependency{
		{FromQueueID: "q1", ToQueueID: "q2", Confidence: 0.9},
	}

	hm, err := hp.ComputeHealthMap(ctx, deps)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}

	// Find payments node - should have degraded propagated health
	for _, n := range hm.Nodes {
		if n.QueueID == "q2" {
			if n.PropagatedHealth == HealthStatusHealthy {
				t.Fatalf("downstream should not be healthy when upstream is stalled, got %s (score: %.2f)", n.PropagatedHealth, n.HealthScore)
			}
		}
	}
}

func TestBlastRadius(t *testing.T) {
	t.Parallel()
	downstream := map[string][]string{
		"q1": {"q2", "q3"},
		"q2": {"q4"},
	}
	radius := computeBlastRadius("q1", downstream, make(map[string]bool))
	if radius != 3 {
		t.Fatalf("expected blast radius 3, got %d", radius)
	}
}

func TestSplitEdgeKey(t *testing.T) {
	t.Parallel()
	parts := splitEdgeKey("q1->q2")
	if len(parts) != 2 || parts[0] != "q1" || parts[1] != "q2" {
		t.Fatalf("unexpected parts: %v", parts)
	}

	parts = splitEdgeKey("invalid")
	if parts != nil {
		t.Fatal("expected nil for invalid key")
	}
}
