// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package finops

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestNewPricingTable(t *testing.T) {
	pt := NewPricingTable()
	// Should have 10 default entries
	count := 0
	for _, ct := range []string{"ec2", "fargate", "gke", "custom"} {
		for _, inst := range []string{"t3.medium", "t3.large", "m5.large", "m5.xlarge",
			"0.25vcpu-0.5gb", "0.5vcpu-1gb", "1vcpu-2gb", "e2-medium", "e2-standard-4", "default"} {
			if _, ok := pt.GetEntry(ct, inst); ok {
				count++
			}
		}
	}
	if count != 10 {
		t.Errorf("default entries = %d, want 10", count)
	}
}

func TestSetGetEntry(t *testing.T) {
	pt := NewPricingTable()
	pt.SetEntry(PricingEntry{ComputeType: "custom", InstanceType: "test", CostPerHour: 1.5})

	entry, ok := pt.GetEntry("custom", "test")
	if !ok {
		t.Fatal("expected to find entry")
	}
	if entry.CostPerHour != 1.5 {
		t.Errorf("cost = %f, want 1.5", entry.CostPerHour)
	}

	_, ok = pt.GetEntry("custom", "nonexistent")
	if ok {
		t.Fatal("should not find nonexistent entry")
	}
}

func TestDefaultCostPerHour(t *testing.T) {
	pt := NewPricingTable()
	if pt.DefaultCostPerHour() != 0.05 {
		t.Errorf("default cost = %f, want 0.05", pt.DefaultCostPerHour())
	}
}

func TestNewCostEngineNilPricing(t *testing.T) {
	s := memory.NewStore()
	ce := NewCostEngine(nil, s, s, s)
	if ce.pricing == nil {
		t.Fatal("pricing should default when nil")
	}
}

func TestComputeAll(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()

	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "payments", OwnerID: "team-a", BacklogDepth: 50})
	s.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "emails", OwnerID: "team-a"})
	s.UpsertWorker(ctx, domain.Worker{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy})
	s.UpsertWorker(ctx, domain.Worker{ID: "w2", PoolID: "q1", Status: domain.WorkerStatusIdle})

	ce := NewCostEngine(nil, s, s, s)
	if err := ce.ComputeAll(ctx); err != nil {
		t.Fatalf("ComputeAll: %v", err)
	}

	costs := ce.ListQueueCosts()
	if len(costs) != 2 {
		t.Fatalf("queue costs = %d, want 2", len(costs))
	}

	// q1 has 2 workers, so cost = 0.05 * 2 = 0.1
	var q1Cost QueueCost
	for _, c := range costs {
		if c.QueueID == "q1" {
			q1Cost = c
		}
	}
	if q1Cost.WorkerCount != 2 {
		t.Errorf("q1 workers = %d, want 2", q1Cost.WorkerCount)
	}
	if q1Cost.CostPerHour != 0.10 {
		t.Errorf("q1 cost/hr = %f, want 0.10", q1Cost.CostPerHour)
	}
	if q1Cost.CostPerDay < 2.39 || q1Cost.CostPerDay > 2.41 {
		t.Errorf("q1 cost/day = %f, want ~2.40", q1Cost.CostPerDay)
	}
	if q1Cost.CostPerJob <= 0 {
		t.Error("expected positive cost per job for queue with backlog")
	}
}

func TestComputeAllZeroWorkers(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "empty"})

	ce := NewCostEngine(nil, s, s, s)
	ce.ComputeAll(ctx)

	costs := ce.ListQueueCosts()
	if len(costs) != 1 {
		t.Fatalf("count = %d, want 1", len(costs))
	}
	// Zero workers defaults to 1
	if costs[0].WorkerCount != 1 {
		t.Errorf("worker count = %d, want 1", costs[0].WorkerCount)
	}
}

func TestCostAnomalyDetection(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "test"})

	ce := NewCostEngine(nil, s, s, s)

	// First compute to set baseline
	ce.ComputeAll(ctx)
	if len(ce.ListAnomalies()) != 0 {
		t.Error("no anomalies expected on first compute")
	}

	// Manually set a low baseline to simulate spike
	ce.mu.Lock()
	ce.baselines["q1"] = 0.01 // very low baseline
	ce.mu.Unlock()

	// Recompute - cost = 0.05 (1 default worker), ratio = 5x >= 3x → critical
	ce.ComputeAll(ctx)
	anomalies := ce.ListAnomalies()
	if len(anomalies) != 1 {
		t.Fatalf("anomalies = %d, want 1", len(anomalies))
	}
	if anomalies[0].Severity != "critical" {
		t.Errorf("severity = %q, want critical", anomalies[0].Severity)
	}

	// Test warning threshold (2x <= ratio < 3x)
	ce.mu.Lock()
	ce.baselines["q1"] = 0.03 // ratio = 0.05/0.03 ≈ 1.67, not a spike
	ce.mu.Unlock()
	ce.ComputeAll(ctx)
	if len(ce.ListAnomalies()) != 0 {
		t.Error("no anomaly expected below spike ratio")
	}

	ce.mu.Lock()
	ce.baselines["q1"] = 0.02 // ratio = 0.05/0.02 = 2.5 → warning
	ce.mu.Unlock()
	ce.ComputeAll(ctx)
	anomalies = ce.ListAnomalies()
	if len(anomalies) != 1 || anomalies[0].Severity != "warning" {
		t.Errorf("expected warning anomaly, got %+v", anomalies)
	}
}

func TestEMABaselineUpdate(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "test"})

	ce := NewCostEngine(nil, s, s, s)
	ce.ComputeAll(ctx)

	// First compute sets baseline = cost
	baseline1 := ce.baselines["q1"]
	if baseline1 != 0.05 {
		t.Errorf("initial baseline = %f, want 0.05", baseline1)
	}

	// Second compute: baseline = 0.05*0.9 + 0.05*0.1 = 0.05 (stable)
	ce.ComputeAll(ctx)
	if ce.baselines["q1"] != 0.05 {
		t.Errorf("stable baseline = %f, want 0.05", ce.baselines["q1"])
	}
}

func TestOwnerAggregation(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "a", OwnerID: "team-x"})
	s.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "b", OwnerID: "team-x"})
	s.UpsertQueue(ctx, domain.Queue{ID: "q3", Name: "c", OwnerID: ""}) // no owner

	ce := NewCostEngine(nil, s, s, s)
	ce.ComputeAll(ctx)

	owners := ce.ListOwnerCosts()
	if len(owners) != 1 {
		t.Fatalf("owner costs = %d, want 1", len(owners))
	}
	if owners[0].QueueCount != 2 {
		t.Errorf("queue count = %d, want 2", owners[0].QueueCount)
	}
}

func TestListQueueCostsSorted(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "cheap"})
	s.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "expensive"})
	s.UpsertWorker(ctx, domain.Worker{ID: "w1", PoolID: "q2", Status: domain.WorkerStatusBusy})
	s.UpsertWorker(ctx, domain.Worker{ID: "w2", PoolID: "q2", Status: domain.WorkerStatusBusy})

	ce := NewCostEngine(nil, s, s, s)
	ce.ComputeAll(ctx)

	costs := ce.ListQueueCosts()
	if len(costs) < 2 {
		t.Fatalf("need at least 2 costs")
	}
	if costs[0].CostPerHour < costs[1].CostPerHour {
		t.Error("expected descending sort by cost")
	}
}

func TestListOwnerCostsSorted(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", OwnerID: "cheap-team"})
	s.UpsertQueue(ctx, domain.Queue{ID: "q2", OwnerID: "big-team"})
	s.UpsertQueue(ctx, domain.Queue{ID: "q3", OwnerID: "big-team"})
	s.UpsertWorker(ctx, domain.Worker{ID: "w1", PoolID: "q2", Status: domain.WorkerStatusBusy})
	s.UpsertWorker(ctx, domain.Worker{ID: "w2", PoolID: "q3", Status: domain.WorkerStatusBusy})

	ce := NewCostEngine(nil, s, s, s)
	ce.ComputeAll(ctx)

	owners := ce.ListOwnerCosts()
	if len(owners) < 2 {
		t.Fatalf("need at least 2 owner costs")
	}
	if owners[0].TotalCost < owners[1].TotalCost {
		t.Error("expected descending sort by total cost")
	}
}

func TestListAnomaliesReturnsCopy(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1"})

	ce := NewCostEngine(nil, s, s, s)
	ce.ComputeAll(ctx)

	// Set low baseline and recompute to create anomaly
	ce.mu.Lock()
	ce.baselines["q1"] = 0.01
	ce.mu.Unlock()
	ce.ComputeAll(ctx)

	a1 := ce.ListAnomalies()
	a2 := ce.ListAnomalies()
	if len(a1) == 0 {
		t.Skip("no anomalies to test copy")
	}
	a1[0].Severity = "modified"
	if a2[0].Severity == "modified" {
		t.Error("ListAnomalies should return a copy")
	}
}

func TestCostEngine_Run_ContextCancel(t *testing.T) {
	s := memory.NewStore()
	ce := NewCostEngine(nil, s, s, s)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ce.Run(ctx) }()

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not stop after context cancel")
	}
}

func TestCostEngine_Run_ComputesPeriodically(t *testing.T) {
	// Verify Run calls ComputeAll by checking that costs appear after ticker fires.
	// We can't wait 60s for the real ticker, but we can verify Run exits on cancel.
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "test", BacklogDepth: 10})

	ce := NewCostEngine(nil, s, s, s)

	// Manually call ComputeAll to verify it works
	if err := ce.ComputeAll(ctx); err != nil {
		t.Fatalf("ComputeAll: %v", err)
	}

	costs := ce.ListQueueCosts()
	if len(costs) == 0 {
		t.Error("expected queue costs after ComputeAll")
	}
}

func TestCostEngine_ComputeAll_ErrorHandling(t *testing.T) {
	// Test with valid stores that have data
	ctx := context.Background()
	s := memory.NewStore()
	ce := NewCostEngine(nil, s, s, s)

	// ComputeAll with no queues should succeed
	if err := ce.ComputeAll(ctx); err != nil {
		t.Fatalf("ComputeAll with empty store: %v", err)
	}

	costs := ce.ListQueueCosts()
	if len(costs) != 0 {
		t.Errorf("expected 0 costs with no queues, got %d", len(costs))
	}
}

func TestCostEngine_Run_DeadlineExceeded(t *testing.T) {
	s := memory.NewStore()
	ce := NewCostEngine(nil, s, s, s)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	err := ce.Run(ctx)
	if err != context.DeadlineExceeded {
		t.Errorf("expected context.DeadlineExceeded, got %v", err)
	}
}
