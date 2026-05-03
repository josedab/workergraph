// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package metrics

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestNewMetricsStore(t *testing.T) {
	t.Run("default maxAge", func(t *testing.T) {
		s := NewMetricsStore(0)
		if s.maxAge != 30*24*time.Hour {
			t.Errorf("maxAge = %v, want 30 days", s.maxAge)
		}
	})

	t.Run("custom maxAge", func(t *testing.T) {
		s := NewMetricsStore(7 * 24 * time.Hour)
		if s.maxAge != 7*24*time.Hour {
			t.Errorf("maxAge = %v, want 7 days", s.maxAge)
		}
	})
}

func TestRecord(t *testing.T) {
	s := NewMetricsStore(time.Hour)

	t.Run("adds point", func(t *testing.T) {
		s.Record(MetricPoint{QueueID: "q1", BacklogDepth: 10, Timestamp: time.Now()})
		s.mu.RLock()
		defer s.mu.RUnlock()
		if len(s.points) != 1 {
			t.Errorf("points = %d, want 1", len(s.points))
		}
	})

	t.Run("zero timestamp defaults", func(t *testing.T) {
		before := time.Now()
		s.Record(MetricPoint{QueueID: "q2", BacklogDepth: 5})
		s.mu.RLock()
		defer s.mu.RUnlock()
		last := s.points[len(s.points)-1]
		if last.Timestamp.Before(before) {
			t.Error("expected auto-set timestamp")
		}
	})
}

func TestQuery(t *testing.T) {
	s := NewMetricsStore(time.Hour)
	now := time.Now().UTC()

	// Add points for q1
	for i := 0; i < 10; i++ {
		s.Record(MetricPoint{
			QueueID:      "q1",
			BacklogDepth: i * 10,
			RetryRate:    float64(i) * 0.1,
			Timestamp:    now.Add(-time.Duration(10-i) * time.Minute),
		})
	}
	// Add point for q2
	s.Record(MetricPoint{QueueID: "q2", BacklogDepth: 5, Timestamp: now})

	t.Run("filter by queueID", func(t *testing.T) {
		results := s.Query("q1", now.Add(-15*time.Minute), now, time.Minute)
		if len(results) == 0 {
			t.Fatal("expected results for q1")
		}
		for _, r := range results {
			if r.QueueID != "q1" {
				t.Errorf("got queueID %q, want q1", r.QueueID)
			}
		}
	})

	t.Run("filter by time range", func(t *testing.T) {
		results := s.Query("q1", now.Add(-3*time.Minute), now, time.Minute)
		if len(results) == 0 {
			t.Fatal("expected results in range")
		}
	})

	t.Run("empty results", func(t *testing.T) {
		results := s.Query("nonexistent", now.Add(-time.Hour), now, time.Minute)
		if len(results) != 0 {
			t.Errorf("expected empty, got %d", len(results))
		}
	})

	t.Run("resolution 1h", func(t *testing.T) {
		results := s.Query("q1", now.Add(-15*time.Minute), now, time.Hour)
		// Should aggregate raw points since no rollups exist
		if len(results) == 0 {
			t.Fatal("expected aggregated results")
		}
		if results[0].Resolution != "1h" {
			t.Errorf("resolution = %q, want 1h", results[0].Resolution)
		}
	})
}

func TestComputeRollup(t *testing.T) {
	t.Run("empty points", func(t *testing.T) {
		r := computeRollup(nil, "q1", time.Now(), "1h")
		if r.SampleCount != 0 {
			t.Errorf("sample count = %d, want 0", r.SampleCount)
		}
	})

	t.Run("single point", func(t *testing.T) {
		r := computeRollup([]MetricPoint{
			{BacklogDepth: 10, RetryRate: 0.5, WorkerCount: 3, RiskScore: 50},
		}, "q1", time.Now(), "1h")
		if r.SampleCount != 1 {
			t.Errorf("sample count = %d, want 1", r.SampleCount)
		}
		if r.BacklogDepthAvg != 10 {
			t.Errorf("avg = %f, want 10", r.BacklogDepthAvg)
		}
		if r.BacklogDepthMax != 10 || r.BacklogDepthMin != 10 {
			t.Error("max and min should equal value for single point")
		}
	})

	t.Run("multiple points with P95", func(t *testing.T) {
		points := make([]MetricPoint, 20)
		for i := range points {
			points[i] = MetricPoint{
				BacklogDepth: i * 10,
				RetryRate:    float64(i) * 0.05,
				WorkerCount:  i,
				RiskScore:    float64(i),
			}
		}
		r := computeRollup(points, "q1", time.Now(), "1h")
		if r.SampleCount != 20 {
			t.Errorf("sample count = %d, want 20", r.SampleCount)
		}
		if r.RetryRateP95 <= 0 {
			t.Error("P95 should be positive")
		}
		if r.BacklogDepthMax != 190 {
			t.Errorf("max = %d, want 190", r.BacklogDepthMax)
		}
		if r.BacklogDepthMin != 0 {
			t.Errorf("min = %d, want 0", r.BacklogDepthMin)
		}
	})
}

func TestAggregateRollups(t *testing.T) {
	t.Run("empty rollups", func(t *testing.T) {
		r := aggregateRollups(nil, "q1", time.Now(), "1d")
		if r.SampleCount != 0 {
			t.Errorf("sample count = %d, want 0", r.SampleCount)
		}
	})

	t.Run("weighted average", func(t *testing.T) {
		rollups := []RollupPoint{
			{BacklogDepthAvg: 10, BacklogDepthMax: 20, BacklogDepthMin: 5, RetryRateAvg: 0.1, WorkerCountAvg: 2, WorkerCountMax: 3, RiskScoreAvg: 10, RiskScoreMax: 15, SampleCount: 10},
			{BacklogDepthAvg: 20, BacklogDepthMax: 30, BacklogDepthMin: 10, RetryRateAvg: 0.2, WorkerCountAvg: 4, WorkerCountMax: 5, RiskScoreAvg: 20, RiskScoreMax: 25, SampleCount: 10},
		}
		r := aggregateRollups(rollups, "q1", time.Now(), "1d")
		if r.SampleCount != 20 {
			t.Errorf("total samples = %d, want 20", r.SampleCount)
		}
		if r.BacklogDepthMax != 30 {
			t.Errorf("max = %d, want 30", r.BacklogDepthMax)
		}
		if r.BacklogDepthMin != 5 {
			t.Errorf("min = %d, want 5", r.BacklogDepthMin)
		}
		// Weighted avg = (10*10 + 20*10) / 20 = 15
		if math.Abs(r.BacklogDepthAvg-15) > 0.01 {
			t.Errorf("avg = %f, want 15", r.BacklogDepthAvg)
		}
	})

	t.Run("zero totalSamples", func(t *testing.T) {
		rollups := []RollupPoint{{SampleCount: 0}, {SampleCount: 0}}
		r := aggregateRollups(rollups, "q1", time.Now(), "1d")
		// n defaults to 1 to avoid division by zero
		if r.SampleCount != 0 {
			t.Errorf("total samples = %d, want 0", r.SampleCount)
		}
	})
}

func TestAggregatePoints(t *testing.T) {
	now := time.Now().Truncate(time.Hour)
	points := []MetricPoint{
		{QueueID: "q1", Timestamp: now, BacklogDepth: 10},
		{QueueID: "q1", Timestamp: now.Add(30 * time.Second), BacklogDepth: 20},
		{QueueID: "q1", Timestamp: now.Add(time.Minute), BacklogDepth: 30},
	}

	results := aggregatePoints(points, time.Minute, "q1")
	if len(results) < 2 {
		t.Fatalf("expected at least 2 buckets, got %d", len(results))
	}
	// Verify sorted by timestamp
	for i := 1; i < len(results); i++ {
		if results[i].Timestamp.Before(results[i-1].Timestamp) {
			t.Error("results should be sorted by timestamp")
		}
	}
}

func TestResolutionName(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{24 * time.Hour, "1d"},
		{48 * time.Hour, "1d"},
		{time.Hour, "1h"},
		{2 * time.Hour, "1h"},
		{5 * time.Minute, "5m"},
		{10 * time.Minute, "5m"},
		{time.Minute, "1m"},
		{30 * time.Second, "1m"},
	}
	for _, tt := range tests {
		got := resolutionName(tt.d)
		if got != tt.want {
			t.Errorf("resolutionName(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestNewRecorder(t *testing.T) {
	s := memory.NewStore()
	ms := NewMetricsStore(time.Hour)
	r := NewRecorder(s, s, ms)
	if r == nil {
		t.Fatal("NewRecorder returned nil")
	}
	if r.store != ms {
		t.Error("recorder store mismatch")
	}
}

func TestRecorder_Snapshot(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "test-q", BacklogDepth: 10, RetryRate: 0.5, RiskScore: 25})
	s.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "test-q2", BacklogDepth: 5, RetryRate: 0.1, RiskScore: 10})
	s.UpsertWorker(ctx, domain.Worker{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy})
	s.UpsertWorker(ctx, domain.Worker{ID: "w2", PoolID: "q1", Status: domain.WorkerStatusIdle})
	s.UpsertWorker(ctx, domain.Worker{ID: "w3", PoolID: "q2", Status: domain.WorkerStatusBusy})

	ms := NewMetricsStore(time.Hour)
	r := NewRecorder(s, s, ms)
	r.snapshot(ctx)

	ms.mu.RLock()
	count := len(ms.points)
	ms.mu.RUnlock()

	if count != 2 {
		t.Errorf("snapshot recorded %d points, want 2", count)
	}

	// Verify point data
	now := time.Now().UTC()
	results := ms.Query("q1", now.Add(-time.Minute), now.Add(time.Minute), time.Minute)
	if len(results) == 0 {
		t.Fatal("no results for q1")
	}
	if results[0].WorkerCountAvg != 2 {
		t.Errorf("worker count for q1 = %f, want 2", results[0].WorkerCountAvg)
	}
}

func TestRecorder_PerformRollups(t *testing.T) {
	s := memory.NewStore()
	ms := NewMetricsStore(24 * time.Hour)
	r := NewRecorder(s, s, ms)

	// Insert points from 2 hours ago to trigger rollup
	baseTime := time.Now().UTC().Add(-2 * time.Hour)
	for i := 0; i < 10; i++ {
		ms.Record(MetricPoint{
			Timestamp:    baseTime.Add(time.Duration(i) * time.Minute),
			QueueID:      "q1",
			BacklogDepth: 10 + i,
			RetryRate:    float64(i) * 0.01,
			WorkerCount:  3,
			RiskScore:    20.0,
		})
	}

	r.performRollups()

	ms.mu.RLock()
	rollupCount := len(ms.rollups)
	ms.mu.RUnlock()

	if rollupCount == 0 {
		t.Error("performRollups should create at least one rollup")
	}

	// Query with 1h resolution should use rollups
	results := ms.Query("q1", baseTime.Add(-time.Minute), baseTime.Add(time.Hour), time.Hour)
	if len(results) == 0 {
		t.Error("expected rollup results for 1h resolution")
	}
}

func TestRecorder_PerformRollups_GarbageCollection(t *testing.T) {
	s := memory.NewStore()
	ms := NewMetricsStore(24 * time.Hour)
	r := NewRecorder(s, s, ms)

	// Add old points that should be garbage collected (>2 hours)
	oldTime := time.Now().UTC().Add(-3 * time.Hour)
	ms.Record(MetricPoint{Timestamp: oldTime, QueueID: "q1", BacklogDepth: 5})
	// Add recent point that should be kept
	ms.Record(MetricPoint{Timestamp: time.Now().UTC(), QueueID: "q1", BacklogDepth: 5})

	ms.mu.RLock()
	beforeCount := len(ms.points)
	ms.mu.RUnlock()

	r.performRollups()

	ms.mu.RLock()
	afterCount := len(ms.points)
	ms.mu.RUnlock()

	if afterCount >= beforeCount {
		t.Errorf("GC should remove old points: before=%d, after=%d", beforeCount, afterCount)
	}
}

func TestRecorder_RunContextCancel(t *testing.T) {
	s := memory.NewStore()
	ms := NewMetricsStore(time.Hour)
	r := NewRecorder(s, s, ms)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()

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

func TestQuery_EmptyRange(t *testing.T) {
	ms := NewMetricsStore(time.Hour)
	ms.Record(MetricPoint{Timestamp: time.Now().UTC(), QueueID: "q1", BacklogDepth: 5})

	// Query for a different queue
	results := ms.Query("nonexistent", time.Now().Add(-time.Hour), time.Now().Add(time.Hour), time.Minute)
	if len(results) != 0 {
		t.Errorf("expected empty results, got %d", len(results))
	}
}

func TestComputeRollup_ZeroPoints(t *testing.T) {
	result := computeRollup(nil, "q1", time.Now(), "1h")
	if result.QueueID != "q1" {
		t.Errorf("queueID = %s, want q1", result.QueueID)
	}
	if result.SampleCount != 0 {
		t.Errorf("sample count = %d, want 0", result.SampleCount)
	}
}

func TestComputeRollup_P95Correct(t *testing.T) {
	points := make([]MetricPoint, 100)
	for i := 0; i < 100; i++ {
		points[i] = MetricPoint{
			Timestamp: time.Now().Add(time.Duration(i) * time.Second),
			QueueID:   "q1",
			RetryRate: float64(i) * 0.01, // 0.0 to 0.99
		}
	}

	result := computeRollup(points, "q1", time.Now(), "1h")
	// P95 of 0..0.99 should be ~0.95
	if math.Abs(result.RetryRateP95-0.95) > 0.02 {
		t.Errorf("P95 = %f, expected ~0.95", result.RetryRateP95)
	}
	if result.SampleCount != 100 {
		t.Errorf("sample count = %d, want 100", result.SampleCount)
	}
}
