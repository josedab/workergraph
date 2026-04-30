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

func TestRun_ContextCancellation(t *testing.T) {
	f := NewFramework(nil, nil)
	// Interval must be <= ticker period (1s) to fire within timeout
	f.Configure(ProbeConfig{QueueID: "q1", Interval: 100 * time.Millisecond})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := f.Run(ctx)
	if err != context.DeadlineExceeded {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}

	results := f.GetResults("q1")
	if len(results) == 0 {
		t.Fatal("expected at least 1 result from Run")
	}
}

func TestComputeHealthScore_AllHealthy(t *testing.T) {
	f := NewFramework(nil, nil)
	f.Configure(ProbeConfig{QueueID: "q1", QueueName: "orders"})

	for i := 0; i < 10; i++ {
		f.InjectProbe(context.Background(), "q1")
	}

	score := f.ComputeHealthScore("q1")
	if score.SuccessRate != 1.0 {
		t.Fatalf("expected 1.0 success rate, got %f", score.SuccessRate)
	}
	if score.HealthScore < 0.7 {
		t.Fatalf("expected health score >= 0.7, got %f", score.HealthScore)
	}
}

func TestComputeHealthScore_AllUnhealthy(t *testing.T) {
	failFunc := func(_ context.Context, _ string, _ []byte) error {
		return fmt.Errorf("fail")
	}
	f := NewFramework(failFunc, nil)
	f.Configure(ProbeConfig{QueueID: "q1", Timeout: time.Millisecond})

	for i := 0; i < 10; i++ {
		f.InjectProbe(context.Background(), "q1")
	}

	score := f.ComputeHealthScore("q1")
	if score.SuccessRate != 0.0 {
		t.Fatalf("expected 0.0, got %f", score.SuccessRate)
	}
	if score.HealthScore != 0.0 {
		t.Fatalf("expected 0.0, got %f", score.HealthScore)
	}
}

func TestComputeHealthScore_Mixed(t *testing.T) {
	callCount := 0
	mixedFunc := func(_ context.Context, _ string, _ []byte) error {
		callCount++
		if callCount%2 == 0 {
			return fmt.Errorf("fail")
		}
		return nil
	}
	f := NewFramework(mixedFunc, nil)
	f.Configure(ProbeConfig{QueueID: "q1", Timeout: time.Second})

	for i := 0; i < 10; i++ {
		f.InjectProbe(context.Background(), "q1")
	}

	score := f.ComputeHealthScore("q1")
	if score.SuccessRate != 0.5 {
		t.Fatalf("expected 0.5 success rate, got %f", score.SuccessRate)
	}
}

func TestComputeHealthScore_NoProbes(t *testing.T) {
	f := NewFramework(nil, nil)
	f.Configure(ProbeConfig{QueueID: "q1"})

	score := f.ComputeHealthScore("q1")
	if score.HealthScore != 1.0 {
		t.Fatalf("expected 1.0 for no probes, got %f", score.HealthScore)
	}
}

func TestNewFramework_NilStore(t *testing.T) {
	f := NewFramework(nil, nil)
	if f == nil {
		t.Fatal("expected non-nil framework")
	}
	if f.maxResults != 1000 {
		t.Fatalf("expected maxResults 1000, got %d", f.maxResults)
	}
}

func TestInjectProbe_DuplicateName(t *testing.T) {
	f := NewFramework(nil, nil)
	f.Configure(ProbeConfig{QueueID: "q1"})
	f.Configure(ProbeConfig{QueueID: "q1"}) // overwrite

	configs := f.GetConfigs()
	if len(configs) != 1 {
		t.Fatalf("expected 1 config after duplicate, got %d", len(configs))
	}
}

func TestCheckAlerts_ThresholdCrossing(t *testing.T) {
	failFunc := func(_ context.Context, _ string, _ []byte) error {
		return fmt.Errorf("fail")
	}

	f := NewFramework(failFunc, nil)
	f.Configure(ProbeConfig{QueueID: "q1", QueueName: "orders", Timeout: time.Millisecond})

	var mu sync.Mutex
	var alerts []Alert
	f.SetAlertCallback(func(a Alert) {
		mu.Lock()
		alerts = append(alerts, a)
		mu.Unlock()
	})

	// Need 3+ consecutive failures
	for i := 0; i < 4; i++ {
		f.InjectProbe(context.Background(), "q1")
	}

	mu.Lock()
	count := len(alerts)
	mu.Unlock()
	if count == 0 {
		t.Fatal("expected alert after 3+ consecutive failures")
	}
}

func TestCheckAlerts_ScoreRecovery(t *testing.T) {
	callCount := 0
	recoverFunc := func(_ context.Context, _ string, _ []byte) error {
		callCount++
		if callCount <= 3 {
			return fmt.Errorf("fail")
		}
		return nil
	}

	f := NewFramework(recoverFunc, nil)
	f.Configure(ProbeConfig{QueueID: "q1", Timeout: time.Second})

	for i := 0; i < 5; i++ {
		f.InjectProbe(context.Background(), "q1")
	}

	score := f.ComputeHealthScore("q1")
	if score.ConsecutiveFails != 0 {
		t.Fatalf("expected 0 consecutive fails after recovery, got %d", score.ConsecutiveFails)
	}
}

func TestConcurrentInjectAndGetResults(t *testing.T) {
	f := NewFramework(nil, nil)
	f.Configure(ProbeConfig{QueueID: "q1"})

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			f.InjectProbe(context.Background(), "q1")
		}()
		go func() {
			defer wg.Done()
			f.GetResults("q1")
		}()
	}
	wg.Wait()

	results := f.GetResults("q1")
	if len(results) != 10 {
		t.Fatalf("expected 10 results, got %d", len(results))
	}
}
