// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package kubernetesadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"
)

// WorkerGraphScalerSpec defines the desired state for auto-scaling.
type WorkerGraphScalerSpec struct {
	QueueSelector    map[string]string `json:"queueSelector" yaml:"queueSelector"`
	ScaleTargetRef   ScaleTargetRef    `json:"scaleTargetRef" yaml:"scaleTargetRef"`
	MinReplicas      int               `json:"minReplicas" yaml:"minReplicas"`
	MaxReplicas      int               `json:"maxReplicas" yaml:"maxReplicas"`
	TargetBacklog    int               `json:"targetBacklog" yaml:"targetBacklog"`
	TargetRetryRate  float64           `json:"targetRetryRate,omitempty" yaml:"targetRetryRate,omitempty"`
	SLOTarget        float64           `json:"sloTarget,omitempty" yaml:"sloTarget,omitempty"`
	CooldownPeriod   time.Duration     `json:"cooldownPeriod" yaml:"cooldownPeriod"`
	ScaleUpRate      int               `json:"scaleUpRate" yaml:"scaleUpRate"`
	ScaleDownRate    int               `json:"scaleDownRate" yaml:"scaleDownRate"`
	BlastRadiusLimit float64           `json:"blastRadiusLimit" yaml:"blastRadiusLimit"`
	DryRun           bool              `json:"dryRun" yaml:"dryRun"`
}

// ScalingDecision represents a computed scaling action.
type ScalingDecision struct {
	QueueID        string    `json:"queue_id"`
	CurrentReplicas int      `json:"current_replicas"`
	DesiredReplicas int      `json:"desired_replicas"`
	Direction       string   `json:"direction"` // "up", "down", "none"
	Reason          string   `json:"reason"`
	DryRun          bool     `json:"dry_run"`
	Blocked         bool     `json:"blocked"`
	BlockReason     string   `json:"block_reason,omitempty"`
	ComputedAt      time.Time `json:"computed_at"`
}

// ScalerStatus tracks the auto-scaler state.
type ScalerStatus struct {
	Phase           string            `json:"phase"`
	LastScaleTime   time.Time         `json:"lastScaleTime"`
	LastDecision    *ScalingDecision  `json:"lastDecision,omitempty"`
	TotalScaleUps   int               `json:"totalScaleUps"`
	TotalScaleDowns int               `json:"totalScaleDowns"`
	TotalBlocked    int               `json:"totalBlocked"`
	Message         string            `json:"message"`
}

// QueueMetrics contains the metrics used for scaling decisions.
type QueueMetrics struct {
	QueueID       string  `json:"queue_id"`
	BacklogDepth  int     `json:"backlog_depth"`
	RetryRate     float64 `json:"retry_rate"`
	DrainETA      int     `json:"drain_eta_seconds"`
	WorkerCount   int     `json:"worker_count"`
}

// MetricsProvider provides queue metrics for scaling decisions.
type MetricsProvider interface {
	GetQueueMetrics(ctx context.Context, queueID string) (*QueueMetrics, error)
	ListQueueMetrics(ctx context.Context) ([]QueueMetrics, error)
}

// AutoScaler implements the WorkerGraphScaler controller with safety controls.
type AutoScaler struct {
	mu              sync.RWMutex
	specs           map[string]*WorkerGraphScalerSpec
	statuses        map[string]*ScalerStatus
	lastScaleTimes  map[string]time.Time
	decisionHistory []ScalingDecision
}

// NewAutoScaler creates a new auto-scaler.
func NewAutoScaler() *AutoScaler {
	return &AutoScaler{
		specs:           make(map[string]*WorkerGraphScalerSpec),
		statuses:        make(map[string]*ScalerStatus),
		lastScaleTimes:  make(map[string]time.Time),
		decisionHistory: make([]ScalingDecision, 0),
	}
}

// RegisterScaler registers a WorkerGraphScaler spec.
func (as *AutoScaler) RegisterScaler(name string, spec WorkerGraphScalerSpec) error {
	if name == "" {
		return fmt.Errorf("scaler: name is required")
	}
	if err := validateScalerSpec(&spec); err != nil {
		return fmt.Errorf("scaler: invalid spec: %w", err)
	}

	as.mu.Lock()
	defer as.mu.Unlock()
	as.specs[name] = &spec
	as.statuses[name] = &ScalerStatus{Phase: "Active", Message: "registered"}
	return nil
}

// ComputeDesiredReplicas calculates the desired replica count for a queue.
func (as *AutoScaler) ComputeDesiredReplicas(spec *WorkerGraphScalerSpec, metrics *QueueMetrics) *ScalingDecision {
	now := time.Now()
	decision := &ScalingDecision{
		QueueID:         metrics.QueueID,
		CurrentReplicas: metrics.WorkerCount,
		ComputedAt:      now,
	}

	if metrics.WorkerCount == 0 {
		decision.DesiredReplicas = spec.MinReplicas
		decision.Direction = "up"
		decision.Reason = "no workers running"
		return decision
	}

	// Compute desired replicas based on backlog depth
	desired := metrics.WorkerCount
	if spec.TargetBacklog > 0 {
		ratio := float64(metrics.BacklogDepth) / float64(spec.TargetBacklog)
		desired = int(math.Ceil(float64(metrics.WorkerCount) * ratio))
		if desired < 1 {
			desired = 1
		}
	}

	// Factor in retry rate
	if spec.TargetRetryRate > 0 && metrics.RetryRate > spec.TargetRetryRate {
		retryRatio := metrics.RetryRate / spec.TargetRetryRate
		retryDesired := int(math.Ceil(float64(metrics.WorkerCount) * retryRatio))
		if retryDesired > desired {
			desired = retryDesired
		}
	}

	// Clamp to min/max
	if desired < spec.MinReplicas {
		desired = spec.MinReplicas
	}
	if desired > spec.MaxReplicas {
		desired = spec.MaxReplicas
	}

	// Apply rate limiting
	decision.DesiredReplicas = desired
	if desired > metrics.WorkerCount {
		decision.Direction = "up"
		decision.Reason = fmt.Sprintf("backlog=%d (target=%d)", metrics.BacklogDepth, spec.TargetBacklog)
		if spec.ScaleUpRate > 0 {
			maxIncrease := spec.ScaleUpRate
			if desired-metrics.WorkerCount > maxIncrease {
				decision.DesiredReplicas = metrics.WorkerCount + maxIncrease
				decision.Reason += fmt.Sprintf(", rate-limited to +%d", maxIncrease)
			}
		}
	} else if desired < metrics.WorkerCount {
		decision.Direction = "down"
		decision.Reason = fmt.Sprintf("backlog=%d (target=%d)", metrics.BacklogDepth, spec.TargetBacklog)
		if spec.ScaleDownRate > 0 {
			maxDecrease := spec.ScaleDownRate
			if metrics.WorkerCount-desired > maxDecrease {
				decision.DesiredReplicas = metrics.WorkerCount - maxDecrease
				decision.Reason += fmt.Sprintf(", rate-limited to -%d", maxDecrease)
			}
		}
	} else {
		decision.Direction = "none"
		decision.Reason = "within target range"
	}

	// Blast radius check
	if spec.BlastRadiusLimit > 0 && decision.Direction == "down" {
		reductionPct := float64(metrics.WorkerCount-decision.DesiredReplicas) / float64(metrics.WorkerCount)
		if reductionPct > spec.BlastRadiusLimit {
			decision.Blocked = true
			decision.BlockReason = fmt.Sprintf("scale-down would reduce %.0f%% of workers, exceeding blast radius limit of %.0f%%",
				reductionPct*100, spec.BlastRadiusLimit*100)
		}
	}

	// Cooldown check
	as.mu.RLock()
	lastScale, hasScaled := as.lastScaleTimes[metrics.QueueID]
	as.mu.RUnlock()

	if hasScaled && spec.CooldownPeriod > 0 && now.Sub(lastScale) < spec.CooldownPeriod {
		if decision.Direction != "none" {
			decision.Blocked = true
			decision.BlockReason = fmt.Sprintf("cooldown period: %v remaining",
				spec.CooldownPeriod-now.Sub(lastScale))
		}
	}

	// Dry-run mode
	decision.DryRun = spec.DryRun

	return decision
}

// RecordDecision records a scaling decision and updates state.
func (as *AutoScaler) RecordDecision(name string, decision *ScalingDecision) {
	as.mu.Lock()
	defer as.mu.Unlock()

	as.decisionHistory = append(as.decisionHistory, *decision)
	// Keep last 100 decisions
	if len(as.decisionHistory) > 100 {
		as.decisionHistory = as.decisionHistory[len(as.decisionHistory)-100:]
	}

	status, ok := as.statuses[name]
	if !ok {
		return
	}
	status.LastDecision = decision

	if decision.Blocked {
		status.TotalBlocked++
		return
	}

	if !decision.DryRun && decision.Direction != "none" {
		as.lastScaleTimes[decision.QueueID] = time.Now()
		if decision.Direction == "up" {
			status.TotalScaleUps++
		} else {
			status.TotalScaleDowns++
		}
		status.LastScaleTime = time.Now()
	}
}

// GetStatus returns the scaler status.
func (as *AutoScaler) GetStatus(name string) (*ScalerStatus, bool) {
	as.mu.RLock()
	defer as.mu.RUnlock()
	s, ok := as.statuses[name]
	if !ok {
		return nil, false
	}
	cp := *s
	return &cp, true
}

// ListDecisions returns recent scaling decisions.
func (as *AutoScaler) ListDecisions() []ScalingDecision {
	as.mu.RLock()
	defer as.mu.RUnlock()
	result := make([]ScalingDecision, len(as.decisionHistory))
	copy(result, as.decisionHistory)
	return result
}

// GenerateScalerCRDManifest returns the WorkerGraphScaler CRD definition.
func GenerateScalerCRDManifest() []byte {
	manifest := map[string]interface{}{
		"apiVersion": "apiextensions.k8s.io/v1",
		"kind":       "CustomResourceDefinition",
		"metadata": map[string]interface{}{
			"name": "workergraphscalers.workergraph.io",
		},
		"spec": map[string]interface{}{
			"group": "workergraph.io",
			"versions": []map[string]interface{}{
				{
					"name": "v1alpha1", "served": true, "storage": true,
					"schema": map[string]interface{}{
						"openAPIV3Schema": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"spec":   map[string]interface{}{"type": "object", "x-kubernetes-preserve-unknown-fields": true},
								"status": map[string]interface{}{"type": "object", "x-kubernetes-preserve-unknown-fields": true},
							},
						},
					},
				},
			},
			"scope": "Namespaced",
			"names": map[string]interface{}{
				"plural": "workergraphscalers", "singular": "workergraphscaler",
				"kind": "WorkerGraphScaler", "shortNames": []string{"wgs"},
			},
		},
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		slog.Error("failed to marshal scaler CRD manifest", "error", err)
		return nil
	}
	return data
}

// GenerateKEDAScaledObjectForScaler produces a KEDA ScaledObject from a scaler spec.
func GenerateKEDAScaledObjectForScaler(name, namespace string, spec *WorkerGraphScalerSpec) map[string]interface{} {
	return map[string]interface{}{
		"apiVersion": "keda.sh/v1alpha1",
		"kind":       "ScaledObject",
		"metadata": map[string]interface{}{
			"name":      fmt.Sprintf("wg-scaler-%s", name),
			"namespace": namespace,
			"labels": map[string]interface{}{
				"app.kubernetes.io/managed-by": "workergraph",
			},
		},
		"spec": map[string]interface{}{
			"scaleTargetRef": map[string]interface{}{
				"name":       spec.ScaleTargetRef.Name,
				"kind":       spec.ScaleTargetRef.Kind,
				"apiVersion": spec.ScaleTargetRef.APIVersion,
			},
			"pollingInterval":  15,
			"cooldownPeriod":   int(spec.CooldownPeriod.Seconds()),
			"minReplicaCount":  spec.MinReplicas,
			"maxReplicaCount":  spec.MaxReplicas,
			"triggers": []map[string]interface{}{
				{
					"type": "external",
					"metadata": map[string]interface{}{
						"scalerAddress": "workergraph-metrics:9090",
						"metricName":    "workergraph_queue_backlog_depth",
						"targetValue":   fmt.Sprintf("%d", spec.TargetBacklog),
					},
				},
			},
		},
	}
}

func validateScalerSpec(spec *WorkerGraphScalerSpec) error {
	if spec.MinReplicas < 0 {
		return fmt.Errorf("minReplicas must be >= 0")
	}
	if spec.MaxReplicas <= 0 {
		spec.MaxReplicas = 10
	}
	if spec.MinReplicas > spec.MaxReplicas {
		return fmt.Errorf("minReplicas (%d) must be <= maxReplicas (%d)", spec.MinReplicas, spec.MaxReplicas)
	}
	if spec.TargetBacklog <= 0 {
		spec.TargetBacklog = 100
	}
	if spec.CooldownPeriod <= 0 {
		spec.CooldownPeriod = 60 * time.Second
	}
	if spec.BlastRadiusLimit <= 0 {
		spec.BlastRadiusLimit = 0.5
	}
	if spec.ScaleUpRate <= 0 {
		spec.ScaleUpRate = 5
	}
	if spec.ScaleDownRate <= 0 {
		spec.ScaleDownRate = 2
	}
	return nil
}

// RunAutoScaleLoop starts the auto-scaling reconciliation loop.
func (as *AutoScaler) RunAutoScaleLoop(ctx context.Context, provider MetricsProvider, interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			as.mu.RLock()
			specs := make(map[string]*WorkerGraphScalerSpec, len(as.specs))
			for k, v := range as.specs {
				specs[k] = v
			}
			as.mu.RUnlock()

			for name, spec := range specs {
				metrics, err := provider.ListQueueMetrics(ctx)
				if err != nil {
					slog.Error("autoscaler: failed to get metrics", "scaler", name, "error", err)
					continue
				}
				for _, m := range metrics {
					if !matchesSelector(m.QueueID, spec.QueueSelector) {
						continue
					}
					decision := as.ComputeDesiredReplicas(spec, &m)
					as.RecordDecision(name, decision)
					if decision.DryRun {
						slog.Info("autoscaler: dry-run decision",
							"queue", m.QueueID, "direction", decision.Direction,
							"current", decision.CurrentReplicas, "desired", decision.DesiredReplicas,
						)
					}
				}
			}
		}
	}
}

func matchesSelector(queueID string, selector map[string]string) bool {
	if len(selector) == 0 {
		return true
	}
	// Simple prefix match on queue ID
	for _, v := range selector {
		if len(queueID) >= len(v) && queueID[:len(v)] == v {
			return true
		}
	}
	return false
}
