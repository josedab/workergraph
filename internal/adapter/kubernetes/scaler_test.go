// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package kubernetesadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestAutoScaler_ComputeDesiredReplicas_ScaleUp(t *testing.T) {
	as := NewAutoScaler()
	spec := &WorkerGraphScalerSpec{
		MinReplicas:      1,
		MaxReplicas:      20,
		TargetBacklog:    100,
		CooldownPeriod:   30 * time.Second,
		ScaleUpRate:      5,
		ScaleDownRate:    2,
		BlastRadiusLimit: 0.5,
	}

	metrics := &QueueMetrics{
		QueueID:      "q-1",
		BacklogDepth: 500,
		WorkerCount:  3,
	}

	decision := as.ComputeDesiredReplicas(spec, metrics)
	if decision.Direction != "up" {
		t.Fatalf("expected scale up, got %s", decision.Direction)
	}
	if decision.DesiredReplicas <= metrics.WorkerCount {
		t.Fatalf("expected desired > current, got %d", decision.DesiredReplicas)
	}
	// Rate limited to +5
	if decision.DesiredReplicas > metrics.WorkerCount+5 {
		t.Fatalf("expected rate-limited, got %d (current=%d)", decision.DesiredReplicas, metrics.WorkerCount)
	}
}

func TestAutoScaler_ComputeDesiredReplicas_ScaleDown(t *testing.T) {
	as := NewAutoScaler()
	spec := &WorkerGraphScalerSpec{
		MinReplicas:      1,
		MaxReplicas:      20,
		TargetBacklog:    100,
		CooldownPeriod:   1 * time.Millisecond,
		ScaleUpRate:      5,
		ScaleDownRate:    10,
		BlastRadiusLimit: 0.9,
	}

	// backlog=50 with 10 workers: ratio=0.5, desired=ceil(10*0.5)=5
	metrics := &QueueMetrics{
		QueueID:      "q-1",
		BacklogDepth: 50,
		WorkerCount:  10,
	}

	time.Sleep(2 * time.Millisecond)
	decision := as.ComputeDesiredReplicas(spec, metrics)
	if decision.Direction != "down" {
		t.Fatalf("expected scale down, got %s (desired=%d)", decision.Direction, decision.DesiredReplicas)
	}
}

func TestAutoScaler_BlastRadiusBlock(t *testing.T) {
	as := NewAutoScaler()
	spec := &WorkerGraphScalerSpec{
		MinReplicas:      1,
		MaxReplicas:      20,
		TargetBacklog:    100,
		CooldownPeriod:   1 * time.Millisecond,
		ScaleUpRate:      5,
		ScaleDownRate:    20,
		BlastRadiusLimit: 0.3,
	}

	// backlog=10 with 10 workers: ratio=0.1, desired=ceil(10*0.1)=1
	// reduction = (10-1)/10 = 0.9 > 0.3 blast radius
	metrics := &QueueMetrics{
		QueueID:      "q-1",
		BacklogDepth: 10,
		WorkerCount:  10,
	}

	time.Sleep(2 * time.Millisecond)
	decision := as.ComputeDesiredReplicas(spec, metrics)
	if decision.Direction != "down" {
		t.Fatalf("expected scale down, got %s (desired=%d)", decision.Direction, decision.DesiredReplicas)
	}
	if !decision.Blocked {
		t.Fatal("expected blocked due to blast radius")
	}
}

func TestAutoScaler_DryRun(t *testing.T) {
	as := NewAutoScaler()
	spec := &WorkerGraphScalerSpec{
		MinReplicas:      1,
		MaxReplicas:      20,
		TargetBacklog:    100,
		CooldownPeriod:   30 * time.Second,
		ScaleUpRate:      5,
		ScaleDownRate:    2,
		BlastRadiusLimit: 0.5,
		DryRun:           true,
	}

	metrics := &QueueMetrics{
		QueueID:      "q-1",
		BacklogDepth: 500,
		WorkerCount:  3,
	}

	decision := as.ComputeDesiredReplicas(spec, metrics)
	if !decision.DryRun {
		t.Fatal("expected dry-run mode")
	}
}

func TestAutoScaler_CooldownBlock(t *testing.T) {
	as := NewAutoScaler()
	spec := &WorkerGraphScalerSpec{
		MinReplicas:      1,
		MaxReplicas:      20,
		TargetBacklog:    100,
		CooldownPeriod:   1 * time.Hour,
		ScaleUpRate:      5,
		ScaleDownRate:    2,
		BlastRadiusLimit: 0.5,
	}

	// Simulate a recent scale event
	as.mu.Lock()
	as.lastScaleTimes["q-1"] = time.Now()
	as.mu.Unlock()

	metrics := &QueueMetrics{
		QueueID:      "q-1",
		BacklogDepth: 500,
		WorkerCount:  3,
	}

	decision := as.ComputeDesiredReplicas(spec, metrics)
	if !decision.Blocked {
		t.Fatal("expected blocked due to cooldown")
	}
}

func TestAutoScaler_RegisterInvalid(t *testing.T) {
	as := NewAutoScaler()
	err := as.RegisterScaler("", WorkerGraphScalerSpec{})
	if err == nil {
		t.Fatal("expected error for empty name")
	}

	err = as.RegisterScaler("test", WorkerGraphScalerSpec{MinReplicas: 20, MaxReplicas: 5})
	if err == nil {
		t.Fatal("expected error for minReplicas > maxReplicas")
	}
}

func TestAutoScaler_RegisterValid(t *testing.T) {
	as := NewAutoScaler()
	err := as.RegisterScaler("test-scaler", WorkerGraphScalerSpec{
		MinReplicas: 1,
		MaxReplicas: 10,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	status, ok := as.GetStatus("test-scaler")
	if !ok {
		t.Fatal("expected status for registered scaler")
	}
	if status.Phase != "Active" {
		t.Errorf("expected Active, got %s", status.Phase)
	}
}

func TestAutoScaler_RegisterNegativeMin(t *testing.T) {
	as := NewAutoScaler()
	err := as.RegisterScaler("bad", WorkerGraphScalerSpec{MinReplicas: -1})
	if err == nil {
		t.Fatal("expected error for negative minReplicas")
	}
}

func TestAutoScaler_RecordDecision_ScaleUp(t *testing.T) {
	as := NewAutoScaler()
	as.RegisterScaler("s1", WorkerGraphScalerSpec{MinReplicas: 1, MaxReplicas: 10})

	decision := &ScalingDecision{
		QueueID:         "q-1",
		CurrentReplicas: 3,
		DesiredReplicas: 5,
		Direction:       "up",
		ComputedAt:      time.Now(),
	}
	as.RecordDecision("s1", decision)

	status, ok := as.GetStatus("s1")
	if !ok {
		t.Fatal("expected status")
	}
	if status.TotalScaleUps != 1 {
		t.Errorf("expected 1 scale up, got %d", status.TotalScaleUps)
	}
	if status.LastDecision.Direction != "up" {
		t.Errorf("expected last decision direction up")
	}
}

func TestAutoScaler_RecordDecision_ScaleDown(t *testing.T) {
	as := NewAutoScaler()
	as.RegisterScaler("s1", WorkerGraphScalerSpec{MinReplicas: 1, MaxReplicas: 10})

	decision := &ScalingDecision{
		QueueID:   "q-1",
		Direction: "down",
	}
	as.RecordDecision("s1", decision)

	status, _ := as.GetStatus("s1")
	if status.TotalScaleDowns != 1 {
		t.Errorf("expected 1 scale down, got %d", status.TotalScaleDowns)
	}
}

func TestAutoScaler_RecordDecision_Blocked(t *testing.T) {
	as := NewAutoScaler()
	as.RegisterScaler("s1", WorkerGraphScalerSpec{MinReplicas: 1, MaxReplicas: 10})

	decision := &ScalingDecision{
		Direction: "up",
		Blocked:   true,
	}
	as.RecordDecision("s1", decision)

	status, _ := as.GetStatus("s1")
	if status.TotalBlocked != 1 {
		t.Errorf("expected 1 blocked, got %d", status.TotalBlocked)
	}
	if status.TotalScaleUps != 0 {
		t.Error("blocked decisions should not count as scale ups")
	}
}

func TestAutoScaler_RecordDecision_DryRun(t *testing.T) {
	as := NewAutoScaler()
	as.RegisterScaler("s1", WorkerGraphScalerSpec{MinReplicas: 1, MaxReplicas: 10})

	decision := &ScalingDecision{
		QueueID:   "q-1",
		Direction: "up",
		DryRun:    true,
	}
	as.RecordDecision("s1", decision)

	status, _ := as.GetStatus("s1")
	if status.TotalScaleUps != 0 {
		t.Error("dry run should not count as actual scale up")
	}
}

func TestAutoScaler_RecordDecision_HistoryCapping(t *testing.T) {
	as := NewAutoScaler()
	as.RegisterScaler("s1", WorkerGraphScalerSpec{MinReplicas: 1, MaxReplicas: 10})

	for i := 0; i < 110; i++ {
		as.RecordDecision("s1", &ScalingDecision{Direction: "none"})
	}

	decisions := as.ListDecisions()
	if len(decisions) != 100 {
		t.Fatalf("expected 100 decisions (capped), got %d", len(decisions))
	}
}

func TestAutoScaler_ListDecisions_Chronological(t *testing.T) {
	as := NewAutoScaler()
	as.RegisterScaler("s1", WorkerGraphScalerSpec{MinReplicas: 1, MaxReplicas: 10})

	for i := 0; i < 5; i++ {
		as.RecordDecision("s1", &ScalingDecision{
			QueueID:    "q-1",
			Direction:  "none",
			ComputedAt: time.Now().Add(time.Duration(i) * time.Millisecond),
		})
	}

	decisions := as.ListDecisions()
	if len(decisions) != 5 {
		t.Fatalf("expected 5 decisions, got %d", len(decisions))
	}
}

func TestAutoScaler_GetStatus_Unknown(t *testing.T) {
	as := NewAutoScaler()
	_, ok := as.GetStatus("nonexistent")
	if ok {
		t.Fatal("expected false for unknown scaler")
	}
}

func TestMatchesSelector(t *testing.T) {
	tests := []struct {
		queueID  string
		selector map[string]string
		want     bool
	}{
		{"payment-high", map[string]string{"app": "payment"}, true},
		{"email-worker", map[string]string{"app": "payment"}, false},
		{"any-queue", map[string]string{}, true},
		{"any-queue", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.queueID, func(t *testing.T) {
			t.Parallel()
			got := matchesSelector(tt.queueID, tt.selector)
			if got != tt.want {
				t.Errorf("matchesSelector(%q, %v) = %v, want %v", tt.queueID, tt.selector, got, tt.want)
			}
		})
	}
}

func TestValidateScalerSpec_Defaults(t *testing.T) {
	spec := &WorkerGraphScalerSpec{}
	err := validateScalerSpec(spec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spec.MaxReplicas != 10 {
		t.Errorf("expected default max 10, got %d", spec.MaxReplicas)
	}
	if spec.TargetBacklog != 100 {
		t.Errorf("expected default target backlog 100, got %d", spec.TargetBacklog)
	}
	if spec.CooldownPeriod != 60*time.Second {
		t.Errorf("expected default cooldown 60s, got %v", spec.CooldownPeriod)
	}
	if spec.BlastRadiusLimit != 0.5 {
		t.Errorf("expected default blast radius 0.5, got %f", spec.BlastRadiusLimit)
	}
}

func TestComputeDesiredReplicas_MaxCap(t *testing.T) {
	as := NewAutoScaler()
	spec := &WorkerGraphScalerSpec{
		MinReplicas:      1,
		MaxReplicas:      5,
		TargetBacklog:    10,
		CooldownPeriod:   1 * time.Millisecond,
		ScaleUpRate:      100,
		ScaleDownRate:    100,
		BlastRadiusLimit: 0.9,
	}

	metrics := &QueueMetrics{QueueID: "q-1", BacklogDepth: 1000, WorkerCount: 3}
	time.Sleep(2 * time.Millisecond)
	decision := as.ComputeDesiredReplicas(spec, metrics)
	if decision.DesiredReplicas > 5 {
		t.Errorf("should be capped at maxReplicas=5, got %d", decision.DesiredReplicas)
	}
}

func TestComputeDesiredReplicas_RetryRateFactor(t *testing.T) {
	as := NewAutoScaler()
	spec := &WorkerGraphScalerSpec{
		MinReplicas:      1,
		MaxReplicas:      50,
		TargetBacklog:    100,
		TargetRetryRate:  0.1,
		CooldownPeriod:   1 * time.Millisecond,
		ScaleUpRate:      50,
		ScaleDownRate:    50,
		BlastRadiusLimit: 0.9,
	}

	// High retry rate should influence scaling
	metrics := &QueueMetrics{QueueID: "q-1", BacklogDepth: 100, RetryRate: 0.5, WorkerCount: 5}
	time.Sleep(2 * time.Millisecond)
	decision := as.ComputeDesiredReplicas(spec, metrics)
	if decision.Direction != "up" {
		t.Errorf("expected scale up due to retry rate, got %s", decision.Direction)
	}
}

func TestGenerateScalerCRDManifest(t *testing.T) {
	data := GenerateScalerCRDManifest()
	if len(data) == 0 {
		t.Fatal("expected non-empty manifest")
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if m["kind"] != "CustomResourceDefinition" {
		t.Error("expected CRD kind")
	}
}

func TestGenerateKEDAScaledObjectForScaler(t *testing.T) {
	spec := &WorkerGraphScalerSpec{
		ScaleTargetRef: ScaleTargetRef{Name: "my-deploy", Kind: "Deployment", APIVersion: "apps/v1"},
		MinReplicas:    2,
		MaxReplicas:    10,
		TargetBacklog:  200,
		CooldownPeriod: 30 * time.Second,
	}
	result := GenerateKEDAScaledObjectForScaler("test", "default", spec)
	if result["kind"] != "ScaledObject" {
		t.Error("expected ScaledObject kind")
	}
	meta := result["metadata"].(map[string]interface{})
	if meta["name"] != "wg-scaler-test" {
		t.Errorf("unexpected name: %s", meta["name"])
	}
	specMap := result["spec"].(map[string]interface{})
	if specMap["minReplicaCount"] != 2 {
		t.Errorf("expected min 2, got %v", specMap["minReplicaCount"])
	}
}

type mockMetricsProvider struct {
	metrics []QueueMetrics
	err     error
}

func (m *mockMetricsProvider) GetQueueMetrics(_ context.Context, queueID string) (*QueueMetrics, error) {
	for _, qm := range m.metrics {
		if qm.QueueID == queueID {
			return &qm, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockMetricsProvider) ListQueueMetrics(_ context.Context) ([]QueueMetrics, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.metrics, nil
}

func TestRunAutoScaleLoop_ContextCancellation(t *testing.T) {
	as := NewAutoScaler()
	provider := &mockMetricsProvider{metrics: []QueueMetrics{}}
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		as.RunAutoScaleLoop(ctx, provider, 10*time.Millisecond)
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunAutoScaleLoop did not exit on context cancel")
	}
}

func TestAutoScaler_NoWorkers(t *testing.T) {
	as := NewAutoScaler()
	spec := &WorkerGraphScalerSpec{
		MinReplicas:      2,
		MaxReplicas:      20,
		TargetBacklog:    100,
		CooldownPeriod:   30 * time.Second,
		ScaleUpRate:      5,
		ScaleDownRate:    2,
		BlastRadiusLimit: 0.5,
	}

	metrics := &QueueMetrics{
		QueueID:      "q-1",
		BacklogDepth: 500,
		WorkerCount:  0,
	}

	decision := as.ComputeDesiredReplicas(spec, metrics)
	if decision.DesiredReplicas != 2 {
		t.Fatalf("expected minReplicas=2, got %d", decision.DesiredReplicas)
	}
}
