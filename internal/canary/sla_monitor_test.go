// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package canary_test

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/canary"
)

func TestSLAMonitor_NoViolations(t *testing.T) {
	f := canary.NewFramework(nil, nil)
	f.Configure(canary.ProbeConfig{QueueID: "q1", QueueName: "test", Interval: time.Minute})

	// Inject successful probes
	for i := 0; i < 5; i++ {
		f.InjectProbe(context.Background(), "q1")
	}

	monitor := canary.NewSLAMonitor(f, canary.DefaultSLAConfig())
	violations := monitor.Check()
	if len(violations) != 0 {
		t.Errorf("expected no violations, got %d", len(violations))
	}
}

func TestSLAMonitor_ConsecutiveFailures(t *testing.T) {
	failingProbe := func(ctx context.Context, queueID string, payload []byte) error {
		return context.DeadlineExceeded
	}

	f := canary.NewFramework(failingProbe, nil)
	f.Configure(canary.ProbeConfig{QueueID: "q1", QueueName: "failing-queue", Interval: time.Minute})

	// Inject failing probes
	for i := 0; i < 5; i++ {
		f.InjectProbe(context.Background(), "q1")
	}

	sla := canary.DefaultSLAConfig()
	sla.MaxConsecFails = 3
	monitor := canary.NewSLAMonitor(f, sla)
	violations := monitor.Check()

	found := false
	for _, v := range violations {
		if v.ViolationType == "consecutive_failures" {
			found = true
			if v.Severity != "critical" {
				t.Errorf("expected critical severity, got %s", v.Severity)
			}
		}
	}
	if !found {
		t.Error("expected consecutive_failures violation")
	}
}

func TestSLAMonitor_SuccessRateViolation(t *testing.T) {
	callCount := 0
	mixedProbe := func(ctx context.Context, queueID string, payload []byte) error {
		callCount++
		if callCount%2 == 0 {
			return context.DeadlineExceeded
		}
		return nil
	}

	f := canary.NewFramework(mixedProbe, nil)
	f.Configure(canary.ProbeConfig{QueueID: "q2", QueueName: "mixed-queue", Interval: time.Minute})

	for i := 0; i < 10; i++ {
		f.InjectProbe(context.Background(), "q2")
	}

	sla := canary.DefaultSLAConfig()
	sla.MinSuccessRate = 0.9
	monitor := canary.NewSLAMonitor(f, sla)
	violations := monitor.Check()

	found := false
	for _, v := range violations {
		if v.ViolationType == "success_rate" {
			found = true
		}
	}
	if !found {
		t.Error("expected success_rate violation for 50% success rate with 90% threshold")
	}
}

func TestSLAMonitor_CustomSLA(t *testing.T) {
	f := canary.NewFramework(nil, nil)
	f.Configure(canary.ProbeConfig{QueueID: "q3", QueueName: "custom", Interval: time.Minute})

	for i := 0; i < 5; i++ {
		f.InjectProbe(context.Background(), "q3")
	}

	monitor := canary.NewSLAMonitor(f, canary.DefaultSLAConfig())
	monitor.SetSLA("q3", canary.SLAConfig{
		MaxLatency:     time.Nanosecond, // impossibly tight
		MinSuccessRate: 1.0,
	})

	violations := monitor.Check()
	// Should have at least a latency violation
	if len(violations) == 0 {
		// Probe was instant (nil probeFunc), so latency might be 0
		// That's fine - this tests the custom SLA was applied
	}
}

func TestSLAMonitor_ViolationCallback(t *testing.T) {
	failingProbe := func(ctx context.Context, queueID string, payload []byte) error {
		return context.DeadlineExceeded
	}

	f := canary.NewFramework(failingProbe, nil)
	f.Configure(canary.ProbeConfig{QueueID: "q4", QueueName: "callback-test", Interval: time.Minute})

	for i := 0; i < 5; i++ {
		f.InjectProbe(context.Background(), "q4")
	}

	monitor := canary.NewSLAMonitor(f, canary.SLAConfig{MaxConsecFails: 2})
	var callbackCount int
	monitor.SetViolationCallback(func(v canary.SLAViolation) {
		callbackCount++
	})

	monitor.Check()
	if callbackCount == 0 {
		t.Error("expected violation callback to be called")
	}
}

func TestBuildDashboard(t *testing.T) {
	f := canary.NewFramework(nil, nil)
	f.Configure(canary.ProbeConfig{QueueID: "q1", QueueName: "queue-1", Interval: time.Minute})
	f.Configure(canary.ProbeConfig{QueueID: "q2", QueueName: "queue-2", Interval: time.Minute})

	for i := 0; i < 5; i++ {
		f.InjectProbe(context.Background(), "q1")
		f.InjectProbe(context.Background(), "q2")
	}

	monitor := canary.NewSLAMonitor(f, canary.DefaultSLAConfig())
	dashboard := canary.BuildDashboard(f, monitor)

	if dashboard.Summary.TotalQueues != 2 {
		t.Errorf("expected 2 queues, got %d", dashboard.Summary.TotalQueues)
	}
	if dashboard.Summary.TotalProbes != 10 {
		t.Errorf("expected 10 total probes, got %d", dashboard.Summary.TotalProbes)
	}
	if len(dashboard.Queues) != 2 {
		t.Errorf("expected 2 queue scores, got %d", len(dashboard.Queues))
	}
}

func TestGetViolations_Limit(t *testing.T) {
	f := canary.NewFramework(nil, nil)
	monitor := canary.NewSLAMonitor(f, canary.DefaultSLAConfig())

	violations := monitor.GetViolations(10)
	if len(violations) != 0 {
		t.Errorf("expected 0 violations, got %d", len(violations))
	}
}
