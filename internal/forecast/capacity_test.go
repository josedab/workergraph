// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package forecast_test

import (
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/forecast"
)

func TestPatternCollector_RecordAndRetrieve(t *testing.T) {
	pc := forecast.NewPatternCollector(24 * time.Hour)

	now := time.Now().UTC()
	pc.Record("q1", forecast.TimeSample{Timestamp: now, QueueDepth: 10, ProcessingRate: 5})
	pc.Record("q1", forecast.TimeSample{Timestamp: now.Add(-time.Hour), QueueDepth: 20, ProcessingRate: 8})

	samples := pc.GetSamples("q1", now.Add(-2*time.Hour), time.Time{})
	if len(samples) != 2 {
		t.Fatalf("expected 2 samples, got %d", len(samples))
	}
}

func TestPatternCollector_OldSamplesTrimmed(t *testing.T) {
	pc := forecast.NewPatternCollector(time.Hour)

	now := time.Now().UTC()
	pc.Record("q1", forecast.TimeSample{Timestamp: now.Add(-2 * time.Hour), QueueDepth: 100})
	pc.Record("q1", forecast.TimeSample{Timestamp: now, QueueDepth: 10})

	samples := pc.GetSamples("q1", now.Add(-3*time.Hour), time.Time{})
	if len(samples) != 1 {
		t.Fatalf("expected 1 sample after trim, got %d", len(samples))
	}
}

func TestPatternCollector_HourlyPatterns(t *testing.T) {
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	// Add samples for different hours
	for h := 0; h < 24; h++ {
		ts := time.Date(now.Year(), now.Month(), now.Day()-1, h, 0, 0, 0, time.UTC)
		depth := float64(10 + h*2) // increasing depth throughout day
		pc.Record("q1", forecast.TimeSample{Timestamp: ts, QueueDepth: depth, ProcessingRate: 5, Occupancy: 0.5})
	}

	patterns := pc.AnalyzeHourlyPatterns("q1")
	if len(patterns) != 24 {
		t.Fatalf("expected 24 hourly patterns, got %d", len(patterns))
	}

	// Later hours should have higher depth
	if patterns[23].AvgDepth <= patterns[0].AvgDepth {
		t.Errorf("expected hour 23 depth > hour 0: %.1f vs %.1f", patterns[23].AvgDepth, patterns[0].AvgDepth)
	}
}

func TestPatternCollector_WeeklyPatterns(t *testing.T) {
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	// Add samples for each day of the week
	baseDate := time.Date(2026, 4, 27, 12, 0, 0, 0, time.UTC) // Monday
	for d := 0; d < 7; d++ {
		ts := baseDate.AddDate(0, 0, d)
		depth := float64(10 + d*5)
		pc.Record("q1", forecast.TimeSample{Timestamp: ts, QueueDepth: depth})
	}

	patterns := pc.AnalyzeWeeklyPatterns("q1")
	if len(patterns) != 7 {
		t.Fatalf("expected 7 weekly patterns, got %d", len(patterns))
	}
}

func TestPatternCollector_PeakWindows(t *testing.T) {
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	// Create a clear peak between 14:00-17:00
	for day := 0; day < 7; day++ {
		for h := 0; h < 24; h++ {
			ts := time.Date(now.Year(), now.Month(), now.Day()-day, h, 0, 0, 0, time.UTC)
			depth := 10.0
			if h >= 14 && h <= 17 {
				depth = 100.0 // peak
			}
			pc.Record("q1", forecast.TimeSample{Timestamp: ts, QueueDepth: depth})
		}
	}

	peaks := pc.PredictPeakWindows("q1", 3)
	if len(peaks) == 0 {
		t.Fatal("expected at least one peak window")
	}
	if peaks[0].PeakDepth < 50 {
		t.Errorf("expected high peak depth, got %.1f", peaks[0].PeakDepth)
	}
}

func TestPatternCollector_AutoscalePolicy(t *testing.T) {
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	for day := 0; day < 7; day++ {
		for h := 0; h < 24; h++ {
			ts := time.Date(now.Year(), now.Month(), now.Day()-day, h, 0, 0, 0, time.UTC)
			depth := float64(20 + h*3)
			pc.Record("q1", forecast.TimeSample{Timestamp: ts, QueueDepth: depth})
		}
	}

	policy := pc.GenerateAutoscalePolicy("q1", 5, 10)
	if policy == nil {
		t.Fatal("expected non-nil policy")
	}
	if policy.MinWorkers < 1 {
		t.Errorf("expected min workers >= 1, got %d", policy.MinWorkers)
	}
	if policy.MaxWorkers < policy.MinWorkers {
		t.Errorf("max (%d) should be >= min (%d)", policy.MaxWorkers, policy.MinWorkers)
	}
	if policy.CooldownSecs <= 0 {
		t.Errorf("expected positive cooldown, got %d", policy.CooldownSecs)
	}
	if policy.Reason == "" {
		t.Error("expected non-empty reason")
	}
}

func TestPatternCollector_EmptyQueue(t *testing.T) {
	pc := forecast.NewPatternCollector(24 * time.Hour)

	patterns := pc.AnalyzeHourlyPatterns("nonexistent")
	if patterns != nil {
		t.Errorf("expected nil for empty queue, got %v", patterns)
	}

	peaks := pc.PredictPeakWindows("nonexistent", 3)
	if peaks != nil {
		t.Errorf("expected nil peaks for empty queue")
	}

	policy := pc.GenerateAutoscalePolicy("nonexistent", 5, 10)
	if policy != nil {
		t.Errorf("expected nil policy for empty queue")
	}
}
