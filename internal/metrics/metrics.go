// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package metrics collects and exposes Prometheus-compatible metrics for WorkerGraph internals.
package metrics

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// MetricPoint represents a single time-series data point.
type MetricPoint struct {
	Timestamp    time.Time `json:"timestamp"`
	QueueID      string    `json:"queue_id"`
	BacklogDepth int       `json:"backlog_depth"`
	RetryRate    float64   `json:"retry_rate"`
	WorkerCount  int       `json:"worker_count"`
	RiskScore    float64   `json:"risk_score"`
}

// RollupPoint represents an aggregated time-series data point.
type RollupPoint struct {
	Timestamp       time.Time `json:"timestamp"`
	QueueID         string    `json:"queue_id"`
	Resolution      string    `json:"resolution"`
	BacklogDepthAvg float64   `json:"backlog_depth_avg"`
	BacklogDepthMax int       `json:"backlog_depth_max"`
	BacklogDepthMin int       `json:"backlog_depth_min"`
	RetryRateAvg    float64   `json:"retry_rate_avg"`
	RetryRateP95    float64   `json:"retry_rate_p95"`
	WorkerCountAvg  float64   `json:"worker_count_avg"`
	WorkerCountMax  int       `json:"worker_count_max"`
	RiskScoreAvg    float64   `json:"risk_score_avg"`
	RiskScoreMax    float64   `json:"risk_score_max"`
	SampleCount     int       `json:"sample_count"`
}

// MetricsStore provides in-memory time-series storage with rollup support.
type MetricsStore struct {
	mu      sync.RWMutex
	points  []MetricPoint
	rollups []RollupPoint
	maxAge  time.Duration
}

// NewMetricsStore creates a new metrics store with the given max retention.
func NewMetricsStore(maxAge time.Duration) *MetricsStore {
	if maxAge <= 0 {
		maxAge = 30 * 24 * time.Hour // 30 days default
	}
	return &MetricsStore{
		points:  make([]MetricPoint, 0, 10000),
		rollups: make([]RollupPoint, 0, 1000),
		maxAge:  maxAge,
	}
}

// Record stores a metric point.
func (s *MetricsStore) Record(point MetricPoint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if point.Timestamp.IsZero() {
		point.Timestamp = time.Now().UTC()
	}
	s.points = append(s.points, point)
}

// Query returns metric points for a queue within the given time range and resolution.
func (s *MetricsStore) Query(queueID string, start, end time.Time, resolution time.Duration) []RollupPoint {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if end.IsZero() {
		end = time.Now().UTC()
	}
	if start.IsZero() {
		start = end.Add(-24 * time.Hour)
	}

	// If resolution matches a rollup level, return rollups
	resName := resolutionName(resolution)
	if resName != "1m" {
		var results []RollupPoint
		for _, r := range s.rollups {
			if r.QueueID != queueID || r.Resolution != resName {
				continue
			}
			if r.Timestamp.Before(start) || r.Timestamp.After(end) {
				continue
			}
			results = append(results, r)
		}
		if len(results) > 0 {
			sort.Slice(results, func(i, j int) bool { return results[i].Timestamp.Before(results[j].Timestamp) })
			return results
		}
	}

	// Otherwise aggregate raw points
	var filtered []MetricPoint
	for _, p := range s.points {
		if p.QueueID != queueID {
			continue
		}
		if p.Timestamp.Before(start) || p.Timestamp.After(end) {
			continue
		}
		filtered = append(filtered, p)
	}

	if len(filtered) == 0 {
		return nil
	}

	return aggregatePoints(filtered, resolution, queueID)
}

// Recorder periodically snapshots queue metrics from the store.
type Recorder struct {
	queues  store.QueueStore
	workers store.WorkerStore
	store   *MetricsStore
}

// NewRecorder creates a metrics recorder that snapshots queue state.
func NewRecorder(queues store.QueueStore, workers store.WorkerStore, metricsStore *MetricsStore) *Recorder {
	return &Recorder{queues: queues, workers: workers, store: metricsStore}
}

// Run starts periodic metric recording at 1-minute resolution.
func (r *Recorder) Run(ctx context.Context) error {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	// Rollup ticker every hour
	rollupTicker := time.NewTicker(time.Hour)
	defer rollupTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			r.snapshot(ctx)
		case <-rollupTicker.C:
			r.performRollups()
		}
	}
}

func (r *Recorder) snapshot(ctx context.Context) {
	now := time.Now().UTC()

	queues, err := r.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return
	}

	workers, _ := r.workers.ListWorkers(ctx, domain.WorkerFilters{})
	workersByQueue := make(map[string]int)
	for _, w := range workers {
		workersByQueue[w.PoolID]++
	}

	for _, q := range queues {
		r.store.Record(MetricPoint{
			Timestamp:    now,
			QueueID:      q.ID,
			BacklogDepth: q.BacklogDepth,
			RetryRate:    q.RetryRate,
			WorkerCount:  workersByQueue[q.ID],
			RiskScore:    q.RiskScore,
		})
	}
}

func (r *Recorder) performRollups() {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	now := time.Now().UTC()

	// Group points by queue and hour for 1h rollups
	type groupKey struct {
		queueID string
		hour    time.Time
	}
	groups := make(map[groupKey][]MetricPoint)
	for _, p := range r.store.points {
		h := p.Timestamp.Truncate(time.Hour)
		key := groupKey{queueID: p.QueueID, hour: h}
		groups[key] = append(groups[key], p)
	}

	for key, points := range groups {
		if now.Sub(key.hour) < time.Hour {
			continue // Don't rollup the current hour
		}
		rollup := computeRollup(points, key.queueID, key.hour, "1h")
		r.store.rollups = append(r.store.rollups, rollup)
	}

	// Cleanup old raw points (keep 2 hours)
	cutoff := now.Add(-2 * time.Hour)
	kept := r.store.points[:0]
	for _, p := range r.store.points {
		if p.Timestamp.After(cutoff) {
			kept = append(kept, p)
		}
	}
	r.store.points = kept

	// Perform 1h → 1d rollups
	type dayKey struct {
		queueID string
		day     time.Time
	}
	dayGroups := make(map[dayKey][]RollupPoint)
	for _, rp := range r.store.rollups {
		if rp.Resolution != "1h" {
			continue
		}
		d := rp.Timestamp.Truncate(24 * time.Hour)
		dKey := dayKey{queueID: rp.QueueID, day: d}
		dayGroups[dKey] = append(dayGroups[dKey], rp)
	}

	for key, hourRollups := range dayGroups {
		if now.Sub(key.day) < 24*time.Hour {
			continue
		}
		if len(hourRollups) < 2 {
			continue
		}
		dayRollup := aggregateRollups(hourRollups, key.queueID, key.day, "1d")
		r.store.rollups = append(r.store.rollups, dayRollup)
	}

	// Cleanup old rollups
	rollupCutoff := now.Add(-r.store.maxAge)
	keptRollups := r.store.rollups[:0]
	for _, rp := range r.store.rollups {
		if rp.Timestamp.After(rollupCutoff) {
			keptRollups = append(keptRollups, rp)
		}
	}
	r.store.rollups = keptRollups
}

func computeRollup(points []MetricPoint, queueID string, ts time.Time, resolution string) RollupPoint {
	if len(points) == 0 {
		return RollupPoint{Timestamp: ts, QueueID: queueID, Resolution: resolution}
	}

	var backlogSum, retrySum, workerSum, riskSum float64
	backlogMax := 0
	backlogMin := math.MaxInt32
	workerMax := 0
	riskMax := 0.0
	retryValues := make([]float64, 0, len(points))

	for _, p := range points {
		backlogSum += float64(p.BacklogDepth)
		retrySum += p.RetryRate
		workerSum += float64(p.WorkerCount)
		riskSum += p.RiskScore
		retryValues = append(retryValues, p.RetryRate)

		if p.BacklogDepth > backlogMax {
			backlogMax = p.BacklogDepth
		}
		if p.BacklogDepth < backlogMin {
			backlogMin = p.BacklogDepth
		}
		if p.WorkerCount > workerMax {
			workerMax = p.WorkerCount
		}
		if p.RiskScore > riskMax {
			riskMax = p.RiskScore
		}
	}

	n := float64(len(points))
	sort.Float64s(retryValues)
	p95Idx := int(math.Ceil(0.95*n)) - 1
	if p95Idx < 0 {
		p95Idx = 0
	}
	if p95Idx >= len(retryValues) {
		p95Idx = len(retryValues) - 1
	}

	return RollupPoint{
		Timestamp:       ts,
		QueueID:         queueID,
		Resolution:      resolution,
		BacklogDepthAvg: backlogSum / n,
		BacklogDepthMax: backlogMax,
		BacklogDepthMin: backlogMin,
		RetryRateAvg:    retrySum / n,
		RetryRateP95:    retryValues[p95Idx],
		WorkerCountAvg:  workerSum / n,
		WorkerCountMax:  workerMax,
		RiskScoreAvg:    riskSum / n,
		RiskScoreMax:    riskMax,
		SampleCount:     len(points),
	}
}

func aggregateRollups(rollups []RollupPoint, queueID string, ts time.Time, resolution string) RollupPoint {
	if len(rollups) == 0 {
		return RollupPoint{Timestamp: ts, QueueID: queueID, Resolution: resolution}
	}

	var backlogSum, retrySum, workerSum, riskSum float64
	backlogMax := 0
	backlogMin := math.MaxInt32
	workerMax := 0
	riskMax := 0.0
	totalSamples := 0

	for _, r := range rollups {
		w := float64(r.SampleCount)
		backlogSum += r.BacklogDepthAvg * w
		retrySum += r.RetryRateAvg * w
		workerSum += r.WorkerCountAvg * w
		riskSum += r.RiskScoreAvg * w
		totalSamples += r.SampleCount

		if r.BacklogDepthMax > backlogMax {
			backlogMax = r.BacklogDepthMax
		}
		if r.BacklogDepthMin < backlogMin {
			backlogMin = r.BacklogDepthMin
		}
		if r.WorkerCountMax > workerMax {
			workerMax = r.WorkerCountMax
		}
		if r.RiskScoreMax > riskMax {
			riskMax = r.RiskScoreMax
		}
	}

	n := float64(totalSamples)
	if n == 0 {
		n = 1
	}

	return RollupPoint{
		Timestamp:       ts,
		QueueID:         queueID,
		Resolution:      resolution,
		BacklogDepthAvg: backlogSum / n,
		BacklogDepthMax: backlogMax,
		BacklogDepthMin: backlogMin,
		RetryRateAvg:    retrySum / n,
		RetryRateP95:    0, // P95 not computable from rollups
		WorkerCountAvg:  workerSum / n,
		WorkerCountMax:  workerMax,
		RiskScoreAvg:    riskSum / n,
		RiskScoreMax:    riskMax,
		SampleCount:     totalSamples,
	}
}

func aggregatePoints(points []MetricPoint, resolution time.Duration, queueID string) []RollupPoint {
	type bucketKey struct {
		ts time.Time
	}

	buckets := make(map[bucketKey][]MetricPoint)
	for _, p := range points {
		bk := bucketKey{ts: p.Timestamp.Truncate(resolution)}
		buckets[bk] = append(buckets[bk], p)
	}

	var results []RollupPoint
	resName := resolutionName(resolution)
	for key, pts := range buckets {
		results = append(results, computeRollup(pts, queueID, key.ts, resName))
	}

	sort.Slice(results, func(i, j int) bool { return results[i].Timestamp.Before(results[j].Timestamp) })
	return results
}

func resolutionName(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return "1d"
	case d >= time.Hour:
		return "1h"
	case d >= 5*time.Minute:
		return "5m"
	default:
		return "1m"
	}
}
