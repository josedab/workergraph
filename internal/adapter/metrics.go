// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package adapter

import (
	"sync"
	"sync/atomic"
	"time"
)

// AdapterMetrics tracks per-adapter operational metrics.
type AdapterMetrics struct {
	LastEnvelopeAt    time.Time `json:"last_envelope_at"`
	EnvelopeCount     int64     `json:"envelope_count"`
	ErrorCount        int64     `json:"error_count"`
	EntityTypeCoverage map[string]int64 `json:"entity_type_coverage"`
	QualityScore      int       `json:"quality_score"`
	Disabled          bool      `json:"disabled"`
	DisabledReason    string    `json:"disabled_reason,omitempty"`
}

// MetricsTracker tracks per-adapter metrics with thread safety.
type MetricsTracker struct {
	mu       sync.RWMutex
	metrics  map[string]*adapterMetricsData
	threshold int
}

type adapterMetricsData struct {
	lastEnvelopeAt    time.Time
	envelopeCount     atomic.Int64
	errorCount        atomic.Int64
	entityTypes       map[string]*atomic.Int64
	disabled          bool
	disabledReason    string
}

// NewMetricsTracker creates a new metrics tracker with the given quality threshold.
func NewMetricsTracker(qualityThreshold int) *MetricsTracker {
	if qualityThreshold <= 0 {
		qualityThreshold = 20
	}
	return &MetricsTracker{
		metrics:   make(map[string]*adapterMetricsData),
		threshold: qualityThreshold,
	}
}

func (mt *MetricsTracker) getOrCreate(name string) *adapterMetricsData {
	mt.mu.Lock()
	defer mt.mu.Unlock()
	if m, ok := mt.metrics[name]; ok {
		return m
	}
	m := &adapterMetricsData{
		entityTypes: make(map[string]*atomic.Int64),
	}
	mt.metrics[name] = m
	return m
}

// RecordEnvelope records a successful envelope from an adapter.
func (mt *MetricsTracker) RecordEnvelope(adapterName, entityType string) {
	m := mt.getOrCreate(adapterName)
	m.envelopeCount.Add(1)

	mt.mu.Lock()
	m.lastEnvelopeAt = time.Now().UTC()
	if _, ok := m.entityTypes[entityType]; !ok {
		m.entityTypes[entityType] = &atomic.Int64{}
	}
	m.entityTypes[entityType].Add(1)
	mt.mu.Unlock()
}

// RecordError records an error from an adapter.
func (mt *MetricsTracker) RecordError(adapterName string) {
	m := mt.getOrCreate(adapterName)
	m.errorCount.Add(1)
}

// GetMetrics returns computed metrics for an adapter.
func (mt *MetricsTracker) GetMetrics(adapterName string) AdapterMetrics {
	mt.mu.RLock()
	defer mt.mu.RUnlock()

	m, ok := mt.metrics[adapterName]
	if !ok {
		return AdapterMetrics{QualityScore: 0}
	}

	entityCoverage := make(map[string]int64)
	for et, count := range m.entityTypes {
		entityCoverage[et] = count.Load()
	}

	return AdapterMetrics{
		LastEnvelopeAt:     m.lastEnvelopeAt,
		EnvelopeCount:      m.envelopeCount.Load(),
		ErrorCount:         m.errorCount.Load(),
		EntityTypeCoverage: entityCoverage,
		QualityScore:       mt.computeQualityScore(m),
		Disabled:           m.disabled,
		DisabledReason:     m.disabledReason,
	}
}

// GetAllMetrics returns metrics for all tracked adapters.
func (mt *MetricsTracker) GetAllMetrics() map[string]AdapterMetrics {
	mt.mu.RLock()
	names := make([]string, 0, len(mt.metrics))
	for name := range mt.metrics {
		names = append(names, name)
	}
	mt.mu.RUnlock()

	result := make(map[string]AdapterMetrics, len(names))
	for _, name := range names {
		result[name] = mt.GetMetrics(name)
	}
	return result
}

// CheckAndDisable checks all adapters and disables those below the quality threshold.
func (mt *MetricsTracker) CheckAndDisable() []string {
	mt.mu.Lock()
	defer mt.mu.Unlock()

	var disabled []string
	for name, m := range mt.metrics {
		score := mt.computeQualityScore(m)
		if score < mt.threshold && !m.disabled && m.envelopeCount.Load() > 10 {
			m.disabled = true
			m.disabledReason = "quality score below threshold"
			disabled = append(disabled, name)
		}
	}
	return disabled
}

// IsDisabled checks if an adapter is disabled.
func (mt *MetricsTracker) IsDisabled(adapterName string) bool {
	mt.mu.RLock()
	defer mt.mu.RUnlock()
	m, ok := mt.metrics[adapterName]
	if !ok {
		return false
	}
	return m.disabled
}

// computeQualityScore calculates a 0-100 composite quality score.
func (mt *MetricsTracker) computeQualityScore(m *adapterMetricsData) int {
	total := m.envelopeCount.Load()
	errors := m.errorCount.Load()
	if total == 0 {
		return 0
	}

	// Freshness score (0-30): penalize if no data in last 2 minutes
	freshnessScore := 30
	since := time.Since(m.lastEnvelopeAt)
	if since > 5*time.Minute {
		freshnessScore = 0
	} else if since > 2*time.Minute {
		freshnessScore = 15
	}

	// Completeness score (0-25): based on entity type coverage
	entityCount := len(m.entityTypes)
	completenessScore := entityCount * 8
	if completenessScore > 25 {
		completenessScore = 25
	}

	// Consistency score (0-25): based on error rate
	consistencyScore := 25
	if total > 0 {
		errorRate := float64(errors) / float64(total)
		if errorRate > 0.5 {
			consistencyScore = 0
		} else if errorRate > 0.2 {
			consistencyScore = 10
		} else if errorRate > 0.05 {
			consistencyScore = 20
		}
	}

	// Throughput score (0-20): based on total envelope count
	throughputScore := 20
	if total < 10 {
		throughputScore = 5
	} else if total < 50 {
		throughputScore = 10
	} else if total < 100 {
		throughputScore = 15
	}

	score := freshnessScore + completenessScore + consistencyScore + throughputScore
	if score > 100 {
		score = 100
	}
	return score
}
