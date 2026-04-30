// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package slo

import (
	"context"
	"math"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestNewComputer(t *testing.T) {
	s := memory.NewStore()
	c := NewComputer(s.SLOs(), s)
	if c == nil {
		t.Fatal("expected non-nil computer")
	}
	if c.results == nil || c.budgets == nil {
		t.Fatal("expected initialized maps")
	}
}

func TestComputeAll(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	sloStore := s.SLOs()

	sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-1", QueueID: "q1", Metric: "retry_rate", Target: 0.1, Window: "1h"})
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", RetryRate: 0.05})

	c := NewComputer(sloStore, s)
	if err := c.ComputeAll(ctx); err != nil {
		t.Fatalf("ComputeAll: %v", err)
	}

	sli, ok := c.GetSLI("slo-1")
	if !ok {
		t.Fatal("expected SLI for slo-1")
	}
	if !sli.Compliant {
		t.Error("expected compliant (0.05 <= 0.1)")
	}
	if sli.Value != 0.05 {
		t.Errorf("value = %f, want 0.05", sli.Value)
	}
}

func TestEvaluateMetrics(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	sloStore := s.SLOs()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", RetryRate: 0.3, BacklogDepth: 500, RiskScore: 75.0})

	tests := []struct {
		name      string
		metric    string
		target    float64
		wantValue float64
		compliant bool
	}{
		{"retry_rate compliant", "retry_rate", 0.5, 0.3, true},
		{"retry_rate non-compliant", "retry_rate", 0.1, 0.3, false},
		{"backlog_depth", "backlog_depth", 1000, 500, true},
		{"risk_score", "risk_score", 50, 75.0, false},
		{"unknown metric", "unknown", 10, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sloStore.UpsertSLO(ctx, domain.SLO{ID: "test-slo", QueueID: "q1", Metric: tt.metric, Target: tt.target})
			c := NewComputer(sloStore, s)
			c.ComputeAll(ctx)

			sli, ok := c.GetSLI("test-slo")
			if !ok {
				t.Fatal("expected SLI")
			}
			if sli.Value != tt.wantValue {
				t.Errorf("value = %f, want %f", sli.Value, tt.wantValue)
			}
			if sli.Compliant != tt.compliant {
				t.Errorf("compliant = %v, want %v", sli.Compliant, tt.compliant)
			}
		})
	}
}

func TestEvaluateQueueNotFound(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	sloStore := s.SLOs()
	sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-1", QueueID: "nonexistent", Metric: "retry_rate", Target: 0.1})

	c := NewComputer(sloStore, s)
	c.ComputeAll(ctx)

	budget, ok := c.GetErrorBudget("slo-1")
	if !ok {
		t.Fatal("expected budget even for missing queue")
	}
	if budget.Status != "unknown" {
		t.Errorf("status = %q, want unknown", budget.Status)
	}
}

func TestCompliance(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	sloStore := s.SLOs()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", RetryRate: 0.05})
	sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-1", QueueID: "q1", Metric: "retry_rate", Target: 0.1})

	c := NewComputer(sloStore, s)
	c.ComputeAll(ctx)

	sli, _ := c.GetSLI("slo-1")
	if !sli.Compliant {
		t.Error("0.05 <= 0.1 should be compliant")
	}

	s.UpsertQueue(ctx, domain.Queue{ID: "q1", RetryRate: 0.2})
	c.ComputeAll(ctx)
	sli, _ = c.GetSLI("slo-1")
	if sli.Compliant {
		t.Error("0.2 > 0.1 should not be compliant")
	}
}

func TestErrorBudget(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	sloStore := s.SLOs()

	t.Run("normal budget", func(t *testing.T) {
		s.UpsertQueue(ctx, domain.Queue{ID: "q1", RetryRate: 0.15})
		sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-1", QueueID: "q1", Metric: "retry_rate", Target: 0.1})

		c := NewComputer(sloStore, s)
		c.ComputeAll(ctx)

		budget, _ := c.GetErrorBudget("slo-1")
		// totalBudget = 0.1 * 0.1 = 0.01
		if math.Abs(budget.TotalBudget-0.01) > 1e-9 {
			t.Errorf("total = %f, want 0.01", budget.TotalBudget)
		}
		// consumed = 0.15 - 0.1 = 0.05
		if math.Abs(budget.ConsumedBudget-0.05) > 1e-9 {
			t.Errorf("consumed = %f, want 0.05", budget.ConsumedBudget)
		}
		// remaining clamped to 0
		if budget.RemainingBudget != 0 {
			t.Errorf("remaining = %f, want 0", budget.RemainingBudget)
		}
	})

	t.Run("zero target", func(t *testing.T) {
		s.UpsertQueue(ctx, domain.Queue{ID: "q2", RetryRate: 0.5})
		sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-2", QueueID: "q2", Metric: "retry_rate", Target: 0})

		c := NewComputer(sloStore, s)
		c.ComputeAll(ctx)

		budget, _ := c.GetErrorBudget("slo-2")
		// totalBudget = 0*0.1 = 0, defaults to 1.0
		if budget.TotalBudget != 1.0 {
			t.Errorf("total = %f, want 1.0", budget.TotalBudget)
		}
	})
}

func TestBurnRate(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	sloStore := s.SLOs()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", RetryRate: 0.2})
	sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-1", QueueID: "q1", Metric: "retry_rate", Target: 0.1})

	c := NewComputer(sloStore, s)
	c.ComputeAll(ctx)

	budget, _ := c.GetErrorBudget("slo-1")
	if budget.BurnRate <= 0 {
		t.Errorf("burn rate = %f, want > 0", budget.BurnRate)
	}
}

func TestSLOStatus(t *testing.T) {
	tests := []struct {
		remaining, total float64
		want             string
	}{
		{10, 10, "green"},    // 100% > 50%
		{3, 10, "yellow"},   // 30% > 20%
		{2, 10, "red"},      // 20% == boundary → red (> 0.2 required for yellow)
		{1, 10, "red"},      // 10% <= 20%
		{0, 10, "red"},      // 0%
		{5, 0, "unknown"},   // total 0
		{-1, 10, "red"},     // negative
	}
	for _, tt := range tests {
		got := domain.SLOStatus(tt.remaining, tt.total)
		if got != tt.want {
			t.Errorf("SLOStatus(%f, %f) = %q, want %q", tt.remaining, tt.total, got, tt.want)
		}
	}
}

func TestGetSLIAndBudgetUnknown(t *testing.T) {
	s := memory.NewStore()
	c := NewComputer(s.SLOs(), s)

	if _, ok := c.GetSLI("nonexistent"); ok {
		t.Error("should not find SLI for unknown ID")
	}
	if _, ok := c.GetErrorBudget("nonexistent"); ok {
		t.Error("should not find budget for unknown ID")
	}
}

func TestGetAllSLIsAndBudgets(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	sloStore := s.SLOs()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", RetryRate: 0.05})
	sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-1", QueueID: "q1", Metric: "retry_rate", Target: 0.1})
	sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-2", QueueID: "q1", Metric: "backlog_depth", Target: 100})

	c := NewComputer(sloStore, s)
	c.ComputeAll(ctx)

	slis := c.GetAllSLIs()
	if len(slis) != 2 {
		t.Errorf("SLIs = %d, want 2", len(slis))
	}
	budgets := c.GetAllBudgets()
	if len(budgets) != 2 {
		t.Errorf("budgets = %d, want 2", len(budgets))
	}
}

func TestRunNilStore(t *testing.T) {
	c := NewComputer(nil, nil)
	err := c.Run(context.Background())
	if err == nil || err.Error() != "slo: store is nil" {
		t.Fatalf("expected nil store error, got %v", err)
	}
}

func TestRunContextCancellation(t *testing.T) {
	s := memory.NewStore()
	c := NewComputer(s.SLOs(), s)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := c.Run(ctx)
	if err == nil {
		t.Fatal("expected context error")
	}
}
