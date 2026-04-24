package kubernetesadapter

import (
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
