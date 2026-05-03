// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package canary

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"sync"
	"time"
)

// SLAConfig defines expected service level agreements for canary probes.
type SLAConfig struct {
	MaxLatency     time.Duration `yaml:"max_latency" json:"max_latency"`
	MinSuccessRate float64       `yaml:"min_success_rate" json:"min_success_rate"`
	MaxConsecFails int           `yaml:"max_consecutive_fails" json:"max_consecutive_fails"`
	Window         time.Duration `yaml:"window" json:"window"`
}

// DefaultSLAConfig returns sensible SLA defaults.
func DefaultSLAConfig() SLAConfig {
	return SLAConfig{
		MaxLatency:     5 * time.Second,
		MinSuccessRate: 0.95,
		MaxConsecFails: 3,
		Window:         15 * time.Minute,
	}
}

// SLAViolation represents a detected SLA breach.
type SLAViolation struct {
	QueueID     string    `json:"queue_id"`
	QueueName   string    `json:"queue_name"`
	ViolationType string  `json:"violation_type"` // "latency", "success_rate", "consecutive_failures"
	CurrentValue  float64 `json:"current_value"`
	Threshold     float64 `json:"threshold"`
	Message       string  `json:"message"`
	DetectedAt    time.Time `json:"detected_at"`
	Severity      string   `json:"severity"` // "warning", "critical"
}

// SLAMonitor continuously checks canary results against SLA thresholds.
type SLAMonitor struct {
	mu         sync.RWMutex
	framework  *Framework
	slaConfigs map[string]SLAConfig // queueID -> SLA
	defaultSLA SLAConfig
	violations []SLAViolation
	maxHistory int
	onViolation func(SLAViolation)
}

// NewSLAMonitor creates an SLA monitor for a canary framework.
func NewSLAMonitor(framework *Framework, defaultSLA SLAConfig) *SLAMonitor {
	return &SLAMonitor{
		framework:  framework,
		slaConfigs: make(map[string]SLAConfig),
		defaultSLA: defaultSLA,
		maxHistory: 1000,
	}
}

// SetSLA configures SLA thresholds for a specific queue.
func (m *SLAMonitor) SetSLA(queueID string, sla SLAConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.slaConfigs[queueID] = sla
}

// SetViolationCallback sets a function called when an SLA violation is detected.
func (m *SLAMonitor) SetViolationCallback(fn func(SLAViolation)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onViolation = fn
}

// Check evaluates all monitored queues against their SLA thresholds.
func (m *SLAMonitor) Check() []SLAViolation {
	configs := m.framework.GetConfigs()
	var violations []SLAViolation

	for _, cfg := range configs {
		sla := m.getSLA(cfg.QueueID)
		score := m.framework.ComputeHealthScore(cfg.QueueID)
		if score == nil {
			continue
		}

		// Check latency SLA
		if sla.MaxLatency > 0 && score.P95Latency > sla.MaxLatency {
			v := SLAViolation{
				QueueID:       cfg.QueueID,
				QueueName:     cfg.QueueName,
				ViolationType: "latency",
				CurrentValue:  float64(score.P95Latency.Milliseconds()),
				Threshold:     float64(sla.MaxLatency.Milliseconds()),
				Message:       fmt.Sprintf("P95 latency %v exceeds SLA threshold %v", score.P95Latency, sla.MaxLatency),
				DetectedAt:    time.Now().UTC(),
				Severity:      "warning",
			}
			if score.P95Latency > sla.MaxLatency*2 {
				v.Severity = "critical"
			}
			violations = append(violations, v)
		}

		// Check success rate SLA
		if sla.MinSuccessRate > 0 && score.SuccessRate < sla.MinSuccessRate {
			v := SLAViolation{
				QueueID:       cfg.QueueID,
				QueueName:     cfg.QueueName,
				ViolationType: "success_rate",
				CurrentValue:  math.Round(score.SuccessRate*1000) / 1000,
				Threshold:     sla.MinSuccessRate,
				Message:       fmt.Sprintf("Success rate %.1f%% below SLA threshold %.1f%%", score.SuccessRate*100, sla.MinSuccessRate*100),
				DetectedAt:    time.Now().UTC(),
				Severity:      "warning",
			}
			if score.SuccessRate < sla.MinSuccessRate*0.8 {
				v.Severity = "critical"
			}
			violations = append(violations, v)
		}

		// Check consecutive failures SLA
		if sla.MaxConsecFails > 0 && score.ConsecutiveFails >= sla.MaxConsecFails {
			violations = append(violations, SLAViolation{
				QueueID:       cfg.QueueID,
				QueueName:     cfg.QueueName,
				ViolationType: "consecutive_failures",
				CurrentValue:  float64(score.ConsecutiveFails),
				Threshold:     float64(sla.MaxConsecFails),
				Message:       fmt.Sprintf("%d consecutive probe failures (threshold: %d)", score.ConsecutiveFails, sla.MaxConsecFails),
				DetectedAt:    time.Now().UTC(),
				Severity:      "critical",
			})
		}
	}

	// Record and notify
	m.mu.Lock()
	m.violations = append(m.violations, violations...)
	if len(m.violations) > m.maxHistory {
		m.violations = m.violations[len(m.violations)-m.maxHistory:]
	}
	cb := m.onViolation
	m.mu.Unlock()

	if cb != nil {
		for _, v := range violations {
			cb(v)
		}
	}

	return violations
}

// GetViolations returns recent SLA violations.
func (m *SLAMonitor) GetViolations(limit int) []SLAViolation {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > len(m.violations) {
		limit = len(m.violations)
	}
	result := make([]SLAViolation, limit)
	copy(result, m.violations[len(m.violations)-limit:])
	return result
}

func (m *SLAMonitor) getSLA(queueID string) SLAConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if sla, ok := m.slaConfigs[queueID]; ok {
		return sla
	}
	return m.defaultSLA
}

// RunMonitor starts periodic SLA checking.
func (m *SLAMonitor) RunMonitor(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			violations := m.Check()
			if len(violations) > 0 {
				slog.Warn("canary SLA violations detected", "count", len(violations))
			}
		}
	}
}

// CanaryDashboard provides aggregate health data for display.
type CanaryDashboard struct {
	Queues     []QueueHealthScore `json:"queues"`
	Violations []SLAViolation     `json:"violations"`
	Summary    DashboardSummary   `json:"summary"`
}

// DashboardSummary provides aggregate canary statistics.
type DashboardSummary struct {
	TotalQueues     int     `json:"total_queues"`
	HealthyQueues   int     `json:"healthy_queues"`
	DegradedQueues  int     `json:"degraded_queues"`
	FailingQueues   int     `json:"failing_queues"`
	AvgHealthScore  float64 `json:"avg_health_score"`
	TotalProbes     int     `json:"total_probes"`
	ActiveViolations int    `json:"active_violations"`
}

// BuildDashboard assembles canary health data for display.
func BuildDashboard(framework *Framework, monitor *SLAMonitor) *CanaryDashboard {
	configs := framework.GetConfigs()
	dashboard := &CanaryDashboard{
		Violations: monitor.GetViolations(50),
	}

	var totalScore float64
	for _, cfg := range configs {
		score := framework.ComputeHealthScore(cfg.QueueID)
		if score == nil {
			continue
		}
		dashboard.Queues = append(dashboard.Queues, *score)
		totalScore += score.HealthScore
		dashboard.Summary.TotalProbes += score.TotalProbes

		switch {
		case score.HealthScore >= 0.9:
			dashboard.Summary.HealthyQueues++
		case score.HealthScore >= 0.5:
			dashboard.Summary.DegradedQueues++
		default:
			dashboard.Summary.FailingQueues++
		}
	}

	dashboard.Summary.TotalQueues = len(configs)
	if dashboard.Summary.TotalQueues > 0 {
		dashboard.Summary.AvgHealthScore = totalScore / float64(dashboard.Summary.TotalQueues)
	}
	dashboard.Summary.ActiveViolations = len(dashboard.Violations)

	return dashboard
}

// CanaryHandler provides HTTP handlers for canary monitoring.
type CanaryHandler struct {
	framework *Framework
	monitor   *SLAMonitor
}

// NewCanaryHandler creates canary HTTP handlers.
func NewCanaryHandler(framework *Framework, monitor *SLAMonitor) *CanaryHandler {
	return &CanaryHandler{framework: framework, monitor: monitor}
}

// HandleDashboard serves GET /v1/canary/dashboard.
func (h *CanaryHandler) HandleDashboard(w http.ResponseWriter, r *http.Request) {
	dashboard := BuildDashboard(h.framework, h.monitor)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(dashboard)
}

// HandleInjectProbe serves POST /v1/canary/probe.
func (h *CanaryHandler) HandleInjectProbe(w http.ResponseWriter, r *http.Request) {
	queueID := r.URL.Query().Get("queue_id")
	if queueID == "" {
		http.Error(w, `{"error":"queue_id required"}`, http.StatusBadRequest)
		return
	}

	result, err := h.framework.InjectProbe(r.Context(), queueID)
	if err != nil {
		slog.Error("canary: probe injection failed", "error", err, "queue_id", queueID)
		http.Error(w, `{"error":"probe injection failed"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// HandleViolations serves GET /v1/canary/violations.
func (h *CanaryHandler) HandleViolations(w http.ResponseWriter, r *http.Request) {
	violations := h.monitor.GetViolations(100)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"violations": violations,
		"count":      len(violations),
	})
}
