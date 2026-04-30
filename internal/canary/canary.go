// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package canary provides synthetic canary job injection for proactive queue health monitoring.
package canary

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"sync"
	"time"
)

// CanaryStatus represents the outcome of a canary probe.
type CanaryStatus string

const (
	CanaryStatusPending  CanaryStatus = "pending"
	CanaryStatusSuccess  CanaryStatus = "success"
	CanaryStatusFailed   CanaryStatus = "failed"
	CanaryStatusTimeout  CanaryStatus = "timeout"
)

// ProbeConfig defines a canary probe for a specific queue.
type ProbeConfig struct {
	QueueID       string        `yaml:"queue_id" json:"queue_id"`
	QueueName     string        `yaml:"queue_name" json:"queue_name"`
	Technology    string        `yaml:"technology" json:"technology"`
	Interval      time.Duration `yaml:"interval" json:"interval"`
	Timeout       time.Duration `yaml:"timeout" json:"timeout"`
	PayloadSize   int           `yaml:"payload_size" json:"payload_size"`
}

// ProbeResult records the outcome of a single canary injection.
type ProbeResult struct {
	ID         string        `json:"id"`
	QueueID    string        `json:"queue_id"`
	Status     CanaryStatus  `json:"status"`
	Latency    time.Duration `json:"latency"`
	InjectedAt time.Time    `json:"injected_at"`
	CompletedAt time.Time   `json:"completed_at,omitempty"`
	Error      string        `json:"error,omitempty"`
}

// QueueHealthScore represents the derived health score from canary results.
type QueueHealthScore struct {
	QueueID          string        `json:"queue_id"`
	QueueName        string        `json:"queue_name"`
	HealthScore      float64       `json:"health_score"`
	SuccessRate      float64       `json:"success_rate"`
	AvgLatency       time.Duration `json:"avg_latency"`
	P95Latency       time.Duration `json:"p95_latency"`
	LastProbeAt      time.Time     `json:"last_probe_at"`
	ConsecutiveFails int           `json:"consecutive_fails"`
	TotalProbes      int           `json:"total_probes"`
}

// Alert represents a canary-triggered alert.
type Alert struct {
	ID        string    `json:"id"`
	QueueID   string    `json:"queue_id"`
	QueueName string    `json:"queue_name"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	Severity  string    `json:"severity"`
	CreatedAt time.Time `json:"created_at"`
}

// ProbeFunc is the function signature for injecting a canary job.
// Implementations are adapter-specific (e.g., enqueue to Redis for Sidekiq).
type ProbeFunc func(ctx context.Context, queueID string, payload []byte) error

// CompleteFunc is the function signature for checking canary job completion.
type CompleteFunc func(ctx context.Context, queueID, probeID string) (bool, error)

// Framework manages canary probes across monitored queues.
type Framework struct {
	mu            sync.RWMutex
	configs       map[string]ProbeConfig
	results       map[string][]ProbeResult // queueID -> results
	maxResults    int
	probeFunc     ProbeFunc
	completeFunc  CompleteFunc
	alertCallback func(Alert)
	seq           int64
}

// NewFramework creates a canary framework.
func NewFramework(probeFunc ProbeFunc, completeFunc CompleteFunc) *Framework {
	return &Framework{
		configs:    make(map[string]ProbeConfig),
		results:    make(map[string][]ProbeResult),
		maxResults: 1000,
		probeFunc:  probeFunc,
		completeFunc: completeFunc,
	}
}

// SetAlertCallback sets the function called when a canary alert is triggered.
func (f *Framework) SetAlertCallback(cb func(Alert)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alertCallback = cb
}

// Configure adds or updates a probe configuration.
func (f *Framework) Configure(cfg ProbeConfig) {
	if cfg.Interval <= 0 {
		cfg.Interval = time.Minute
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.PayloadSize <= 0 {
		cfg.PayloadSize = 64
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.configs[cfg.QueueID] = cfg
}

// GetConfigs returns all configured probes.
func (f *Framework) GetConfigs() []ProbeConfig {
	f.mu.RLock()
	defer f.mu.RUnlock()
	result := make([]ProbeConfig, 0, len(f.configs))
	for _, c := range f.configs {
		result = append(result, c)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].QueueID < result[j].QueueID })
	return result
}

// InjectProbe sends a canary job to the specified queue.
func (f *Framework) InjectProbe(ctx context.Context, queueID string) (*ProbeResult, error) {
	f.mu.Lock()
	cfg, ok := f.configs[queueID]
	if !ok {
		f.mu.Unlock()
		return nil, fmt.Errorf("canary: no probe configured for queue %q", queueID)
	}

	f.seq++
	result := ProbeResult{
		ID:         fmt.Sprintf("canary_%s_%d", queueID, f.seq),
		QueueID:    queueID,
		Status:     CanaryStatusPending,
		InjectedAt: time.Now().UTC(),
	}
	f.mu.Unlock()

	// Generate probe payload
	payload := make([]byte, cfg.PayloadSize)
	for i := range payload {
		payload[i] = byte('A' + (i % 26))
	}

	// Inject the probe
	start := time.Now()
	if f.probeFunc != nil {
		probeCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()

		if err := f.probeFunc(probeCtx, queueID, payload); err != nil {
			result.Status = CanaryStatusFailed
			result.Error = "canary probe failed"
			result.CompletedAt = time.Now().UTC()
			result.Latency = time.Since(start)
		} else {
			result.Status = CanaryStatusSuccess
			result.CompletedAt = time.Now().UTC()
			result.Latency = time.Since(start)
		}
	} else {
		// No probe function = simulated success
		result.Status = CanaryStatusSuccess
		result.CompletedAt = time.Now().UTC()
		result.Latency = time.Since(start)
	}

	// Record result
	f.mu.Lock()
	f.results[queueID] = append(f.results[queueID], result)
	if len(f.results[queueID]) > f.maxResults {
		f.results[queueID] = f.results[queueID][len(f.results[queueID])-f.maxResults:]
	}
	f.mu.Unlock()

	// Check for alerts
	f.checkAlerts(queueID, cfg)

	return &result, nil
}

// GetResults returns recent probe results for a queue.
func (f *Framework) GetResults(queueID string) []ProbeResult {
	f.mu.RLock()
	defer f.mu.RUnlock()
	results := f.results[queueID]
	out := make([]ProbeResult, len(results))
	copy(out, results)
	return out
}

// ComputeHealthScore derives a health score from recent canary results.
func (f *Framework) ComputeHealthScore(queueID string) *QueueHealthScore {
	f.mu.RLock()
	defer f.mu.RUnlock()

	cfg := f.configs[queueID]
	results := f.results[queueID]
	if len(results) == 0 {
		return &QueueHealthScore{
			QueueID:     queueID,
			QueueName:   cfg.QueueName,
			HealthScore: 1.0,
		}
	}

	// Use last 100 results for scoring
	recent := results
	if len(recent) > 100 {
		recent = recent[len(recent)-100:]
	}

	successes := 0
	var latencies []time.Duration
	consecutiveFails := 0
	lastFailed := false

	for _, r := range recent {
		if r.Status == CanaryStatusSuccess {
			successes++
			latencies = append(latencies, r.Latency)
			if lastFailed {
				consecutiveFails = 0
			}
			lastFailed = false
		} else {
			if lastFailed {
				consecutiveFails++
			} else {
				consecutiveFails = 1
			}
			lastFailed = true
		}
	}

	successRate := float64(successes) / float64(len(recent))

	var avgLatency, p95Latency time.Duration
	if len(latencies) > 0 {
		var sum time.Duration
		for _, l := range latencies {
			sum += l
		}
		avgLatency = sum / time.Duration(len(latencies))

		sorted := make([]time.Duration, len(latencies))
		copy(sorted, latencies)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		p95Idx := int(math.Ceil(0.95*float64(len(sorted)))) - 1
		if p95Idx < 0 {
			p95Idx = 0
		}
		if p95Idx >= len(sorted) {
			p95Idx = len(sorted) - 1
		}
		p95Latency = sorted[p95Idx]
	}

	// Health score: weighted combination of success rate and latency
	healthScore := successRate * 0.7
	if p95Latency > 0 && p95Latency < 10*time.Second {
		latencyScore := 1.0 - float64(p95Latency)/float64(10*time.Second)
		healthScore += latencyScore * 0.3
	}

	return &QueueHealthScore{
		QueueID:          queueID,
		QueueName:        cfg.QueueName,
		HealthScore:      math.Min(1.0, healthScore),
		SuccessRate:      successRate,
		AvgLatency:       avgLatency,
		P95Latency:       p95Latency,
		LastProbeAt:      recent[len(recent)-1].InjectedAt,
		ConsecutiveFails: consecutiveFails,
		TotalProbes:      len(results),
	}
}

// Run starts periodic canary probes for all configured queues.
func (f *Framework) Run(ctx context.Context) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	lastRun := make(map[string]time.Time)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-ticker.C:
			f.mu.RLock()
			configs := make([]ProbeConfig, 0, len(f.configs))
			for _, c := range f.configs {
				configs = append(configs, c)
			}
			f.mu.RUnlock()

			for _, cfg := range configs {
				last, ok := lastRun[cfg.QueueID]
				if ok && now.Sub(last) < cfg.Interval {
					continue
				}
				lastRun[cfg.QueueID] = now

				result, err := f.InjectProbe(ctx, cfg.QueueID)
				if err != nil {
					slog.Error("canary: probe failed", "queue", cfg.QueueID, "error", err)
					continue
				}
				slog.Debug("canary: probe completed",
					"queue", cfg.QueueID,
					"status", result.Status,
					"latency", result.Latency,
				)
			}
		}
	}
}

func (f *Framework) checkAlerts(queueID string, cfg ProbeConfig) {
	score := f.ComputeHealthScore(queueID)
	if score.ConsecutiveFails < 3 {
		return
	}

	f.mu.RLock()
	cb := f.alertCallback
	f.mu.RUnlock()

	if cb == nil {
		return
	}

	alert := Alert{
		ID:        fmt.Sprintf("canary_alert_%s_%d", queueID, time.Now().UnixNano()),
		QueueID:   queueID,
		QueueName: cfg.QueueName,
		Type:      "canary_failure",
		Message:   fmt.Sprintf("Canary probe failed %d consecutive times for queue %s", score.ConsecutiveFails, queueID),
		Severity:  "high",
		CreatedAt: time.Now().UTC(),
	}
	cb(alert)
}
