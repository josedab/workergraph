// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package metrics

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestRecord_AllEntityTypes(t *testing.T) {
	s := NewMetricsStore(time.Hour)
	now := time.Now().UTC()

	// Record points representing different entity contexts
	points := []MetricPoint{
		{Timestamp: now, QueueID: "q-1", BacklogDepth: 100, RetryRate: 0.1, WorkerCount: 5, RiskScore: 30},
		{Timestamp: now, QueueID: "q-2", BacklogDepth: 50, RetryRate: 0.05, WorkerCount: 3, RiskScore: 10},
	}

	for _, p := range points {
		s.Record(p)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.points) != 2 {
		t.Fatalf("expected 2 points, got %d", len(s.points))
	}
}

func TestQuery_TimeRangeFiltering(t *testing.T) {
	s := NewMetricsStore(24 * time.Hour)
	now := time.Now().UTC()

	// Add points across a 2-hour range
	for i := 0; i < 24; i++ {
		s.Record(MetricPoint{
			QueueID:      "q-1",
			BacklogDepth: i * 10,
			Timestamp:    now.Add(-time.Duration(24-i) * 5 * time.Minute),
		})
	}

	t.Run("narrow time range", func(t *testing.T) {
		start := now.Add(-30 * time.Minute)
		end := now
		results := s.Query("q-1", start, end, time.Minute)
		if len(results) == 0 {
			t.Fatal("expected results within narrow range")
		}
		// All results should be for q-1
		for _, r := range results {
			if r.QueueID != "q-1" {
				t.Errorf("expected queueID q-1, got %s", r.QueueID)
			}
		}
	})

	t.Run("zero start defaults to 24h ago", func(t *testing.T) {
		results := s.Query("q-1", time.Time{}, now, time.Minute)
		if len(results) == 0 {
			t.Fatal("expected results with default start")
		}
	})

	t.Run("zero end defaults to now", func(t *testing.T) {
		results := s.Query("q-1", now.Add(-2*time.Hour), time.Time{}, time.Minute)
		if len(results) == 0 {
			t.Fatal("expected results with default end")
		}
	})
}

func TestQuery_ResolutionDownsampling(t *testing.T) {
	s := NewMetricsStore(24 * time.Hour)
	now := time.Now().UTC()

	// Add 60 raw points (1 per minute for an hour)
	for i := 0; i < 60; i++ {
		s.Record(MetricPoint{
			QueueID:      "q-1",
			BacklogDepth: i * 10,
			RetryRate:    float64(i) * 0.01,
			WorkerCount:  5,
			Timestamp:    now.Add(-time.Duration(60-i) * time.Minute),
		})
	}

	t.Run("1m resolution returns more buckets", func(t *testing.T) {
		results1m := s.Query("q-1", now.Add(-time.Hour), now, time.Minute)
		results5m := s.Query("q-1", now.Add(-time.Hour), now, 5*time.Minute)

		if len(results1m) <= len(results5m) {
			t.Fatalf("1m resolution (%d) should have more buckets than 5m (%d)", len(results1m), len(results5m))
		}
	})

	t.Run("5m resolution has fewer buckets", func(t *testing.T) {
		results := s.Query("q-1", now.Add(-time.Hour), now, 5*time.Minute)
		if len(results) == 0 {
			t.Fatal("expected results")
		}
		// Each bucket should have resolution "5m"
		for _, r := range results {
			if r.Resolution != "5m" {
				t.Errorf("expected resolution 5m, got %s", r.Resolution)
			}
		}
	})
}

func TestRecord_ConcurrentSafety(t *testing.T) {
	s := NewMetricsStore(time.Hour)
	now := time.Now().UTC()

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			s.Record(MetricPoint{
				QueueID:      "q-1",
				BacklogDepth: idx,
				Timestamp:    now,
			})
		}(i)
	}
	wg.Wait()

	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.points) != 100 {
		t.Fatalf("expected 100 points, got %d", len(s.points))
	}
}

func TestQuery_ResolutionBoundaryBehavior(t *testing.T) {
	s := NewMetricsStore(24 * time.Hour)
	now := time.Now().UTC().Truncate(5 * time.Minute)

	// Add points exactly at bucket boundaries
	s.Record(MetricPoint{QueueID: "q-1", BacklogDepth: 10, Timestamp: now})
	s.Record(MetricPoint{QueueID: "q-1", BacklogDepth: 20, Timestamp: now.Add(5 * time.Minute)})
	s.Record(MetricPoint{QueueID: "q-1", BacklogDepth: 30, Timestamp: now.Add(10 * time.Minute)})

	results := s.Query("q-1", now.Add(-time.Minute), now.Add(11*time.Minute), 5*time.Minute)
	if len(results) < 2 {
		t.Fatalf("expected at least 2 buckets for boundary points, got %d", len(results))
	}
}

func TestComputeRollup_AllFields(t *testing.T) {
	now := time.Now()
	points := []MetricPoint{
		{BacklogDepth: 10, RetryRate: 0.1, WorkerCount: 3, RiskScore: 20},
		{BacklogDepth: 30, RetryRate: 0.5, WorkerCount: 7, RiskScore: 80},
		{BacklogDepth: 20, RetryRate: 0.3, WorkerCount: 5, RiskScore: 50},
	}

	r := computeRollup(points, "q-1", now, "1h")

	if r.SampleCount != 3 {
		t.Errorf("sample count = %d, want 3", r.SampleCount)
	}
	if r.BacklogDepthMax != 30 {
		t.Errorf("backlog max = %d, want 30", r.BacklogDepthMax)
	}
	if r.BacklogDepthMin != 10 {
		t.Errorf("backlog min = %d, want 10", r.BacklogDepthMin)
	}
	if r.WorkerCountMax != 7 {
		t.Errorf("worker max = %d, want 7", r.WorkerCountMax)
	}
	if r.RiskScoreMax != 80 {
		t.Errorf("risk max = %f, want 80", r.RiskScoreMax)
	}
	expectedAvg := 20.0
	if r.BacklogDepthAvg != expectedAvg {
		t.Errorf("backlog avg = %f, want %f", r.BacklogDepthAvg, expectedAvg)
	}
}

func TestQuery_QueueIDIsolation(t *testing.T) {
	s := NewMetricsStore(time.Hour)
	now := time.Now().UTC()

	s.Record(MetricPoint{QueueID: "q-1", BacklogDepth: 100, Timestamp: now})
	s.Record(MetricPoint{QueueID: "q-2", BacklogDepth: 200, Timestamp: now})

	results := s.Query("q-1", now.Add(-time.Hour), now, time.Minute)
	for _, r := range results {
		if r.QueueID != "q-1" {
			t.Errorf("got queueID %s, want q-1", r.QueueID)
		}
	}

	results2 := s.Query("q-2", now.Add(-time.Hour), now, time.Minute)
	if len(results2) != 1 {
		t.Fatalf("expected 1 result for q-2, got %d", len(results2))
	}
}

func TestComputeRollup_P95WithSmallDataset(t *testing.T) {
	// Test P95 with 1 data point
	points := []MetricPoint{
		{BacklogDepth: 10, RetryRate: 0.5, WorkerCount: 3, RiskScore: 20},
	}
	r := computeRollup(points, "q1", time.Now(), "1h")
	if r.RetryRateP95 != 0.5 {
		t.Errorf("P95 with 1 point should equal value, got %f", r.RetryRateP95)
	}

	// Test P95 with 2 data points
	points2 := []MetricPoint{
		{RetryRate: 0.1},
		{RetryRate: 0.9},
	}
	r2 := computeRollup(points2, "q1", time.Now(), "1h")
	if r2.RetryRateP95 != 0.9 {
		t.Errorf("P95 with 2 points should be max, got %f", r2.RetryRateP95)
	}
}

func TestRecorder_RunContextCancellation(t *testing.T) {
	s := NewMetricsStore(time.Hour)
	// Use nil stores since we just want to test cancellation
	recorder := &Recorder{store: s}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- recorder.Run(ctx) }()

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Recorder.Run did not exit on context cancel")
	}
}

func TestAggregateRollups_P95NotComputable(t *testing.T) {
	rollups := []RollupPoint{
		{RetryRateP95: 0.8, SampleCount: 10},
		{RetryRateP95: 0.9, SampleCount: 20},
	}
	r := aggregateRollups(rollups, "q1", time.Now(), "1d")
	if r.RetryRateP95 != 0 {
		t.Errorf("P95 should not be computable from rollups, got %f", r.RetryRateP95)
	}
}

func TestQuery_WithExistingRollups(t *testing.T) {
	s := NewMetricsStore(time.Hour)
	now := time.Now().UTC()

	// Add pre-computed rollups
	s.mu.Lock()
	s.rollups = append(s.rollups, RollupPoint{
		Timestamp:       now.Add(-30 * time.Minute),
		QueueID:         "q-1",
		Resolution:      "1h",
		BacklogDepthAvg: 50,
		SampleCount:     10,
	})
	s.mu.Unlock()

	results := s.Query("q-1", now.Add(-time.Hour), now, time.Hour)
	if len(results) == 0 {
		t.Fatal("expected rollup results")
	}
	if results[0].Resolution != "1h" {
		t.Errorf("expected 1h resolution, got %s", results[0].Resolution)
	}
}
