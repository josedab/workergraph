// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package clock

import (
	"testing"
	"time"
)

func TestRealClock_Now_ReturnsReasonableTime(t *testing.T) {
	t.Parallel()
	c := RealClock{}
	now := c.Now()
	if now.Year() < 2024 {
		t.Errorf("expected year >= 2024, got %d", now.Year())
	}
	if now.Location() != time.UTC {
		t.Error("expected UTC location")
	}
}

func TestNewMockClock_ReturnsConfiguredTime(t *testing.T) {
	t.Parallel()
	fixed := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
	mc := NewMockClock(fixed)
	if mc == nil {
		t.Fatal("expected non-nil MockClock")
	}
	got := mc.Now()
	if !got.Equal(fixed) {
		t.Errorf("expected %v, got %v", fixed, got)
	}
}

func TestMockClock_Set(t *testing.T) {
	t.Parallel()
	initial := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	mc := NewMockClock(initial)

	updated := time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC)
	mc.Set(updated)
	if got := mc.Now(); !got.Equal(updated) {
		t.Errorf("expected %v after Set, got %v", updated, got)
	}
}

func TestMockClock_Advance(t *testing.T) {
	t.Parallel()
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	mc := NewMockClock(start)

	mc.Advance(5 * time.Minute)
	expected := start.Add(5 * time.Minute)
	if got := mc.Now(); !got.Equal(expected) {
		t.Errorf("expected %v after Advance, got %v", expected, got)
	}
}

func TestMockClock_ImplementsClockInterface(t *testing.T) {
	t.Parallel()
	var _ Clock = RealClock{}
	var _ Clock = &MockClock{}
}
