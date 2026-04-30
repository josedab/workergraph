// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package adapter

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestRecordEnvelopeAndGetMetrics(t *testing.T) {
	mt := NewMetricsTracker(20)
	mt.RecordEnvelope("adapter-a", "queue")
	mt.RecordEnvelope("adapter-a", "worker")
	mt.RecordEnvelope("adapter-a", "queue")

	m := mt.GetMetrics("adapter-a")
	if m.EnvelopeCount != 3 {
		t.Fatalf("expected 3 envelopes, got %d", m.EnvelopeCount)
	}
	if m.EntityTypeCoverage["queue"] != 2 {
		t.Fatalf("expected 2 queue envelopes, got %d", m.EntityTypeCoverage["queue"])
	}
	if m.EntityTypeCoverage["worker"] != 1 {
		t.Fatalf("expected 1 worker envelope, got %d", m.EntityTypeCoverage["worker"])
	}
	if m.LastEnvelopeAt.IsZero() {
		t.Fatal("expected non-zero LastEnvelopeAt")
	}
}

func TestRecordErrorAndGetMetrics(t *testing.T) {
	mt := NewMetricsTracker(20)
	mt.RecordEnvelope("adapter-a", "queue")
	mt.RecordError("adapter-a")
	mt.RecordError("adapter-a")

	m := mt.GetMetrics("adapter-a")
	if m.ErrorCount != 2 {
		t.Fatalf("expected 2 errors, got %d", m.ErrorCount)
	}
}

func TestGetMetricsUnknownAdapter(t *testing.T) {
	mt := NewMetricsTracker(20)
	m := mt.GetMetrics("nonexistent")
	if m.QualityScore != 0 {
		t.Fatalf("expected quality score 0 for unknown adapter, got %d", m.QualityScore)
	}
	if m.EnvelopeCount != 0 {
		t.Fatalf("expected 0 envelopes for unknown adapter, got %d", m.EnvelopeCount)
	}
}

func TestComputeQualityScoreFreshness(t *testing.T) {
	mt := NewMetricsTracker(20)
	// Record recent envelope: freshness should be 30
	mt.RecordEnvelope("fresh", "queue")
	m := mt.GetMetrics("fresh")
	if m.QualityScore == 0 {
		t.Fatal("expected non-zero quality score for fresh adapter")
	}

	// Simulate stale adapter by manipulating internal data
	mt.mu.Lock()
	mt.metrics["stale"] = &adapterMetricsData{
		entityTypes:    make(map[string]*atomic.Int64),
		lastEnvelopeAt: time.Now().Add(-10 * time.Minute),
	}
	mt.metrics["stale"].envelopeCount.Store(100)
	mt.mu.Unlock()

	m = mt.GetMetrics("stale")
	// Freshness should be 0 (>5min), completeness 0 (no entity types), consistency 25 (no errors), throughput 20
	if m.QualityScore > 50 {
		t.Fatalf("expected low quality score for stale adapter, got %d", m.QualityScore)
	}
}

func TestComputeQualityScoreCompleteness(t *testing.T) {
	mt := NewMetricsTracker(20)
	// Record envelopes with multiple entity types
	for i := 0; i < 100; i++ {
		mt.RecordEnvelope("complete", "queue")
		mt.RecordEnvelope("complete", "worker")
		mt.RecordEnvelope("complete", "job")
	}
	m := mt.GetMetrics("complete")
	// 3 entity types * 8 = 24 completeness
	if m.QualityScore < 60 {
		t.Fatalf("expected high quality score for adapter with multiple entity types, got %d", m.QualityScore)
	}
}

func TestComputeQualityScoreConsistency(t *testing.T) {
	mt := NewMetricsTracker(20)

	// High error rate: >50%
	mt.mu.Lock()
	mt.metrics["errors"] = &adapterMetricsData{
		entityTypes:    make(map[string]*atomic.Int64),
		lastEnvelopeAt: time.Now(),
	}
	mt.metrics["errors"].envelopeCount.Store(100)
	mt.metrics["errors"].errorCount.Store(60) // 60% error rate
	mt.mu.Unlock()

	m := mt.GetMetrics("errors")
	// Consistency should be 0 (>50% error rate)
	if m.QualityScore > 75 {
		t.Fatalf("expected lower quality score for high error rate, got %d", m.QualityScore)
	}
}

func TestCheckAndDisableSkipLowVolume(t *testing.T) {
	mt := NewMetricsTracker(50)
	// Only 5 envelopes - should not be disabled even with low quality
	for i := 0; i < 5; i++ {
		mt.RecordEnvelope("low-volume", "queue")
		mt.RecordError("low-volume")
	}
	disabled := mt.CheckAndDisable()
	if len(disabled) != 0 {
		t.Fatalf("expected no disabled adapters for low volume, got %v", disabled)
	}
	if mt.IsDisabled("low-volume") {
		t.Fatal("low volume adapter should not be disabled")
	}
}

func TestCheckAndDisableBelowThreshold(t *testing.T) {
	mt := NewMetricsTracker(90) // Very high threshold

	// Create adapter with enough volume but low quality
	mt.mu.Lock()
	mt.metrics["poor"] = &adapterMetricsData{
		entityTypes:    make(map[string]*atomic.Int64),
		lastEnvelopeAt: time.Now().Add(-10 * time.Minute), // Stale
	}
	mt.metrics["poor"].envelopeCount.Store(100)
	mt.metrics["poor"].errorCount.Store(80) // 80% error rate
	mt.mu.Unlock()

	disabled := mt.CheckAndDisable()
	if len(disabled) != 1 || disabled[0] != "poor" {
		t.Fatalf("expected 'poor' to be disabled, got %v", disabled)
	}
	if !mt.IsDisabled("poor") {
		t.Fatal("adapter should be disabled")
	}

	// Second call should not re-disable
	disabled2 := mt.CheckAndDisable()
	if len(disabled2) != 0 {
		t.Fatalf("expected no newly disabled on second call, got %v", disabled2)
	}
}

func TestIsDisabledUnknown(t *testing.T) {
	mt := NewMetricsTracker(20)
	if mt.IsDisabled("nonexistent") {
		t.Fatal("unknown adapter should not be disabled")
	}
}

func TestDefaultThreshold(t *testing.T) {
	mt := NewMetricsTracker(0) // Should default to 20
	if mt.threshold != 20 {
		t.Fatalf("expected default threshold 20, got %d", mt.threshold)
	}

	mt2 := NewMetricsTracker(-5) // Should also default to 20
	if mt2.threshold != 20 {
		t.Fatalf("expected default threshold 20 for negative, got %d", mt2.threshold)
	}
}

func TestGetAllMetrics(t *testing.T) {
	mt := NewMetricsTracker(20)
	mt.RecordEnvelope("a", "queue")
	mt.RecordEnvelope("b", "worker")

	all := mt.GetAllMetrics()
	if len(all) != 2 {
		t.Fatalf("expected 2 adapters, got %d", len(all))
	}
	if all["a"].EnvelopeCount != 1 || all["b"].EnvelopeCount != 1 {
		t.Fatalf("unexpected metrics: %+v", all)
	}
}
