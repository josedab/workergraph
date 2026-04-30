// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package kubernetesadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
)

// WorkerGraphConfigSpec defines the desired state for WorkerGraph configuration.
type WorkerGraphConfigSpec struct {
	Adapters        []CRDAdapterConfig  `json:"adapters" yaml:"adapters"`
	DetectionConfig CRDDetectionConfig  `json:"detection" yaml:"detection"`
	Notifications   CRDNotifyConfig     `json:"notifications,omitempty" yaml:"notifications,omitempty"`
}

// CRDAdapterConfig defines an adapter within a CRD.
type CRDAdapterConfig struct {
	Name         string            `json:"name" yaml:"name"`
	Type         string            `json:"type" yaml:"type"`
	Enabled      bool              `json:"enabled" yaml:"enabled"`
	RedisAddr    string            `json:"redisAddr,omitempty" yaml:"redisAddr,omitempty"`
	Namespace    string            `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	PollInterval string            `json:"pollInterval,omitempty" yaml:"pollInterval,omitempty"`
	ExtraConfig  map[string]string `json:"extraConfig,omitempty" yaml:"extraConfig,omitempty"`
}

// CRDDetectionConfig defines detection thresholds.
type CRDDetectionConfig struct {
	BacklogGrowthThreshold int     `json:"backlogGrowthThreshold" yaml:"backlogGrowthThreshold"`
	RetryStormThreshold    float64 `json:"retryStormThreshold" yaml:"retryStormThreshold"`
	StalledMinBacklog      int     `json:"stalledMinBacklog" yaml:"stalledMinBacklog"`
	StalledMaxAge          int     `json:"stalledMaxAge" yaml:"stalledMaxAge"`
	HeartbeatGapSeconds    int     `json:"heartbeatGapSeconds" yaml:"heartbeatGapSeconds"`
}

// CRDNotifyConfig defines notification routing in the CRD.
type CRDNotifyConfig struct {
	SlackWebhook    string `json:"slackWebhook,omitempty" yaml:"slackWebhook,omitempty"`
	PagerDutyKey    string `json:"pagerdutyKey,omitempty" yaml:"pagerdutyKey,omitempty"`
}

// QueueMonitorSpec defines per-queue monitoring policies.
type QueueMonitorSpec struct {
	QueueSelector   map[string]string `json:"queueSelector" yaml:"queueSelector"`
	MaxBacklogDepth int               `json:"maxBacklogDepth" yaml:"maxBacklogDepth"`
	MaxRetryRate    float64           `json:"maxRetryRate" yaml:"maxRetryRate"`
	MaxDrainETA     int               `json:"maxDrainETA" yaml:"maxDrainETA"`
	AlertSeverity   string            `json:"alertSeverity" yaml:"alertSeverity"`
	// ScaleTarget configures HPA/KEDA integration
	ScaleTarget     *ScaleTargetRef   `json:"scaleTarget,omitempty" yaml:"scaleTarget,omitempty"`
}

// ScaleTargetRef references a KEDA ScaledObject or HPA for auto-scaling.
type ScaleTargetRef struct {
	Kind       string `json:"kind" yaml:"kind"`
	Name       string `json:"name" yaml:"name"`
	APIVersion string `json:"apiVersion" yaml:"apiVersion"`
	MetricName string `json:"metricName" yaml:"metricName"`
}

// CRDStatus tracks reconciliation state.
type CRDStatus struct {
	Phase              string    `json:"phase"`
	LastReconciled     time.Time `json:"lastReconciled"`
	ObservedGeneration int64     `json:"observedGeneration"`
	Message            string    `json:"message"`
	Conditions         []CRDCondition `json:"conditions,omitempty"`
}

// CRDCondition represents a condition in the CRD status.
type CRDCondition struct {
	Type    string    `json:"type"`
	Status  string    `json:"status"`
	Reason  string    `json:"reason"`
	Message string    `json:"message"`
	LastTransitionTime time.Time `json:"lastTransitionTime"`
}

// Reconciler watches WorkerGraphConfig and QueueMonitor CRDs and applies
// configuration changes to the running WorkerGraph instance.
type Reconciler struct {
	adapter    *KubernetesAdapter
	lastConfig *WorkerGraphConfigSpec
	monitors   map[string]*QueueMonitorSpec
}

// NewReconciler creates a CRD reconciler.
func NewReconciler(adapter *KubernetesAdapter) *Reconciler {
	return &Reconciler{
		adapter:  adapter,
		monitors: make(map[string]*QueueMonitorSpec),
	}
}

// ReconcileConfig processes a WorkerGraphConfig CRD and returns the status.
func (r *Reconciler) ReconcileConfig(_ context.Context, spec WorkerGraphConfigSpec) CRDStatus {
	r.lastConfig = &spec

	// Validate adapter configs
	for _, ac := range spec.Adapters {
		if ac.Name == "" || ac.Type == "" {
			return CRDStatus{
				Phase:          "Failed",
				LastReconciled: time.Now().UTC(),
				Message:        fmt.Sprintf("adapter %q: name and type are required", ac.Name),
			}
		}
	}

	// Validate detection thresholds
	if spec.DetectionConfig.BacklogGrowthThreshold <= 0 {
		spec.DetectionConfig.BacklogGrowthThreshold = 15
	}
	if spec.DetectionConfig.RetryStormThreshold <= 0 {
		spec.DetectionConfig.RetryStormThreshold = 0.25
	}

	slog.Info("reconciler: applied WorkerGraphConfig",
		"adapters", len(spec.Adapters),
		"backlog_threshold", spec.DetectionConfig.BacklogGrowthThreshold,
	)

	return CRDStatus{
		Phase:          "Ready",
		LastReconciled: time.Now().UTC(),
		Message:        fmt.Sprintf("applied %d adapter(s)", len(spec.Adapters)),
		Conditions: []CRDCondition{
			{Type: "Ready", Status: "True", Reason: "Reconciled", LastTransitionTime: time.Now().UTC()},
		},
	}
}

// ReconcileMonitor processes a QueueMonitor CRD.
func (r *Reconciler) ReconcileMonitor(_ context.Context, name string, spec QueueMonitorSpec) CRDStatus {
	r.monitors[name] = &spec

	slog.Info("reconciler: applied QueueMonitor",
		"name", name,
		"max_backlog", spec.MaxBacklogDepth,
		"max_retry_rate", spec.MaxRetryRate,
	)

	return CRDStatus{
		Phase:          "Active",
		LastReconciled: time.Now().UTC(),
		Message:        fmt.Sprintf("monitoring queues with selector %v", spec.QueueSelector),
		Conditions: []CRDCondition{
			{Type: "Active", Status: "True", Reason: "MonitorConfigured", LastTransitionTime: time.Now().UTC()},
		},
	}
}

// GetConfig returns the last reconciled config.
func (r *Reconciler) GetConfig() *WorkerGraphConfigSpec {
	return r.lastConfig
}

// GetMonitors returns all active queue monitors.
func (r *Reconciler) GetMonitors() map[string]*QueueMonitorSpec {
	return r.monitors
}

// GenerateKEDAScaledObject produces a KEDA ScaledObject manifest for a queue.
func GenerateKEDAScaledObject(queueName, namespace, deploymentName string, spec QueueMonitorSpec) map[string]interface{} {
	metricName := "workergraph_queue_backlog_depth"
	if spec.ScaleTarget != nil && spec.ScaleTarget.MetricName != "" {
		metricName = spec.ScaleTarget.MetricName
	}
	return map[string]interface{}{
		"apiVersion": "keda.sh/v1alpha1",
		"kind":       "ScaledObject",
		"metadata": map[string]interface{}{
			"name":      fmt.Sprintf("wg-%s-scaler", queueName),
			"namespace": namespace,
		},
		"spec": map[string]interface{}{
			"scaleTargetRef": map[string]interface{}{
				"name": deploymentName,
			},
			"pollingInterval": 15,
			"cooldownPeriod":  60,
			"minReplicaCount": 1,
			"maxReplicaCount": 10,
			"triggers": []map[string]interface{}{
				{
					"type": "external",
					"metadata": map[string]interface{}{
						"scalerAddress": "workergraph-metrics:9090",
						"metricName":    metricName,
						"targetValue":   fmt.Sprintf("%d", spec.MaxBacklogDepth),
						"queueName":     queueName,
					},
				},
			},
		},
	}
}

// FetchCRDs retrieves WorkerGraphConfig CRDs from the K8s API.
func (r *Reconciler) FetchCRDs(ctx context.Context) ([]WorkerGraphConfigSpec, error) {
	if r.adapter == nil || r.adapter.cfg.APIServer == "" {
		return nil, fmt.Errorf("reconciler: adapter not configured")
	}
	url := fmt.Sprintf("%s/apis/workergraph.io/v1alpha1/namespaces/%s/workergraphconfigs",
		r.adapter.cfg.APIServer, r.adapter.cfg.Namespace)
	var result struct {
		Items []struct {
			Spec WorkerGraphConfigSpec `json:"spec"`
		} `json:"items"`
	}
	if err := r.adapter.doGet(ctx, url, &result); err != nil {
		return nil, fmt.Errorf("reconciler: fetch CRDs: %w", err)
	}
	specs := make([]WorkerGraphConfigSpec, len(result.Items))
	for i, item := range result.Items {
		specs[i] = item.Spec
	}
	return specs, nil
}

// Run starts the reconciliation loop, watching for CRD changes.
func (r *Reconciler) Run(ctx context.Context) error {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			specs, err := r.FetchCRDs(ctx)
			if err != nil {
				slog.Debug("reconciler: CRD fetch skipped", "error", err)
				continue
			}
			for _, spec := range specs {
				status := r.ReconcileConfig(ctx, spec)
				if status.Phase != "Ready" {
					slog.Warn("reconciler: config reconcile failed", "message", status.Message)
				}
			}
		}
	}
}

// GenerateCRDManifest returns the CRD definition YAML as a JSON map.
func GenerateCRDManifest() []byte {
	manifest := map[string]interface{}{
		"apiVersion": "apiextensions.k8s.io/v1",
		"kind":       "CustomResourceDefinition",
		"metadata": map[string]interface{}{
			"name": "workergraphconfigs.workergraph.io",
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
								"spec": map[string]interface{}{"type": "object", "x-kubernetes-preserve-unknown-fields": true},
								"status": map[string]interface{}{"type": "object", "x-kubernetes-preserve-unknown-fields": true},
							},
						},
					},
				},
			},
			"scope": "Namespaced",
			"names": map[string]interface{}{
				"plural": "workergraphconfigs", "singular": "workergraphconfig",
				"kind": "WorkerGraphConfig", "shortNames": []string{"wgc"},
			},
		},
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		slog.Error("failed to marshal CRD manifest", "error", err)
		return nil
	}
	return data
}
