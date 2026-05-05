// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package forecast_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/forecast"
)

// --- GenerateCapacityPlan / Autoscale ---

func TestGenerateAutoscalePolicy_ValidData(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	for h := 0; h < 24; h++ {
		for d := 0; d < 7; d++ {
			ts := now.Add(-time.Duration(d*24+h) * time.Hour)
			depth := float64(50 + h*10) // varies by hour
			pc.Record("q-plan", forecast.TimeSample{
				Timestamp:      ts,
				QueueDepth:     depth,
				ProcessingRate: 20.0,
				WorkerCount:    5,
				Occupancy:      0.7,
			})
		}
	}

	policy := pc.GenerateAutoscalePolicy("q-plan", 5, 20.0)
	require.NotNil(t, policy)
	assert.Equal(t, "q-plan", policy.QueueID)
	assert.GreaterOrEqual(t, policy.MinWorkers, 1)
	assert.Greater(t, policy.MaxWorkers, policy.MinWorkers)
	assert.Greater(t, policy.ScaleUpAt, 0.0)
	assert.Greater(t, policy.ScaleDownAt, 0.0)
	assert.Equal(t, 300, policy.CooldownSecs)
	assert.NotEmpty(t, policy.Reason)
}

func TestGenerateAutoscalePolicy_ZeroWorkerCount(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	for h := 0; h < 24; h++ {
		pc.Record("q-zero", forecast.TimeSample{
			Timestamp:  now.Add(-time.Duration(h) * time.Hour),
			QueueDepth: 100,
		})
	}

	// Zero worker count — should not panic
	policy := pc.GenerateAutoscalePolicy("q-zero", 0, 10.0)
	require.NotNil(t, policy)
	assert.GreaterOrEqual(t, policy.MinWorkers, 1)
}

func TestGenerateAutoscalePolicy_ZeroThroughput(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	for h := 0; h < 24; h++ {
		pc.Record("q-tp", forecast.TimeSample{
			Timestamp:  now.Add(-time.Duration(h) * time.Hour),
			QueueDepth: 50,
		})
	}

	// Zero throughput per worker — should use default
	policy := pc.GenerateAutoscalePolicy("q-tp", 3, 0)
	require.NotNil(t, policy)
	assert.Greater(t, policy.MaxWorkers, 0)
}

func TestGenerateAutoscalePolicy_NoData(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	policy := pc.GenerateAutoscalePolicy("no-data", 5, 10.0)
	assert.Nil(t, policy)
}

// --- PredictPeakWindows ---

func TestPredictPeakWindows_WithData(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	for d := 0; d < 7; d++ {
		for h := 0; h < 24; h++ {
			ts := now.Add(-time.Duration(d*24+h) * time.Hour)
			depth := 10.0
			if h >= 14 && h <= 16 { // peak hours
				depth = 500.0
			}
			pc.Record("q-peak", forecast.TimeSample{
				Timestamp:  ts,
				QueueDepth: depth,
			})
		}
	}

	windows := pc.PredictPeakWindows("q-peak", 3)
	assert.NotEmpty(t, windows)
	for _, w := range windows {
		assert.Greater(t, w.PeakDepth, 0.0)
		assert.GreaterOrEqual(t, w.Confidence, 0.0)
		assert.LessOrEqual(t, w.Confidence, 1.0)
	}
}

func TestPredictPeakWindows_NoData(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	windows := pc.PredictPeakWindows("empty", 3)
	assert.Nil(t, windows)
}

// --- AnalyzeHourlyPatterns ---

func TestAnalyzeHourlyPatterns_Complete(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	for h := 0; h < 24; h++ {
		for d := 0; d < 3; d++ {
			pc.Record("q-hourly", forecast.TimeSample{
				Timestamp:  now.Add(-time.Duration(d*24+h) * time.Hour),
				QueueDepth: float64(h * 10),
				Occupancy:  0.5,
			})
		}
	}

	patterns := pc.AnalyzeHourlyPatterns("q-hourly")
	assert.Len(t, patterns, 24)
	for _, p := range patterns {
		assert.GreaterOrEqual(t, p.Hour, 0)
		assert.LessOrEqual(t, p.Hour, 23)
	}
}

func TestAnalyzeHourlyPatterns_NoData(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	patterns := pc.AnalyzeHourlyPatterns("nonexistent")
	assert.Nil(t, patterns)
}

// --- AnalyzeWeeklyPatterns ---

func TestAnalyzeWeeklyPatterns_Complete(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(30 * 24 * time.Hour)

	now := time.Now().UTC()
	for d := 0; d < 30; d++ {
		pc.Record("q-weekly", forecast.TimeSample{
			Timestamp:  now.Add(-time.Duration(d) * 24 * time.Hour),
			QueueDepth: float64(d * 5),
		})
	}

	patterns := pc.AnalyzeWeeklyPatterns("q-weekly")
	assert.Len(t, patterns, 7)
}

// --- Record and GetSamples ---

func TestRecord_GetSamples(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(1 * time.Hour)

	now := time.Now().UTC()
	pc.Record("q-test", forecast.TimeSample{QueueDepth: 10})
	pc.Record("q-test", forecast.TimeSample{QueueDepth: 20})

	samples := pc.GetSamples("q-test", now.Add(-time.Minute), time.Time{})
	assert.Len(t, samples, 2)
}

func TestRecord_TrimsOldSamples(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(100 * time.Millisecond)

	pc.Record("q-trim", forecast.TimeSample{QueueDepth: 10})
	time.Sleep(200 * time.Millisecond)
	pc.Record("q-trim", forecast.TimeSample{QueueDepth: 20})

	samples := pc.GetSamples("q-trim", time.Now().Add(-1*time.Hour), time.Time{})
	assert.Equal(t, 1, len(samples))
}

func TestNewPatternCollector_DefaultMaxAge(t *testing.T) {
	t.Parallel()
	pc := forecast.NewPatternCollector(0)
	assert.NotNil(t, pc)
}
