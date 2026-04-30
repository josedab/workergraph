// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package canary

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestFramework_ConfigureAndInject(t *testing.T) {
	framework := NewFramework(nil, nil)
	framework.Configure(ProbeConfig{
		QueueID:   "q1",
		QueueName: "orders",
		Interval:  time.Minute,
		Timeout:   5 * time.Second,
	})

	configs := framework.GetConfigs()
	if len(configs) != 1 {
		t.Fatalf("expected 1 config, got %d", len(configs))
	}

	result, err := framework.InjectProbe(context.Background(), "q1")
	if err != nil {
		t.Fatalf("inject: %v", err)
	}
	if result.Status != CanaryStatusSuccess {
		t.Fatalf("expected success (nil probe func), got %s", result.Status)
	}
	if result.Latency < 0 {
		t.Fatal("latency should be non-negative")
	}
}

func TestFramework_InjectUnconfigured(t *testing.T) {
	framework := NewFramework(nil, nil)
	_, err := framework.InjectProbe(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for unconfigured queue")
	}
}

func TestFramework_ProbeFailure(t *testing.T) {
	probeFunc := func(ctx context.Context, queueID string, payload []byte) error {
		return fmt.Errorf("connection refused")
	}

	framework := NewFramework(probeFunc, nil)
	framework.Configure(ProbeConfig{QueueID: "q1", Timeout: time.Second})

	result, err := framework.InjectProbe(context.Background(), "q1")
	if err != nil {
		t.Fatalf("inject should not error: %v", err)
	}
	if result.Status != CanaryStatusFailed {
		t.Fatalf("expected failed, got %s", result.Status)
	}
	if result.Error == "" {
		t.Fatal("expected error message")
	}
}

func TestFramework_HealthScore(t *testing.T) {
	framework := NewFramework(nil, nil)
	framework.Configure(ProbeConfig{QueueID: "q1", QueueName: "orders"})

	// Inject several successful probes
	for i := 0; i < 10; i++ {
		framework.InjectProbe(context.Background(), "q1")
	}

	score := framework.ComputeHealthScore("q1")
	if score.SuccessRate != 1.0 {
		t.Fatalf("expected 100%% success rate, got %.2f", score.SuccessRate)
	}
	if score.TotalProbes != 10 {
		t.Fatalf("expected 10 probes, got %d", score.TotalProbes)
	}
	if score.HealthScore <= 0 {
		t.Fatal("health score should be positive")
	}
}

func TestFramework_HealthScoreWithFailures(t *testing.T) {
	failProbe := func(ctx context.Context, queueID string, payload []byte) error {
		return fmt.Errorf("timeout")
	}

	framework := NewFramework(failProbe, nil)
	framework.Configure(ProbeConfig{QueueID: "q1", QueueName: "orders", Timeout: time.Millisecond})

	for i := 0; i < 5; i++ {
		framework.InjectProbe(context.Background(), "q1")
	}

	score := framework.ComputeHealthScore("q1")
	if score.SuccessRate != 0 {
		t.Fatalf("expected 0%% success rate, got %.2f", score.SuccessRate)
	}
	if score.ConsecutiveFails < 5 {
		t.Fatalf("expected >= 5 consecutive fails, got %d", score.ConsecutiveFails)
	}
}

func TestFramework_EmptyHealthScore(t *testing.T) {
	framework := NewFramework(nil, nil)
	framework.Configure(ProbeConfig{QueueID: "q1", QueueName: "orders"})

	score := framework.ComputeHealthScore("q1")
	if score.HealthScore != 1.0 {
		t.Fatal("no probes should default to healthy")
	}
}

func TestFramework_AlertCallback(t *testing.T) {
	failProbe := func(ctx context.Context, queueID string, payload []byte) error {
		return fmt.Errorf("fail")
	}

	framework := NewFramework(failProbe, nil)
	framework.Configure(ProbeConfig{QueueID: "q1", QueueName: "orders", Timeout: time.Millisecond})

	var mu sync.Mutex
	var alerts []Alert
	framework.SetAlertCallback(func(a Alert) {
		mu.Lock()
		defer mu.Unlock()
		alerts = append(alerts, a)
	})

	// Need 3+ consecutive failures to trigger alert
	for i := 0; i < 5; i++ {
		framework.InjectProbe(context.Background(), "q1")
	}

	mu.Lock()
	alertCount := len(alerts)
	mu.Unlock()

	if alertCount == 0 {
		t.Fatal("expected at least one alert after consecutive failures")
	}
}

func TestFramework_GetResults(t *testing.T) {
	framework := NewFramework(nil, nil)
	framework.Configure(ProbeConfig{QueueID: "q1"})

	framework.InjectProbe(context.Background(), "q1")
	framework.InjectProbe(context.Background(), "q1")

	results := framework.GetResults("q1")
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
}

func TestProbeConfig_Defaults(t *testing.T) {
	framework := NewFramework(nil, nil)
	framework.Configure(ProbeConfig{QueueID: "q1"})

	configs := framework.GetConfigs()
	if configs[0].Interval != time.Minute {
		t.Fatal("expected default interval of 1 minute")
	}
	if configs[0].Timeout != 30*time.Second {
		t.Fatal("expected default timeout of 30 seconds")
	}
}
