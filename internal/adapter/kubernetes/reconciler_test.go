// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package kubernetesadapter

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestReconcileConfig_ValidSpec(t *testing.T) {
	r := NewReconciler(nil)
	spec := WorkerGraphConfigSpec{
		Adapters: []CRDAdapterConfig{
			{Name: "sidekiq", Type: "redis", Enabled: true, RedisAddr: "localhost:6379"},
		},
		DetectionConfig: CRDDetectionConfig{
			BacklogGrowthThreshold: 20,
			RetryStormThreshold:    0.3,
		},
	}

	status := r.ReconcileConfig(context.Background(), spec)
	if status.Phase != "Ready" {
		t.Fatalf("expected Ready, got %s: %s", status.Phase, status.Message)
	}
	if len(status.Conditions) == 0 {
		t.Fatal("expected conditions")
	}
	if status.Conditions[0].Type != "Ready" || status.Conditions[0].Status != "True" {
		t.Error("expected Ready/True condition")
	}
}

func TestReconcileConfig_InvalidAdapter(t *testing.T) {
	r := NewReconciler(nil)
	spec := WorkerGraphConfigSpec{
		Adapters: []CRDAdapterConfig{
			{Name: "", Type: "", Enabled: true},
		},
	}

	status := r.ReconcileConfig(context.Background(), spec)
	if status.Phase != "Failed" {
		t.Fatalf("expected Failed for invalid adapter, got %s", status.Phase)
	}
}

func TestReconcileConfig_DefaultsApplied(t *testing.T) {
	r := NewReconciler(nil)
	spec := WorkerGraphConfigSpec{
		Adapters: []CRDAdapterConfig{
			{Name: "test", Type: "redis", Enabled: true},
		},
		DetectionConfig: CRDDetectionConfig{},
	}

	r.ReconcileConfig(context.Background(), spec)

	cfg := r.GetConfig()
	if cfg == nil {
		t.Fatal("expected config to be stored")
	}
	if cfg.DetectionConfig.BacklogGrowthThreshold != 15 {
		t.Errorf("expected default 15, got %d", cfg.DetectionConfig.BacklogGrowthThreshold)
	}
	if cfg.DetectionConfig.RetryStormThreshold != 0.25 {
		t.Errorf("expected default 0.25, got %f", cfg.DetectionConfig.RetryStormThreshold)
	}
}

func TestReconcileMonitor_Add(t *testing.T) {
	r := NewReconciler(nil)
	spec := QueueMonitorSpec{
		QueueSelector:   map[string]string{"app": "worker"},
		MaxBacklogDepth: 500,
		MaxRetryRate:    0.1,
		AlertSeverity:   "sev2",
	}

	status := r.ReconcileMonitor(context.Background(), "my-monitor", spec)
	if status.Phase != "Active" {
		t.Fatalf("expected Active, got %s", status.Phase)
	}

	monitors := r.GetMonitors()
	if len(monitors) != 1 {
		t.Fatalf("expected 1 monitor, got %d", len(monitors))
	}
	m, ok := monitors["my-monitor"]
	if !ok {
		t.Fatal("expected my-monitor")
	}
	if m.MaxBacklogDepth != 500 {
		t.Errorf("expected 500, got %d", m.MaxBacklogDepth)
	}
}

func TestReconcileMonitor_Update(t *testing.T) {
	r := NewReconciler(nil)

	r.ReconcileMonitor(context.Background(), "m1", QueueMonitorSpec{MaxBacklogDepth: 100})
	r.ReconcileMonitor(context.Background(), "m1", QueueMonitorSpec{MaxBacklogDepth: 200})

	monitors := r.GetMonitors()
	if monitors["m1"].MaxBacklogDepth != 200 {
		t.Errorf("expected updated to 200, got %d", monitors["m1"].MaxBacklogDepth)
	}
}

func TestGetConfig_NilBeforeReconcile(t *testing.T) {
	r := NewReconciler(nil)
	if r.GetConfig() != nil {
		t.Error("expected nil config before reconcile")
	}
}

func TestGetMonitors_EmptyBeforeReconcile(t *testing.T) {
	r := NewReconciler(nil)
	if len(r.GetMonitors()) != 0 {
		t.Error("expected empty monitors before reconcile")
	}
}

func TestGenerateKEDAScaledObject(t *testing.T) {
	spec := QueueMonitorSpec{
		MaxBacklogDepth: 500,
	}
	result := GenerateKEDAScaledObject("my-queue", "default", "worker-deploy", spec)

	if result["apiVersion"] != "keda.sh/v1alpha1" {
		t.Error("expected keda apiVersion")
	}
	if result["kind"] != "ScaledObject" {
		t.Error("expected ScaledObject kind")
	}

	meta, ok := result["metadata"].(map[string]interface{})
	if !ok {
		t.Fatal("expected metadata map")
	}
	if meta["name"] != "wg-my-queue-scaler" {
		t.Errorf("expected wg-my-queue-scaler, got %s", meta["name"])
	}
	if meta["namespace"] != "default" {
		t.Errorf("expected default namespace, got %s", meta["namespace"])
	}
}

func TestGenerateKEDAScaledObject_CustomMetric(t *testing.T) {
	spec := QueueMonitorSpec{
		MaxBacklogDepth: 500,
		ScaleTarget: &ScaleTargetRef{
			MetricName: "custom_metric",
		},
	}
	result := GenerateKEDAScaledObject("q1", "ns", "deploy", spec)

	specMap := result["spec"].(map[string]interface{})
	triggers := specMap["triggers"].([]map[string]interface{})
	if triggers[0]["metadata"].(map[string]interface{})["metricName"] != "custom_metric" {
		t.Error("expected custom metric name")
	}
}

func TestGenerateCRDManifest(t *testing.T) {
	data := GenerateCRDManifest()
	if len(data) == 0 {
		t.Fatal("expected non-empty CRD manifest")
	}

	var manifest map[string]interface{}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if manifest["apiVersion"] != "apiextensions.k8s.io/v1" {
		t.Error("expected apiextensions.k8s.io/v1")
	}
	if manifest["kind"] != "CustomResourceDefinition" {
		t.Error("expected CustomResourceDefinition")
	}

	meta := manifest["metadata"].(map[string]interface{})
	if meta["name"] != "workergraphconfigs.workergraph.io" {
		t.Errorf("unexpected CRD name: %s", meta["name"])
	}
}

func TestRun_ContextCancellation(t *testing.T) {
	r := NewReconciler(nil)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not exit on context cancellation")
	}
}

func TestFetchCRDs_NoAdapter(t *testing.T) {
	r := NewReconciler(nil)
	_, err := r.FetchCRDs(context.Background())
	if err == nil {
		t.Fatal("expected error when adapter is nil")
	}
}

func TestReconcileConfig_MultipleAdapters(t *testing.T) {
	r := NewReconciler(nil)
	spec := WorkerGraphConfigSpec{
		Adapters: []CRDAdapterConfig{
			{Name: "sidekiq", Type: "redis", Enabled: true},
			{Name: "celery", Type: "redis", Enabled: true},
			{Name: "bullmq", Type: "redis", Enabled: true},
		},
	}
	status := r.ReconcileConfig(context.Background(), spec)
	if status.Phase != "Ready" {
		t.Fatalf("expected Ready, got %s", status.Phase)
	}
	if status.Message != "applied 3 adapter(s)" {
		t.Errorf("unexpected message: %s", status.Message)
	}
}
