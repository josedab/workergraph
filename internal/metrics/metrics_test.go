package metrics

import (
	"math"
	"testing"
	"time"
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
