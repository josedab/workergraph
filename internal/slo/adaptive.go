// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package slo

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// BurnRateAlert defines a multi-burn-rate alerting threshold.
type BurnRateAlert struct {
	Name          string        `json:"name"`
	Window        time.Duration `json:"window"`
	BudgetPercent float64       `json:"budget_percent"` // e.g., 0.02 = 2% budget
	BurnRate      float64       `json:"burn_rate"`
	Severity      string        `json:"severity"`
}

// SLOBreach represents an SLO budget exhaustion event.
type SLOBreach struct {
	SLOID       string    `json:"slo_id"`
	SLOName     string    `json:"slo_name"`
	AlertName   string    `json:"alert_name"`
	BurnRate    float64   `json:"burn_rate"`
	Consumed    float64   `json:"consumed_percent"`
	Window      string    `json:"window"`
	Severity    string    `json:"severity"`
	DetectedAt  time.Time `json:"detected_at"`
}

// RingBuffer stores time-series metric values for sliding window computation.
type RingBuffer struct {
	mu       sync.RWMutex
	values   []ringEntry
	capacity int
	head     int
	count    int
}

type ringEntry struct {
	timestamp time.Time
	value     float64
	compliant bool
}

// NewRingBuffer creates a ring buffer with the given capacity.
func NewRingBuffer(capacity int) *RingBuffer {
	if capacity <= 0 {
		capacity = 8640 // 24h at 10s intervals
	}
	return &RingBuffer{
		values:   make([]ringEntry, capacity),
		capacity: capacity,
	}
}

// Add appends a value to the ring buffer.
func (rb *RingBuffer) Add(ts time.Time, value float64, compliant bool) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	idx := (rb.head + rb.count) % rb.capacity
	rb.values[idx] = ringEntry{timestamp: ts, value: value, compliant: compliant}
	if rb.count < rb.capacity {
		rb.count++
	} else {
		rb.head = (rb.head + 1) % rb.capacity
	}
}

// Query returns entries within the given time window.
func (rb *RingBuffer) Query(since time.Time) []ringEntry {
	rb.mu.RLock()
	defer rb.mu.RUnlock()

	var result []ringEntry
	for i := 0; i < rb.count; i++ {
		idx := (rb.head + i) % rb.capacity
		if !rb.values[idx].timestamp.Before(since) {
			result = append(result, rb.values[idx])
		}
	}
	return result
}

// ComplianceRate returns the percentage of compliant entries in the window.
func (rb *RingBuffer) ComplianceRate(since time.Time) float64 {
	entries := rb.Query(since)
	if len(entries) == 0 {
		return 1.0
	}
	compliant := 0
	for _, e := range entries {
		if e.compliant {
			compliant++
		}
	}
	return float64(compliant) / float64(len(entries))
}

// Mean returns the average value in the window.
func (rb *RingBuffer) Mean(since time.Time) float64 {
	entries := rb.Query(since)
	if len(entries) == 0 {
		return 0
	}
	sum := 0.0
	for _, e := range entries {
		sum += e.value
	}
	return sum / float64(len(entries))
}

// StdDev returns the standard deviation of values in the window.
func (rb *RingBuffer) StdDev(since time.Time) float64 {
	entries := rb.Query(since)
	if len(entries) < 2 {
		return 0
	}
	mean := 0.0
	for _, e := range entries {
		mean += e.value
	}
	mean /= float64(len(entries))

	variance := 0.0
	for _, e := range entries {
		d := e.value - mean
		variance += d * d
	}
	variance /= float64(len(entries) - 1)
	return math.Sqrt(variance)
}

// WindowConfig defines a rolling time window for SLO evaluation.
type WindowConfig struct {
	Name     string        `json:"name"`
	Duration time.Duration `json:"duration"`
}

// DefaultWindows returns the standard set of SLO evaluation windows.
func DefaultWindows() []WindowConfig {
	return []WindowConfig{
		{Name: "1h", Duration: time.Hour},
		{Name: "6h", Duration: 6 * time.Hour},
		{Name: "24h", Duration: 24 * time.Hour},
		{Name: "30d", Duration: 30 * 24 * time.Hour},
	}
}

// DefaultBurnRateAlerts returns the standard multi-burn-rate alert thresholds.
func DefaultBurnRateAlerts() []BurnRateAlert {
	return []BurnRateAlert{
		{Name: "fast_burn_1h", Window: time.Hour, BudgetPercent: 0.02, BurnRate: 14.4, Severity: "sev1"},
		{Name: "fast_burn_6h", Window: 6 * time.Hour, BudgetPercent: 0.05, BurnRate: 6.0, Severity: "sev2"},
		{Name: "slow_burn_24h", Window: 24 * time.Hour, BudgetPercent: 0.10, BurnRate: 3.0, Severity: "sev3"},
		{Name: "slow_burn_3d", Window: 72 * time.Hour, BudgetPercent: 0.20, BurnRate: 1.0, Severity: "sev4"},
	}
}

// AdaptiveComputer extends the basic SLO Computer with rolling windows,
// multi-burn-rate alerts, and adaptive thresholds from historical baselines.
type AdaptiveComputer struct {
	slos       store.SLOStore
	queues     store.QueueStore
	incidents  store.IncidentStore
	buffers    map[string]*RingBuffer // sloID -> ring buffer
	windows    []WindowConfig
	burnAlerts []BurnRateAlert
	baselines  map[string]*AdaptiveBaseline // sloID -> baseline
	breaches   []SLOBreach
	mu         sync.RWMutex
	results    map[string]map[string]domain.SLI         // sloID -> windowName -> SLI
	budgets    map[string]map[string]domain.ErrorBudget  // sloID -> windowName -> ErrorBudget
}

// AdaptiveBaseline stores learned thresholds from historical data.
type AdaptiveBaseline struct {
	SLOID          string    `json:"slo_id"`
	Mean           float64   `json:"mean"`
	StdDev         float64   `json:"std_dev"`
	P95            float64   `json:"p95"`
	P99            float64   `json:"p99"`
	SamplesCount   int       `json:"samples_count"`
	LastUpdated    time.Time `json:"last_updated"`
	AdaptiveTarget float64   `json:"adaptive_target"`
}

// NewAdaptiveComputer creates an adaptive SLO computer.
func NewAdaptiveComputer(slos store.SLOStore, queues store.QueueStore, incidents store.IncidentStore) *AdaptiveComputer {
	return &AdaptiveComputer{
		slos:       slos,
		queues:     queues,
		incidents:  incidents,
		buffers:    make(map[string]*RingBuffer),
		windows:    DefaultWindows(),
		burnAlerts: DefaultBurnRateAlerts(),
		baselines:  make(map[string]*AdaptiveBaseline),
		results:    make(map[string]map[string]domain.SLI),
		budgets:    make(map[string]map[string]domain.ErrorBudget),
	}
}

// Run starts the adaptive SLO computation loop.
func (ac *AdaptiveComputer) Run(ctx context.Context) error {
	if ac.slos == nil {
		return fmt.Errorf("adaptive slo: store is nil")
	}

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := ac.ComputeAll(ctx); err != nil {
				slog.Error("adaptive slo computation failed", "error", err)
			}
		}
	}
}

// ComputeAll evaluates all SLOs with rolling windows and burn-rate alerts.
func (ac *AdaptiveComputer) ComputeAll(ctx context.Context) error {
	slos, err := ac.slos.ListSLOs(ctx)
	if err != nil {
		return fmt.Errorf("adaptive slo: list slos: %w", err)
	}

	now := time.Now().UTC()
	ac.mu.Lock()
	defer ac.mu.Unlock()

	var newBreaches []SLOBreach

	for _, s := range slos {
		queue, err := ac.queues.GetQueue(ctx, s.QueueID)
		if err != nil {
			continue
		}

		value := metricValue(s.Metric, queue)

		// Get or create ring buffer
		buf, ok := ac.buffers[s.ID]
		if !ok {
			buf = NewRingBuffer(259200) // 30 days at 10s intervals
			ac.buffers[s.ID] = buf
		}

		target := ac.effectiveTarget(s)
		compliant := value <= target
		buf.Add(now, value, compliant)

		// Update baseline from historical data
		ac.updateBaseline(s.ID, buf, now)

		ac.recordWindowedResults(s.ID, value, target, compliant, buf, now)
		newBreaches = append(newBreaches, ac.detectBurnRateBreaches(s, buf, now)...)
	}

	ac.breaches = newBreaches
	return nil
}

// effectiveTarget returns s's adaptive target if a baseline has been
// learned for it, otherwise its configured target. Callers must hold ac.mu
// (matches ComputeAll's existing locking around baselines).
func (ac *AdaptiveComputer) effectiveTarget(s domain.SLO) float64 {
	target := s.Target
	if baseline, ok := ac.baselines[s.ID]; ok && baseline.AdaptiveTarget > 0 {
		target = baseline.AdaptiveTarget
	}
	return target
}

// recordWindowedResults computes and stores the SLI and error budget for
// sloID across every configured evaluation window. Callers must hold ac.mu.
func (ac *AdaptiveComputer) recordWindowedResults(sloID string, value, target float64, compliant bool, buf *RingBuffer, now time.Time) {
	if ac.results[sloID] == nil {
		ac.results[sloID] = make(map[string]domain.SLI)
	}
	if ac.budgets[sloID] == nil {
		ac.budgets[sloID] = make(map[string]domain.ErrorBudget)
	}

	for _, w := range ac.windows {
		windowStart := now.Add(-w.Duration)
		complianceRate := buf.ComplianceRate(windowStart)

		totalBudget := 1.0 - (target / 100.0)
		if totalBudget <= 0 {
			totalBudget = 0.1 // 10% default error budget
		}
		consumed := 1.0 - complianceRate
		remaining := totalBudget - consumed
		if remaining < 0 {
			remaining = 0
		}
		burnRate := 0.0
		if totalBudget > 0 {
			burnRate = consumed / totalBudget
		}

		status := domain.SLOStatus(remaining, totalBudget)

		ac.results[sloID][w.Name] = domain.SLI{
			SLOID:      sloID,
			Value:      value,
			Target:     target,
			Compliant:  compliant,
			Window:     w.Name,
			MeasuredAt: now,
		}

		ac.budgets[sloID][w.Name] = domain.ErrorBudget{
			SLOID:           sloID,
			TotalBudget:     totalBudget,
			ConsumedBudget:  consumed,
			RemainingBudget: remaining,
			BurnRate:        burnRate,
			Status:          status,
			MeasuredAt:      now,
		}
	}
}

// detectBurnRateBreaches evaluates s's configured burn-rate alerts against
// buf and returns any whose consumed budget has crossed the alert's
// threshold. Callers must hold ac.mu.
func (ac *AdaptiveComputer) detectBurnRateBreaches(s domain.SLO, buf *RingBuffer, now time.Time) []SLOBreach {
	var breaches []SLOBreach
	for _, alert := range ac.burnAlerts {
		windowStart := now.Add(-alert.Window)
		complianceRate := buf.ComplianceRate(windowStart)
		errorRate := 1.0 - complianceRate
		budgetConsumed := errorRate

		if budgetConsumed >= alert.BudgetPercent {
			breaches = append(breaches, SLOBreach{
				SLOID:      s.ID,
				SLOName:    s.Name,
				AlertName:  alert.Name,
				BurnRate:   budgetConsumed / alert.BudgetPercent,
				Consumed:   budgetConsumed * 100,
				Window:     alert.Window.String(),
				Severity:   alert.Severity,
				DetectedAt: now,
			})
		}
	}
	return breaches
}

func (ac *AdaptiveComputer) updateBaseline(sloID string, buf *RingBuffer, now time.Time) {
	// Use 7-day window to learn baseline
	entries := buf.Query(now.Add(-7 * 24 * time.Hour))
	if len(entries) < 100 {
		return
	}

	values := make([]float64, len(entries))
	for i, e := range entries {
		values[i] = e.value
	}

	mean := 0.0
	for _, v := range values {
		mean += v
	}
	mean /= float64(len(values))

	variance := 0.0
	for _, v := range values {
		d := v - mean
		variance += d * d
	}
	variance /= float64(len(values) - 1)
	stddev := math.Sqrt(variance)

	// Sort for percentiles
	sorted := make([]float64, len(values))
	copy(sorted, values)
	sortFloat64s(sorted)

	p95 := sorted[int(float64(len(sorted))*0.95)]
	p99 := sorted[int(float64(len(sorted))*0.99)]

	// Adaptive target: mean + 2*stddev (auto-adjusts to normal behavior)
	adaptiveTarget := mean + 2*stddev

	ac.baselines[sloID] = &AdaptiveBaseline{
		SLOID:          sloID,
		Mean:           mean,
		StdDev:         stddev,
		P95:            p95,
		P99:            p99,
		SamplesCount:   len(entries),
		LastUpdated:    now,
		AdaptiveTarget: adaptiveTarget,
	}
}

func metricValue(metric string, queue domain.Queue) float64 {
	switch metric {
	case "retry_rate":
		return queue.RetryRate
	case "backlog_depth":
		return float64(queue.BacklogDepth)
	case "drain_eta_seconds":
		return float64(queue.DrainETASeconds)
	case "risk_score":
		return queue.RiskScore
	default:
		return 0
	}
}

func sortFloat64s(values []float64) {
	for i := 1; i < len(values); i++ {
		key := values[i]
		j := i - 1
		for j >= 0 && values[j] > key {
			values[j+1] = values[j]
			j--
		}
		values[j+1] = key
	}
}

// GetSLIWindowed returns the SLI for a specific window.
func (ac *AdaptiveComputer) GetSLIWindowed(sloID, window string) (domain.SLI, bool) {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	if m, ok := ac.results[sloID]; ok {
		if sli, ok := m[window]; ok {
			return sli, true
		}
	}
	return domain.SLI{}, false
}

// GetBudgetWindowed returns the error budget for a specific window.
func (ac *AdaptiveComputer) GetBudgetWindowed(sloID, window string) (domain.ErrorBudget, bool) {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	if m, ok := ac.budgets[sloID]; ok {
		if b, ok := m[window]; ok {
			return b, true
		}
	}
	return domain.ErrorBudget{}, false
}

// GetBreaches returns current SLO breaches detected by burn-rate alerts.
func (ac *AdaptiveComputer) GetBreaches() []SLOBreach {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	result := make([]SLOBreach, len(ac.breaches))
	copy(result, ac.breaches)
	return result
}

// GetBaseline returns the adaptive baseline for an SLO.
func (ac *AdaptiveComputer) GetBaseline(sloID string) (*AdaptiveBaseline, bool) {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	b, ok := ac.baselines[sloID]
	return b, ok
}

// GetAllWindowedSLIs returns all SLIs across all windows.
func (ac *AdaptiveComputer) GetAllWindowedSLIs() map[string]map[string]domain.SLI {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	result := make(map[string]map[string]domain.SLI, len(ac.results))
	for k, v := range ac.results {
		m := make(map[string]domain.SLI, len(v))
		for wk, wv := range v {
			m[wk] = wv
		}
		result[k] = m
	}
	return result
}

// GetAllWindowedBudgets returns all error budgets across all windows.
func (ac *AdaptiveComputer) GetAllWindowedBudgets() map[string]map[string]domain.ErrorBudget {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	result := make(map[string]map[string]domain.ErrorBudget, len(ac.budgets))
	for k, v := range ac.budgets {
		m := make(map[string]domain.ErrorBudget, len(v))
		for wk, wv := range v {
			m[wk] = wv
		}
		result[k] = m
	}
	return result
}
