// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package slo

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestAdaptiveComputer_ComputeAll_ComputesSLIs(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{
		ID: "slo-1", QueueID: "q1", Name: "Retry Rate", Metric: "retry_rate", Target: 0.5,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", RetryRate: 0.3}); err != nil {
		t.Fatal(err)
	}

	ac := NewAdaptiveComputer(ms.SLOs(), ms, ms)
	err := ac.ComputeAll(context.Background())
	if err != nil {
		t.Fatalf("ComputeAll failed: %v", err)
	}

	// Should have SLI for each window
	for _, w := range DefaultWindows() {
		sli, ok := ac.GetSLIWindowed("slo-1", w.Name)
		if !ok {
			t.Errorf("expected SLI for window %s", w.Name)
			continue
		}
		if sli.SLOID != "slo-1" {
			t.Errorf("expected SLOID slo-1, got %q", sli.SLOID)
		}
		if sli.Value != 0.3 {
			t.Errorf("expected value 0.3, got %f", sli.Value)
		}
	}
}

func TestAdaptiveComputer_ComputeAll_MultipleWindows(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{
		ID: "slo-1", QueueID: "q1", Metric: "backlog_depth", Target: 100,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", BacklogDepth: 50}); err != nil {
		t.Fatal(err)
	}

	ac := NewAdaptiveComputer(ms.SLOs(), ms, ms)
	if err := ac.ComputeAll(context.Background()); err != nil {
		t.Fatal(err)
	}

	slis := ac.GetAllWindowedSLIs()
	if len(slis["slo-1"]) != 4 {
		t.Errorf("expected 4 windows, got %d", len(slis["slo-1"]))
	}
}

func TestAdaptiveComputer_BurnRateAlert_FiresOnHighErrorRate(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{
		ID: "slo-1", QueueID: "q1", Metric: "retry_rate", Target: 0.1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", RetryRate: 5.0}); err != nil {
		t.Fatal(err)
	}

	ac := NewAdaptiveComputer(ms.SLOs(), ms, ms)

	// Add many non-compliant entries to trigger burn rate
	now := time.Now().UTC()
	buf := NewRingBuffer(1000)
	for i := 0; i < 100; i++ {
		buf.Add(now.Add(-time.Duration(i)*10*time.Second), 5.0, false)
	}
	ac.buffers["slo-1"] = buf

	if err := ac.ComputeAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	breaches := ac.GetBreaches()

	if len(breaches) == 0 {
		t.Error("expected burn-rate breaches for high error rate")
	}
}

func TestAdaptiveComputer_UpdateBaseline_RequiresMinimumSamples(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	buf := NewRingBuffer(1000)
	now := time.Now().UTC()

	// Add fewer than 100 samples
	for i := 0; i < 50; i++ {
		buf.Add(now.Add(-time.Duration(i)*time.Second), float64(i), true)
	}

	ac.updateBaseline("slo-1", buf, now)
	_, ok := ac.GetBaseline("slo-1")
	if ok {
		t.Error("baseline should not be created with < 100 samples")
	}
}

func TestAdaptiveComputer_UpdateBaseline_ComputesCorrectly(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	buf := NewRingBuffer(10000)
	now := time.Now().UTC()

	// Add enough samples within 7 days
	for i := 0; i < 200; i++ {
		buf.Add(now.Add(-time.Duration(i)*time.Minute), 10.0, true)
	}

	ac.updateBaseline("slo-1", buf, now)
	baseline, ok := ac.GetBaseline("slo-1")
	if !ok {
		t.Fatal("expected baseline to be created")
	}
	if baseline.Mean != 10.0 {
		t.Errorf("expected mean 10.0, got %f", baseline.Mean)
	}
	if baseline.StdDev != 0.0 {
		t.Errorf("expected stddev 0.0, got %f", baseline.StdDev)
	}
	if baseline.SamplesCount != 200 {
		t.Errorf("expected 200 samples, got %d", baseline.SamplesCount)
	}
}

func TestAdaptiveComputer_GetSLIWindowed_CorrectValues(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{
		ID: "slo-1", QueueID: "q1", Metric: "risk_score", Target: 80.0,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", RiskScore: 50.0}); err != nil {
		t.Fatal(err)
	}

	ac := NewAdaptiveComputer(ms.SLOs(), ms, ms)
	if err := ac.ComputeAll(context.Background()); err != nil {
		t.Fatal(err)
	}

	sli, ok := ac.GetSLIWindowed("slo-1", "1h")
	if !ok {
		t.Fatal("expected SLI for 1h window")
	}
	if sli.Value != 50.0 {
		t.Errorf("expected value 50.0, got %f", sli.Value)
	}
	if !sli.Compliant {
		t.Error("expected compliant (50 <= 80)")
	}
}

func TestAdaptiveComputer_GetBudgetWindowed_TracksBudget(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{
		ID: "slo-1", QueueID: "q1", Metric: "retry_rate", Target: 50.0,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", RetryRate: 0.1}); err != nil {
		t.Fatal(err)
	}

	ac := NewAdaptiveComputer(ms.SLOs(), ms, ms)
	if err := ac.ComputeAll(context.Background()); err != nil {
		t.Fatal(err)
	}

	budget, ok := ac.GetBudgetWindowed("slo-1", "1h")
	if !ok {
		t.Fatal("expected budget for 1h window")
	}
	if budget.SLOID != "slo-1" {
		t.Errorf("expected SLOID slo-1, got %q", budget.SLOID)
	}
	if budget.TotalBudget <= 0 {
		t.Error("expected positive total budget")
	}
}

func TestAdaptiveComputer_GetBreaches_RecordsViolations(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{
		ID: "slo-1", QueueID: "q1", Name: "Test SLO", Metric: "retry_rate", Target: 0.01,
	}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", RetryRate: 100.0}); err != nil {
		t.Fatal(err)
	}

	ac := NewAdaptiveComputer(ms.SLOs(), ms, ms)

	// Pre-fill buffer with non-compliant entries
	buf := NewRingBuffer(10000)
	now := time.Now().UTC()
	for i := 0; i < 500; i++ {
		buf.Add(now.Add(-time.Duration(i)*10*time.Second), 100.0, false)
	}
	ac.buffers["slo-1"] = buf

	if err := ac.ComputeAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	breaches := ac.GetBreaches()

	if len(breaches) == 0 {
		t.Fatal("expected breaches")
	}
	// Verify breach has correct fields
	b := breaches[0]
	if b.SLOID != "slo-1" {
		t.Errorf("expected SLOID slo-1, got %q", b.SLOID)
	}
	if b.SLOName != "Test SLO" {
		t.Errorf("expected SLOName 'Test SLO', got %q", b.SLOName)
	}
	if b.DetectedAt.IsZero() {
		t.Error("expected non-zero DetectedAt")
	}
}

func TestAdaptiveComputer_Run_ExitsOnCancel(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ac := NewAdaptiveComputer(ms.SLOs(), ms, ms)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- ac.Run(ctx)
	}()

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not exit after context cancellation")
	}
}

func TestAdaptiveComputer_Run_NilStoreReturnsError(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := ac.Run(ctx)
	if err == nil {
		t.Error("expected error for nil store")
	}
}

func TestMetricValue_ExtractsCorrectMetric(t *testing.T) {
	t.Parallel()
	q := domain.Queue{RetryRate: 0.5, BacklogDepth: 100, DrainETASeconds: 300, RiskScore: 75.0}

	tests := []struct {
		metric   string
		expected float64
	}{
		{"retry_rate", 0.5},
		{"backlog_depth", 100},
		{"drain_eta_seconds", 300},
		{"risk_score", 75.0},
		{"unknown", 0},
	}

	for _, tt := range tests {
		v := metricValue(tt.metric, q)
		if v != tt.expected {
			t.Errorf("metricValue(%q) = %f, want %f", tt.metric, v, tt.expected)
		}
	}
}

func TestRingBuffer_Overflow_PreservesMostRecent(t *testing.T) {
	t.Parallel()
	rb := NewRingBuffer(3)
	now := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

	rb.Add(now, 1.0, true)
	rb.Add(now.Add(time.Second), 2.0, true)
	rb.Add(now.Add(2*time.Second), 3.0, true)
	rb.Add(now.Add(3*time.Second), 4.0, true) // overwrites first

	entries := rb.Query(now)
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries after overflow, got %d", len(entries))
	}
	// First entry should be 2.0 (oldest retained)
	if entries[0].value != 2.0 {
		t.Errorf("expected oldest entry 2.0, got %f", entries[0].value)
	}
	// Last entry should be 4.0
	if entries[2].value != 4.0 {
		t.Errorf("expected newest entry 4.0, got %f", entries[2].value)
	}
}

func TestSortFloat64s(t *testing.T) {
	t.Parallel()
	vals := []float64{5, 3, 1, 4, 2}
	sortFloat64s(vals)
	for i := 0; i < len(vals)-1; i++ {
		if vals[i] > vals[i+1] {
			t.Errorf("not sorted at index %d: %f > %f", i, vals[i], vals[i+1])
		}
	}
}
