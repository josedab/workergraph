// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestCircuitBreaker_Allow(t *testing.T) {
	cb := NewCircuitBreaker(3)
	for i := 0; i < 3; i++ {
		if err := cb.Allow(); err != nil {
			t.Fatalf("expected allow on attempt %d, got: %v", i, err)
		}
	}
	if err := cb.Allow(); err == nil {
		t.Error("expected rate limit error")
	}
}

func TestCircuitBreaker_Trip(t *testing.T) {
	cb := NewCircuitBreaker(10)
	cb.Trip("test failure")
	if err := cb.Allow(); err == nil {
		t.Error("expected tripped error")
	}
	cb.Reset()
	if err := cb.Allow(); err != nil {
		t.Fatalf("expected allow after reset, got: %v", err)
	}
}

func TestApprovalGate(t *testing.T) {
	gate := NewApprovalGate()
	gate.RequestApproval("plan-1", Action{Type: "pause_queue", Target: "q1"}, "high")

	if gate.IsApproved("plan-1") {
		t.Error("should not be approved yet")
	}

	pending := gate.ListPending()
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending, got %d", len(pending))
	}

	if err := gate.Approve("plan-1", "admin@test.com"); err != nil {
		t.Fatalf("approve failed: %v", err)
	}

	if !gate.IsApproved("plan-1") {
		t.Error("should be approved")
	}

	if err := gate.Approve("nonexistent", "admin"); err == nil {
		t.Error("expected error for nonexistent plan")
	}
}

func TestEngine_DryRun(t *testing.T) {
	s := memory.NewStore()
	engine := NewEngine(s.Remediations(), s.Audit())
	engine.RegisterExecutor(NewGenericExecutor(domain.TechnologySidekiq))

	plan := domain.RemediationPlan{
		ID: "plan-test", IncidentID: "inc-1", RiskLevel: domain.RiskLevelLow,
		Status: "approved",
		Steps: []domain.RemediationStep{
			{Step: 1, Action: "pause_queue", Target: "queue-a"},
		},
		CreatedAt: time.Now().UTC(),
	}

	results, err := engine.ExecutePlan(context.Background(), plan, true)
	if err != nil {
		t.Fatalf("dry run failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].DryRun {
		t.Error("expected dry run flag")
	}
}

func TestEngine_HighRiskRequiresApproval(t *testing.T) {
	s := memory.NewStore()
	engine := NewEngine(s.Remediations(), s.Audit())

	plan := domain.RemediationPlan{
		ID: "plan-critical", IncidentID: "inc-1", RiskLevel: domain.RiskLevelCritical,
		Steps: []domain.RemediationStep{
			{Step: 1, Action: "restart_worker_pool", Target: "pool-1"},
		},
		CreatedAt: time.Now().UTC(),
	}

	_, err := engine.ExecutePlan(context.Background(), plan, false)
	if err == nil {
		t.Error("expected approval required error")
	}
}

func TestGenericExecutor(t *testing.T) {
	exec := NewGenericExecutor(domain.TechnologySidekiq)
	if exec.Technology() != domain.TechnologySidekiq {
		t.Errorf("expected sidekiq, got %s", exec.Technology())
	}

	result, err := exec.Execute(context.Background(), Action{Type: "pause_queue", Target: "q1"}, false)
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if !result.Success {
		t.Error("expected success")
	}

	rollResult, err := exec.Rollback(context.Background(), Action{Type: "pause_queue", Target: "q1"})
	if err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
	if !rollResult.Success {
		t.Error("expected rollback success")
	}
}
