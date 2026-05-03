// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package circuitbreaker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNew_DefaultsApplied(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "test"})
	if b.cfg.FailureThreshold != 5 {
		t.Fatalf("expected default FailureThreshold=5, got %d", b.cfg.FailureThreshold)
	}
	if b.cfg.SuccessThreshold != 3 {
		t.Fatalf("expected default SuccessThreshold=3, got %d", b.cfg.SuccessThreshold)
	}
	if b.cfg.OpenTimeout != 30*time.Second {
		t.Fatalf("expected default OpenTimeout=30s, got %v", b.cfg.OpenTimeout)
	}
	if b.GetState() != StateClosed {
		t.Fatalf("expected initial state closed, got %s", b.GetState())
	}
}

func TestAllow_ClosedReturnsNil(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "test", FailureThreshold: 3})
	if err := b.Allow(); err != nil {
		t.Fatalf("Allow() should return nil when closed, got %v", err)
	}
}

func TestAllow_OpenReturnsError(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "test", FailureThreshold: 2, OpenTimeout: 10 * time.Minute})

	b.RecordFailure()
	b.RecordFailure()

	if b.GetState() != StateOpen {
		t.Fatalf("expected open, got %s", b.GetState())
	}
	err := b.Allow()
	if !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}
}

func TestTransition_ClosedToOpenAfterNFailures(t *testing.T) {
	t.Parallel()
	threshold := 3
	b := New(Config{Name: "test", FailureThreshold: threshold, OpenTimeout: 10 * time.Minute})

	for i := 0; i < threshold-1; i++ {
		b.RecordFailure()
		if b.GetState() != StateClosed {
			t.Fatalf("should remain closed after %d failures", i+1)
		}
	}
	b.RecordFailure()
	if b.GetState() != StateOpen {
		t.Fatalf("expected open after %d failures, got %s", threshold, b.GetState())
	}
}

func TestTransition_OpenToHalfOpenAfterTimeout(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "test", FailureThreshold: 1, OpenTimeout: 1 * time.Millisecond, HalfOpenMaxCalls: 3})

	b.RecordFailure()
	if b.GetState() != StateOpen {
		t.Fatalf("expected open, got %s", b.GetState())
	}

	require.Eventually(t, func() bool {
		return b.Allow() == nil
	}, 5*time.Second, time.Millisecond)
	if b.GetState() != StateHalfOpen {
		t.Fatalf("expected half-open, got %s", b.GetState())
	}
}

func TestTransition_HalfOpenToClosedOnSuccess(t *testing.T) {
	t.Parallel()
	b := New(Config{
		Name:             "test",
		FailureThreshold: 1,
		SuccessThreshold: 2,
		OpenTimeout:      1 * time.Millisecond,
		HalfOpenMaxCalls: 5,
	})

	b.RecordFailure()
	require.Eventually(t, func() bool {
		return b.Allow() == nil
	}, 5*time.Second, time.Millisecond)

	b.RecordSuccess()
	if b.GetState() != StateHalfOpen {
		t.Fatalf("should still be half-open after 1 success, got %s", b.GetState())
	}
	b.RecordSuccess()
	if b.GetState() != StateClosed {
		t.Fatalf("expected closed after 2 successes in half-open, got %s", b.GetState())
	}
}

func TestTransition_HalfOpenToOpenOnFailure(t *testing.T) {
	t.Parallel()
	b := New(Config{
		Name:             "test",
		FailureThreshold: 1,
		SuccessThreshold: 3,
		OpenTimeout:      1 * time.Millisecond,
		HalfOpenMaxCalls: 5,
	})

	b.RecordFailure()
	require.Eventually(t, func() bool {
		return b.Allow() == nil
	}, 5*time.Second, time.Millisecond)

	b.RecordFailure()
	if b.GetState() != StateOpen {
		t.Fatalf("expected open after failure in half-open, got %s", b.GetState())
	}
}

func TestHalfOpen_MaxCallsEnforced(t *testing.T) {
	t.Parallel()
	b := New(Config{
		Name:             "test",
		FailureThreshold: 1,
		OpenTimeout:      1 * time.Millisecond,
		HalfOpenMaxCalls: 2,
	})

	b.RecordFailure()
	require.Eventually(t, func() bool {
		return b.Allow() == nil
	}, 5*time.Second, time.Millisecond)

	// First call already consumed by require.Eventually, halfOpenCalls=1
	// Second call, halfOpenCalls=2
	if err := b.Allow(); err != nil {
		t.Fatalf("second half-open call should be allowed: %v", err)
	}
	// Third call exceeds max
	if err := b.Allow(); !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen when max half-open calls exceeded, got %v", err)
	}
}

func TestExecute_SuccessPath(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "exec-test", FailureThreshold: 3})

	called := false
	err := b.Execute(func() error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("Execute should succeed: %v", err)
	}
	if !called {
		t.Fatal("function was not called")
	}
}

func TestExecute_FailurePath(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "exec-test", FailureThreshold: 3})

	sentinel := errors.New("boom")
	err := b.Execute(func() error { return sentinel })
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	stats := b.Stats()
	if stats.Failures != 1 {
		t.Fatalf("expected 1 failure recorded, got %d", stats.Failures)
	}
}

func TestExecute_CircuitOpenSkipsFunction(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "exec-test", FailureThreshold: 1, OpenTimeout: 10 * time.Minute})

	b.RecordFailure()

	called := false
	err := b.Execute(func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}
	if called {
		t.Fatal("function should not have been called when circuit is open")
	}
}

func TestOnStateChange_ListenerCalled(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "listener-test", FailureThreshold: 1, OpenTimeout: 10 * time.Minute})

	var transitions []struct{ from, to State }
	b.OnStateChange(func(name string, from, to State) {
		transitions = append(transitions, struct{ from, to State }{from, to})
	})

	b.RecordFailure() // closed → open

	if len(transitions) != 1 {
		t.Fatalf("expected 1 transition, got %d", len(transitions))
	}
	if transitions[0].from != StateClosed || transitions[0].to != StateOpen {
		t.Fatalf("expected closed→open, got %s→%s", transitions[0].from, transitions[0].to)
	}
}

func TestReset(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "reset-test", FailureThreshold: 1, OpenTimeout: 10 * time.Minute})

	b.RecordFailure()
	if b.GetState() != StateOpen {
		t.Fatalf("expected open, got %s", b.GetState())
	}

	b.Reset()
	if b.GetState() != StateClosed {
		t.Fatalf("expected closed after reset, got %s", b.GetState())
	}
	if err := b.Allow(); err != nil {
		t.Fatalf("Allow should succeed after reset: %v", err)
	}
}

func TestStats(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "stats-test", FailureThreshold: 5})

	b.RecordFailure()
	b.RecordFailure()

	stats := b.Stats()
	if stats.Name != "stats-test" {
		t.Fatalf("expected name stats-test, got %s", stats.Name)
	}
	if stats.Failures != 2 {
		t.Fatalf("expected 2 failures, got %d", stats.Failures)
	}
	if stats.State != StateClosed {
		t.Fatalf("expected closed, got %s", stats.State)
	}
}

// --- Registry tests ---

func TestRegistry_GetCreatesDefault(t *testing.T) {
	t.Parallel()
	r := NewRegistry()

	b1 := r.Get("adapter-a")
	b2 := r.Get("adapter-a")
	if b1 != b2 {
		t.Fatal("Get with same name should return the same breaker")
	}
	if b1.cfg.Name != "adapter-a" {
		t.Fatalf("expected name adapter-a, got %s", b1.cfg.Name)
	}
}

func TestRegistry_RegisterCustomConfig(t *testing.T) {
	t.Parallel()
	r := NewRegistry()

	b := r.Register(Config{Name: "custom", FailureThreshold: 10})
	if b.cfg.FailureThreshold != 10 {
		t.Fatalf("expected threshold 10, got %d", b.cfg.FailureThreshold)
	}

	got := r.Get("custom")
	if got != b {
		t.Fatal("Get should return the registered breaker")
	}
}

func TestRegistry_IndependentBreakers(t *testing.T) {
	t.Parallel()
	r := NewRegistry()

	a := r.Register(Config{Name: "a", FailureThreshold: 1, OpenTimeout: 10 * time.Minute})
	b := r.Register(Config{Name: "b", FailureThreshold: 1, OpenTimeout: 10 * time.Minute})

	a.RecordFailure()

	if a.GetState() != StateOpen {
		t.Fatal("breaker a should be open")
	}
	if b.GetState() != StateClosed {
		t.Fatal("breaker b should remain closed")
	}
}

func TestRegistry_AllStats(t *testing.T) {
	t.Parallel()
	r := NewRegistry()
	r.Register(Config{Name: "x", FailureThreshold: 5})
	r.Register(Config{Name: "y", FailureThreshold: 5})

	stats := r.AllStats()
	if len(stats) != 2 {
		t.Fatalf("expected 2 stats entries, got %d", len(stats))
	}
}

func TestRegistry_ResetAll(t *testing.T) {
	t.Parallel()
	r := NewRegistry()
	a := r.Register(Config{Name: "a", FailureThreshold: 1, OpenTimeout: 10 * time.Minute})
	b := r.Register(Config{Name: "b", FailureThreshold: 1, OpenTimeout: 10 * time.Minute})

	a.RecordFailure()
	b.RecordFailure()

	r.ResetAll()
	if a.GetState() != StateClosed || b.GetState() != StateClosed {
		t.Fatal("all breakers should be closed after ResetAll")
	}
}

// --- ChaosInjector tests ---

func TestChaosInjector_BlocksProductionWithoutDryRun(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("production", false)

	err := ci.StartExperiment(context.Background(), ChaosExperiment{
		ID:     "exp-1",
		Name:   "test",
		Type:   ChaosQueueFailure,
		Target: "default",
	})
	if err == nil {
		t.Fatal("expected error blocking production chaos without dry_run")
	}
}

func TestChaosInjector_AllowsProductionWithDryRun(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("production", false)

	err := ci.StartExperiment(context.Background(), ChaosExperiment{
		ID:     "exp-1",
		Name:   "test",
		Type:   ChaosQueueFailure,
		Target: "default",
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("should allow production chaos with DryRun=true: %v", err)
	}
}

func TestChaosInjector_AllowsProductionWithInjectorDryRun(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("production", true)

	err := ci.StartExperiment(context.Background(), ChaosExperiment{
		ID:     "exp-2",
		Name:   "test",
		Type:   ChaosWorkerCrash,
		Target: "workers",
	})
	if err != nil {
		t.Fatalf("should allow when injector dryRun=true: %v", err)
	}
}

func TestChaosInjector_AllowsNonProduction(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("staging", false)

	err := ci.StartExperiment(context.Background(), ChaosExperiment{
		ID:     "exp-3",
		Name:   "test",
		Type:   ChaosNetworkPartition,
		Target: "redis",
	})
	if err != nil {
		t.Fatalf("should allow non-production chaos: %v", err)
	}
}

func TestChaosInjector_IsAffected(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("staging", false)

	_ = ci.StartExperiment(context.Background(), ChaosExperiment{
		ID:       "exp-4",
		Name:     "test",
		Type:     ChaosQueueFailure,
		Target:   "default",
		Duration: 1 * time.Minute,
	})

	if !ci.IsAffected("default", ChaosQueueFailure) {
		t.Fatal("target should be affected")
	}
	if ci.IsAffected("other-queue", ChaosQueueFailure) {
		t.Fatal("different target should not be affected")
	}
	if ci.IsAffected("default", ChaosWorkerCrash) {
		t.Fatal("different chaos type should not be affected")
	}
}

func TestChaosInjector_IsAffected_DryRunNotAffected(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("production", true)

	_ = ci.StartExperiment(context.Background(), ChaosExperiment{
		ID:       "exp-5",
		Name:     "dry-run-test",
		Type:     ChaosQueueFailure,
		Target:   "default",
		Duration: 1 * time.Minute,
	})

	if ci.IsAffected("default", ChaosQueueFailure) {
		t.Fatal("dry-run experiments should not affect targets")
	}
}

func TestChaosInjector_StopExperiment(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("staging", false)

	_ = ci.StartExperiment(context.Background(), ChaosExperiment{
		ID:       "exp-6",
		Name:     "test",
		Type:     ChaosQueueFailure,
		Target:   "default",
		Duration: 1 * time.Minute,
	})

	if err := ci.StopExperiment("exp-6"); err != nil {
		t.Fatalf("StopExperiment failed: %v", err)
	}
	if ci.IsAffected("default", ChaosQueueFailure) {
		t.Fatal("stopped experiment should not affect target")
	}
}

func TestChaosInjector_StopExperiment_NotFound(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("staging", false)
	if err := ci.StopExperiment("nonexistent"); err == nil {
		t.Fatal("expected error for nonexistent experiment")
	}
}

func TestChaosInjector_ActiveExperiments(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("staging", false)

	_ = ci.StartExperiment(context.Background(), ChaosExperiment{
		ID: "a", Name: "a", Type: ChaosQueueFailure, Target: "q1", Duration: 1 * time.Minute,
	})
	_ = ci.StartExperiment(context.Background(), ChaosExperiment{
		ID: "b", Name: "b", Type: ChaosWorkerCrash, Target: "w1", Duration: 1 * time.Minute,
	})

	active := ci.ActiveExperiments()
	if len(active) != 2 {
		t.Fatalf("expected 2 active experiments, got %d", len(active))
	}
}

func TestChaosInjector_DefaultDuration(t *testing.T) {
	t.Parallel()
	ci := NewChaosInjector("staging", false)

	_ = ci.StartExperiment(context.Background(), ChaosExperiment{
		ID: "dur-test", Name: "test", Type: ChaosQueueFailure, Target: "q1",
	})

	active := ci.ActiveExperiments()
	if len(active) != 1 {
		t.Fatal("expected 1 active experiment")
	}
	// Default duration should be 5 minutes
	expectedExpiry := active[0].StartedAt.Add(5 * time.Minute)
	diff := active[0].ExpiresAt.Sub(expectedExpiry)
	if diff < -time.Second || diff > time.Second {
		t.Fatalf("expected expiry ~5min after start, got %v", active[0].ExpiresAt)
	}
}

func TestDefaultPlaybooks(t *testing.T) {
	t.Parallel()
	playbooks := DefaultPlaybooks()
	if len(playbooks) == 0 {
		t.Fatal("expected at least one default playbook")
	}
	for _, pb := range playbooks {
		if pb.ID == "" {
			t.Fatal("playbook ID must not be empty")
		}
		if pb.Name == "" {
			t.Fatal("playbook Name must not be empty")
		}
		if len(pb.Steps) == 0 {
			t.Fatalf("playbook %q has no steps", pb.Name)
		}
		for _, step := range pb.Steps {
			if !step.DryRun {
				t.Fatalf("default playbook step %q should have DryRun=true", step.Name)
			}
		}
	}
}

func TestDefaultConfig(t *testing.T) {
	t.Parallel()
	cfg := DefaultConfig("my-breaker")
	if cfg.Name != "my-breaker" {
		t.Fatalf("expected name my-breaker, got %s", cfg.Name)
	}
	if cfg.FailureThreshold != 5 {
		t.Fatalf("expected FailureThreshold=5, got %d", cfg.FailureThreshold)
	}
}

// --- Concurrency tests ---

func TestConcurrent_AllowAndRecordFailure(t *testing.T) {
	t.Parallel()
	b := New(Config{Name: "concurrent", FailureThreshold: 100, OpenTimeout: 10 * time.Minute})

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_ = b.Allow()
				b.RecordFailure()
				b.RecordSuccess()
			}
		}()
	}
	wg.Wait()
	// Just verifying no data races; the test passes if no panic occurs
}

func TestConcurrent_RegistryAccess(t *testing.T) {
	t.Parallel()
	r := NewRegistry()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := "breaker"
			if i%2 == 0 {
				name = "other"
			}
			b := r.Get(name)
			_ = b.Allow()
			b.RecordFailure()
			_ = r.AllStats()
		}(i)
	}
	wg.Wait()
}
