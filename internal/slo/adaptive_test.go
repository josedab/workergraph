// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package slo

import (
	"testing"
	"time"
)

func TestNewRingBuffer_ReturnsNonNil(t *testing.T) {
	t.Parallel()
	rb := NewRingBuffer(100)
	if rb == nil {
		t.Fatal("expected non-nil RingBuffer")
	}
}

func TestNewRingBuffer_DefaultCapacity(t *testing.T) {
	t.Parallel()
	rb := NewRingBuffer(0)
	if rb.capacity != 8640 {
		t.Errorf("expected default capacity 8640, got %d", rb.capacity)
	}
}

func TestRingBuffer_AddAndQuery(t *testing.T) {
	t.Parallel()
	rb := NewRingBuffer(10)
	now := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

	rb.Add(now, 1.0, true)
	rb.Add(now.Add(time.Second), 2.0, false)

	entries := rb.Query(now)
	if len(entries) != 2 {
		t.Errorf("expected 2 entries, got %d", len(entries))
	}
}

func TestRingBuffer_ComplianceRate(t *testing.T) {
	t.Parallel()
	rb := NewRingBuffer(10)
	now := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

	rb.Add(now, 1.0, true)
	rb.Add(now.Add(time.Second), 2.0, true)
	rb.Add(now.Add(2*time.Second), 3.0, false)

	rate := rb.ComplianceRate(now)
	expected := 2.0 / 3.0
	if rate < expected-0.01 || rate > expected+0.01 {
		t.Errorf("expected compliance rate ~%.2f, got %.2f", expected, rate)
	}
}

func TestRingBuffer_ComplianceRate_Empty(t *testing.T) {
	t.Parallel()
	rb := NewRingBuffer(10)
	rate := rb.ComplianceRate(time.Now())
	if rate != 1.0 {
		t.Errorf("expected 1.0 for empty buffer, got %f", rate)
	}
}

func TestRingBuffer_Mean(t *testing.T) {
	t.Parallel()
	rb := NewRingBuffer(10)
	now := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

	rb.Add(now, 10.0, true)
	rb.Add(now.Add(time.Second), 20.0, true)

	mean := rb.Mean(now)
	if mean != 15.0 {
		t.Errorf("expected mean 15.0, got %f", mean)
	}
}

func TestRingBuffer_StdDev_SingleEntry(t *testing.T) {
	t.Parallel()
	rb := NewRingBuffer(10)
	now := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
	rb.Add(now, 5.0, true)

	sd := rb.StdDev(now)
	if sd != 0 {
		t.Errorf("expected 0 stddev for single entry, got %f", sd)
	}
}

func TestDefaultWindows_ReturnsExpectedCount(t *testing.T) {
	t.Parallel()
	windows := DefaultWindows()
	if len(windows) != 4 {
		t.Errorf("expected 4 default windows, got %d", len(windows))
	}
}

func TestDefaultBurnRateAlerts_ReturnsExpectedCount(t *testing.T) {
	t.Parallel()
	alerts := DefaultBurnRateAlerts()
	if len(alerts) != 4 {
		t.Errorf("expected 4 default burn rate alerts, got %d", len(alerts))
	}
}

func TestNewAdaptiveComputer_ReturnsNonNil(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	if ac == nil {
		t.Fatal("expected non-nil AdaptiveComputer")
	}
}

func TestAdaptiveComputer_GetBreaches_Empty(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	breaches := ac.GetBreaches()
	if len(breaches) != 0 {
		t.Errorf("expected 0 breaches, got %d", len(breaches))
	}
}

func TestAdaptiveComputer_GetBaseline_NotFound(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	_, ok := ac.GetBaseline("nonexistent")
	if ok {
		t.Error("expected false for nonexistent baseline")
	}
}

func TestAdaptiveComputer_GetSLIWindowed_NotFound(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	_, ok := ac.GetSLIWindowed("nonexistent", "1h")
	if ok {
		t.Error("expected false for nonexistent SLI")
	}
}

func TestAdaptiveComputer_GetAllWindowedSLIs_Empty(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	slis := ac.GetAllWindowedSLIs()
	if len(slis) != 0 {
		t.Errorf("expected 0 SLIs, got %d", len(slis))
	}
}

func TestAdaptiveComputer_GetAllWindowedBudgets_Empty(t *testing.T) {
	t.Parallel()
	ac := NewAdaptiveComputer(nil, nil, nil)
	budgets := ac.GetAllWindowedBudgets()
	if len(budgets) != 0 {
		t.Errorf("expected 0 budgets, got %d", len(budgets))
	}
}
