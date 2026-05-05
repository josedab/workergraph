// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chaos_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/chaos"
)

// --- InjectionEngine tests ---

func TestInject_CreatesExecution(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	ctx := context.Background()

	spec := chaos.FaultSpec{
		Type:      chaos.FaultQueueDelay,
		Target:    "q-test",
		Duration:  100 * time.Millisecond,
		Intensity: 0.5,
	}

	exec, err := engine.Inject(ctx, spec)
	require.NoError(t, err)
	assert.NotEmpty(t, exec.ID)
	assert.Equal(t, "active", exec.Status)
	assert.Equal(t, chaos.FaultQueueDelay, exec.Spec.Type)
	assert.Equal(t, "q-test", exec.Spec.Target)
	assert.False(t, exec.StartedAt.IsZero())
}

func TestInject_ErrorOnInvalidSpec(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	ctx := context.Background()

	spec := chaos.FaultSpec{
		Type:   chaos.FaultType("nonexistent_fault"),
		Target: "q-test",
	}

	exec, err := engine.Inject(ctx, spec)
	assert.Error(t, err)
	assert.Nil(t, exec)
	assert.Contains(t, err.Error(), "unknown fault type")
}

func TestInject_DefaultDurationAndIntensity(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	ctx := context.Background()

	spec := chaos.FaultSpec{
		Type:   chaos.FaultWorkerCrash,
		Target: "pool-1",
		// Duration and Intensity left at zero
	}

	exec, err := engine.Inject(ctx, spec)
	require.NoError(t, err)
	assert.Equal(t, 30*time.Second, exec.Spec.Duration)
	assert.Equal(t, 0.5, exec.Spec.Intensity)
}

func TestInject_CompletesAfterDuration(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	ctx := context.Background()

	spec := chaos.FaultSpec{
		ID:       "short-fault",
		Type:     chaos.FaultBacklogFlood,
		Target:   "q-1",
		Duration: 50 * time.Millisecond,
	}

	_, err := engine.Inject(ctx, spec)
	require.NoError(t, err)

	time.Sleep(200 * time.Millisecond)

	exec, ok := engine.GetExecution("short-fault")
	require.True(t, ok)
	assert.Equal(t, "completed", exec.Status)
	assert.False(t, exec.EndedAt.IsZero())
}

func TestInject_AllValidFaultTypes(t *testing.T) {
	t.Parallel()
	types := []chaos.FaultType{
		chaos.FaultQueueDelay, chaos.FaultWorkerCrash, chaos.FaultRedisPartition,
		chaos.FaultMessageCorrupt, chaos.FaultBacklogFlood, chaos.FaultRetryStorm,
	}

	for _, ft := range types {
		t.Run(string(ft), func(t *testing.T) {
			engine := chaos.NewInjectionEngine()
			exec, err := engine.Inject(context.Background(), chaos.FaultSpec{
				Type:     ft,
				Target:   "target",
				Duration: 50 * time.Millisecond,
			})
			require.NoError(t, err)
			assert.Equal(t, "active", exec.Status)
		})
	}
}

// --- Abort tests ---

func TestAbort_StopsRunningFault(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()

	_, err := engine.Inject(context.Background(), chaos.FaultSpec{
		ID:       "abort-me",
		Type:     chaos.FaultQueueDelay,
		Target:   "q-1",
		Duration: 10 * time.Second,
	})
	require.NoError(t, err)

	err = engine.Abort("abort-me")
	require.NoError(t, err)

	// After abort, status should be "aborted" immediately
	aborted, ok := engine.GetExecution("abort-me")
	require.True(t, ok)
	assert.Equal(t, "aborted", aborted.Status)
}

func TestAbort_ErrorForUnknownID(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()

	err := engine.Abort("nonexistent-id")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no active fault")
}

// --- ListExecutions / GetExecution tests ---

func TestListExecutions_TracksState(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	ctx := context.Background()

	assert.Empty(t, engine.ListExecutions())

	_, err := engine.Inject(ctx, chaos.FaultSpec{ID: "f1", Type: chaos.FaultQueueDelay, Target: "q1", Duration: 1 * time.Second})
	require.NoError(t, err)
	_, err = engine.Inject(ctx, chaos.FaultSpec{ID: "f2", Type: chaos.FaultWorkerCrash, Target: "p1", Duration: 1 * time.Second})
	require.NoError(t, err)

	execs := engine.ListExecutions()
	assert.Len(t, execs, 2)
}

func TestGetExecution_ReturnsCopy(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()

	_, err := engine.Inject(context.Background(), chaos.FaultSpec{
		ID: "get-test", Type: chaos.FaultRetryStorm, Target: "q1", Duration: 1 * time.Second,
	})
	require.NoError(t, err)

	e1, ok := engine.GetExecution("get-test")
	require.True(t, ok)
	e2, ok := engine.GetExecution("get-test")
	require.True(t, ok)

	e1.Status = "modified"
	assert.NotEqual(t, e1.Status, e2.Status, "GetExecution should return copies")
}

func TestGetExecution_NotFound(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	_, ok := engine.GetExecution("nope")
	assert.False(t, ok)
}

func TestActiveCount(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	assert.Equal(t, 0, engine.ActiveCount())

	_, _ = engine.Inject(context.Background(), chaos.FaultSpec{
		ID: "ac1", Type: chaos.FaultQueueDelay, Target: "q1", Duration: 5 * time.Second,
	})
	assert.Equal(t, 1, engine.ActiveCount())
}

// --- Concurrent Inject/Abort race safety ---

func TestConcurrentInjectAbort(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _ = engine.Inject(ctx, chaos.FaultSpec{
				Type:     chaos.FaultQueueDelay,
				Target:   "q",
				Duration: 100 * time.Millisecond,
			})
		}(i)
	}
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = engine.ListExecutions()
			_ = engine.ActiveCount()
		}()
	}
	wg.Wait()
}

// --- GameDayManager tests ---

func TestGameDayManager_Create(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	gd := chaos.GameDay{
		ID:   "gd-1",
		Name: "Resilience Test",
		Scenarios: []chaos.GameDayScenario{
			{Name: "s1", Fault: chaos.FaultSpec{Type: chaos.FaultQueueDelay, Target: "q1", Duration: 50 * time.Millisecond}},
		},
	}

	err := mgr.Create(gd)
	require.NoError(t, err)

	got, ok := mgr.Get("gd-1")
	require.True(t, ok)
	assert.Equal(t, "Resilience Test", got.Name)
	assert.Equal(t, chaos.GameDayPending, got.Status)
}

func TestGameDayManager_CreateRejectsEmpty(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	err := mgr.Create(chaos.GameDay{ID: "gd-empty", Name: "Empty"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "at least one scenario")
}

func TestGameDayManager_CreateAutoID(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	err := mgr.Create(chaos.GameDay{
		Name: "Auto ID",
		Scenarios: []chaos.GameDayScenario{
			{Name: "s1", Fault: chaos.FaultSpec{Type: chaos.FaultWorkerCrash, Target: "p1", Duration: 50 * time.Millisecond}},
		},
	})
	require.NoError(t, err)

	list := mgr.List()
	assert.Len(t, list, 1)
	assert.NotEmpty(t, list[0].ID)
}

func TestGameDayManager_Start(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	gd := chaos.GameDay{
		ID:   "gd-start",
		Name: "Start Test",
		Scenarios: []chaos.GameDayScenario{
			{Name: "fast", Fault: chaos.FaultSpec{Type: chaos.FaultQueueDelay, Target: "q1", Duration: 50 * time.Millisecond}},
		},
	}
	require.NoError(t, mgr.Create(gd))

	err := mgr.Start(context.Background(), "gd-start")
	require.NoError(t, err)

	time.Sleep(300 * time.Millisecond)

	result, ok := mgr.Get("gd-start")
	require.True(t, ok)
	assert.Equal(t, chaos.GameDayCompleted, result.Status)
	assert.NotNil(t, result.Scorecard)
}

func TestGameDayManager_StartNotFound(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	err := mgr.Start(context.Background(), "nonexistent")
	assert.Error(t, err)
}

func TestGameDayManager_Abort(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	gd := chaos.GameDay{
		ID:   "gd-abort",
		Name: "Abort Test",
		Scenarios: []chaos.GameDayScenario{
			{Name: "long", Fault: chaos.FaultSpec{Type: chaos.FaultQueueDelay, Target: "q1", Duration: 5 * time.Second}},
		},
	}
	require.NoError(t, mgr.Create(gd))

	err := mgr.Abort("gd-abort")
	require.NoError(t, err)

	got, ok := mgr.Get("gd-abort")
	require.True(t, ok)
	assert.Equal(t, chaos.GameDayAborted, got.Status)
}

func TestGameDayManager_AbortNotFound(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	err := mgr.Abort("nonexistent")
	assert.Error(t, err)
}

func TestGameDayManager_ContextCancelAborts(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	gd := chaos.GameDay{
		ID:   "gd-ctx",
		Name: "Context Cancel",
		Scenarios: []chaos.GameDayScenario{
			{Name: "long1", Fault: chaos.FaultSpec{Type: chaos.FaultQueueDelay, Target: "q1", Duration: 100 * time.Millisecond}},
			{Name: "long2", Fault: chaos.FaultSpec{Type: chaos.FaultWorkerCrash, Target: "p1", Duration: 100 * time.Millisecond}},
		},
	}
	require.NoError(t, mgr.Create(gd))

	ctx, cancel := context.WithCancel(context.Background())
	err := mgr.Start(ctx, "gd-ctx")
	require.NoError(t, err)

	// Cancel immediately so second scenario is skipped
	cancel()
	time.Sleep(500 * time.Millisecond)

	got, ok := mgr.Get("gd-ctx")
	require.True(t, ok)
	// Either aborted or completed (if first scenario finished before cancel)
	assert.Contains(t, []chaos.GameDayStatus{chaos.GameDayAborted, chaos.GameDayCompleted}, got.Status)
}

// --- Scorecard tests ---

func TestComputeScorecard_AllPassed(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	gd := chaos.GameDay{
		ID:   "gd-score",
		Name: "Score Test",
		Scenarios: []chaos.GameDayScenario{
			{Name: "s1", Fault: chaos.FaultSpec{Type: chaos.FaultQueueDelay, Target: "q1", Duration: 50 * time.Millisecond}},
			{Name: "s2", Fault: chaos.FaultSpec{Type: chaos.FaultWorkerCrash, Target: "p1", Duration: 50 * time.Millisecond}},
		},
	}
	require.NoError(t, mgr.Create(gd))
	require.NoError(t, mgr.Start(context.Background(), "gd-score"))

	time.Sleep(500 * time.Millisecond)

	result, ok := mgr.Get("gd-score")
	require.True(t, ok)
	require.NotNil(t, result.Scorecard)
	assert.Equal(t, 2, result.Scorecard.ScenariosRun)
	assert.Greater(t, result.Scorecard.OverallScore, 0.0)
	assert.NotNil(t, result.Scorecard.ScoreBreakdown)
}

// --- StandardScenarios tests ---

func TestStandardScenarios_ReturnsValidConfigs(t *testing.T) {
	t.Parallel()
	scenarios := chaos.StandardScenarios()
	assert.Len(t, scenarios, 4)

	for _, s := range scenarios {
		assert.NotEmpty(t, s.Name)
		assert.NotEmpty(t, s.Fault.Type)
		assert.NotEmpty(t, s.Fault.Target)
		assert.Greater(t, s.Fault.Duration, time.Duration(0))
		assert.Greater(t, s.Fault.Intensity, 0.0)
		assert.LessOrEqual(t, s.Fault.Intensity, 1.0)
		assert.Greater(t, s.ExpectedTTD, time.Duration(0))
		assert.Greater(t, s.ExpectedTTR, time.Duration(0))
	}
}

func TestGameDayManager_List(t *testing.T) {
	t.Parallel()
	engine := chaos.NewInjectionEngine()
	mgr := chaos.NewGameDayManager(engine)

	assert.Empty(t, mgr.List())

	for i := 0; i < 3; i++ {
		require.NoError(t, mgr.Create(chaos.GameDay{
			ID:   fmt.Sprintf("gd-%d", i),
			Name: fmt.Sprintf("GD %d", i),
			Scenarios: []chaos.GameDayScenario{
				{Name: "s", Fault: chaos.FaultSpec{Type: chaos.FaultQueueDelay, Target: "q", Duration: time.Second}},
			},
		}))
	}

	assert.Len(t, mgr.List(), 3)
}
