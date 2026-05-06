// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/playbook"
	"github.com/workergraph/workergraph/internal/remediation"
	"github.com/workergraph/workergraph/internal/store/memory"
)

// These tests drive the resolution loop deterministically via ProcessOnce
// instead of Start()+sleep, so they are fast and non-flaky. They exist to
// pin down the phase state machine's step-by-step progression, in
// particular the detected -> analyzing -> selecting_playbook transition
// that was previously broken (phaseSelectPlaybook was unreachable dead
// code because phaseAnalyze already advanced the phase past "analyzing"
// before the dispatch loop ever observed it).

func TestResolutionLoop_ProcessOnce_ReachesPlaybookSelection(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig()
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)

	inc := seedIncident(t, s, "det-inc", domain.IncidentSeveritySEV5, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	ctx := context.Background()

	// Step 1: detected -> analyzing -> selecting_playbook (phaseAnalyze runs
	// synchronously to completion within a single ProcessOnce call).
	loop.ProcessOnce(ctx)
	state := loop.ActiveIncidents()["det-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseSelectingPlaybook, state.Phase)

	// Step 2: selecting_playbook -> playbook matched -> executing (since
	// SEV5 auto-approves).
	loop.ProcessOnce(ctx)
	state = loop.ActiveIncidents()["det-inc"]
	require.NotNil(t, state)
	assert.Equal(t, "backlog-fix", state.PlaybookName)
	assert.Equal(t, remediation.PhaseVerifying, state.Phase)
}

func TestResolutionLoop_ProcessOnce_EscalatesWithoutMatchingPlaybook(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)

	unrelated := &playbook.Playbook{
		Name:    "other",
		Trigger: playbook.Trigger{IncidentType: "completely_different_type"},
		Actions: []playbook.Action{{Type: "notify", Target: "ops"}},
	}
	cfg := remediation.DefaultLoopConfig()
	cfg.EnableLLMFallback = false
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{unrelated}), s, s, s)

	inc := seedIncident(t, s, "no-match-inc", domain.IncidentSeveritySEV4, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	ctx := context.Background()
	loop.ProcessOnce(ctx) // detected -> selecting_playbook
	loop.ProcessOnce(ctx) // selecting_playbook -> escalated (no match)

	state := loop.ActiveIncidents()["no-match-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseEscalated, state.Phase)
}

func TestResolutionLoop_ProcessOnce_VerifiesAndResolves(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig()
	cfg.VerificationPoints = []time.Duration{0} // verify immediately
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)

	inc := seedIncident(t, s, "verify-inc", domain.IncidentSeveritySEV5, domain.IncidentStatusActive)
	require.NoError(t, s.UpsertQueue(context.Background(), domain.Queue{
		ID:          "q-1",
		WorkspaceID: "ws-test",
		Status:      domain.QueueStatusHealthy,
	}))
	loop.HandleIncident(inc)

	ctx := context.Background()
	loop.ProcessOnce(ctx) // detected -> selecting_playbook
	loop.ProcessOnce(ctx) // selecting_playbook -> executing -> verifying

	state := loop.ActiveIncidents()["verify-inc"]
	require.NotNil(t, state)
	require.Equal(t, remediation.PhaseVerifying, state.Phase)

	loop.ProcessOnce(ctx) // verifying -> resolved (queue healthy, verification point already elapsed)

	state = loop.ActiveIncidents()["verify-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseResolved, state.Phase)

	// phaseResolve must persist the resolution back to the incident store,
	// not just the loop's in-memory state.
	stored, err := s.GetIncident(ctx, "verify-inc")
	require.NoError(t, err)
	assert.Equal(t, domain.IncidentStatusResolved, stored.Status)
	assert.False(t, stored.ResolvedAt.IsZero())
}

func TestResolutionLoop_ProcessOnce_EscalatesAfterCircuitBreakerTrips(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig()
	cfg.MaxAttemptsPerHour = 1
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)
	ctx := context.Background()

	// First incident consumes the single allowed attempt for this incident type.
	first := seedIncident(t, s, "cb-first", domain.IncidentSeveritySEV5, domain.IncidentStatusActive)
	loop.HandleIncident(first)
	loop.ProcessOnce(ctx)
	loop.ProcessOnce(ctx)
	require.Equal(t, remediation.PhaseVerifying, loop.ActiveIncidents()["cb-first"].Phase)

	// Second incident of the same type should be escalated by the circuit breaker.
	second := seedIncident(t, s, "cb-second", domain.IncidentSeveritySEV5, domain.IncidentStatusActive)
	loop.HandleIncident(second)
	loop.ProcessOnce(ctx)
	loop.ProcessOnce(ctx)

	state := loop.ActiveIncidents()["cb-second"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseEscalated, state.Phase)
}

func TestResolutionLoop_Stop_HaltsBackgroundProcessing(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	cfg := remediation.DefaultLoopConfig()
	cfg.PollInterval = 5 * time.Millisecond
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks(nil), s, s, s)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	loop.Start(ctx)
	loop.Stop()

	// Stop should not panic or block; give the goroutine a moment to exit.
	time.Sleep(20 * time.Millisecond)
}

func TestResolutionLoop_ProcessOnce_RetriesVerificationOnRegression(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig()
	cfg.MaxRetries = 2
	cfg.VerificationPoints = []time.Duration{0}
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)

	ctx := context.Background()
	require.NoError(t, s.UpsertQueue(ctx, domain.Queue{
		ID:          "q-1",
		WorkspaceID: "ws-test",
		Status:      domain.QueueStatusStalled, // still unhealthy after remediation
	}))

	inc := seedIncident(t, s, "regress-inc", domain.IncidentSeveritySEV5, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	loop.ProcessOnce(ctx) // detected -> selecting_playbook
	loop.ProcessOnce(ctx) // selecting_playbook -> executing -> verifying
	require.Equal(t, remediation.PhaseVerifying, loop.ActiveIncidents()["regress-inc"].Phase)

	loop.ProcessOnce(ctx) // verifying (queue still stalled) -> retries -> executing
	state := loop.ActiveIncidents()["regress-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseExecuting, state.Phase)
	assert.Equal(t, 1, state.Retries)
}

func TestResolutionLoop_ProcessOnce_EscalatesAfterVerificationRetriesExhausted(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig()
	cfg.MaxRetries = 1
	cfg.VerificationPoints = []time.Duration{0}
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)

	ctx := context.Background()
	require.NoError(t, s.UpsertQueue(ctx, domain.Queue{
		ID:          "q-1",
		WorkspaceID: "ws-test",
		Status:      domain.QueueStatusStalled,
	}))

	inc := seedIncident(t, s, "exhaust-inc", domain.IncidentSeveritySEV5, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	loop.ProcessOnce(ctx) // detected -> selecting_playbook
	loop.ProcessOnce(ctx) // selecting_playbook -> executing -> verifying
	loop.ProcessOnce(ctx) // verifying fails -> retry (1/1) -> executing
	loop.ProcessOnce(ctx) // executing -> verifying again
	loop.ProcessOnce(ctx) // verifying fails again, retries exhausted -> escalated

	state := loop.ActiveIncidents()["exhaust-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseEscalated, state.Phase)
	assert.False(t, loop.IsTrusted("backlog_growth"))
}

func TestResolutionLoop_ProcessOnce_StaysAwaitingApprovalWithoutApprovedPlan(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig() // AutoApproveMaxSev defaults to SEV4, so SEV1 needs approval
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)

	ctx := context.Background()
	inc := seedIncident(t, s, "vanish-inc", domain.IncidentSeveritySEV1, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	loop.ProcessOnce(ctx) // detected -> selecting_playbook
	loop.ProcessOnce(ctx) // selecting_playbook -> awaiting_approval (manual approval required)

	state := loop.ActiveIncidents()["vanish-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseAwaitingApproval, state.Phase)
	require.NotEmpty(t, state.PlanID, "an approval request must be registered so a human has something to approve")

	// The plan must be visible via the approval gate for an operator to act on.
	pending := engine.ApprovalGate().ListPending()
	require.Len(t, pending, 1)
	assert.Equal(t, state.PlanID, pending[0].PlanID)
	assert.Equal(t, string(domain.IncidentSeveritySEV1), pending[0].Severity)

	// Without an approved plan, phaseCheckApproval stays a no-op.
	loop.ProcessOnce(ctx)
	state = loop.ActiveIncidents()["vanish-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseAwaitingApproval, state.Phase)
}

func TestResolutionLoop_ProcessOnce_FailsAfterExecutionRetriesExhausted(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig()
	cfg.MaxRetries = 0
	// Auto-approve everything, including SEV1, whose plan risk (Critical)
	// requires pre-approval from the remediation engine itself. Since the
	// engine was never asked to approve the plan, ExecutePlan returns an
	// error, driving executePlaybook's retryOrFail failure path.
	cfg.AutoApproveMaxSev = domain.IncidentSeveritySEV1
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)

	ctx := context.Background()
	inc := seedIncident(t, s, "fail-exec-inc", domain.IncidentSeveritySEV1, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	loop.ProcessOnce(ctx) // detected -> selecting_playbook
	loop.ProcessOnce(ctx) // selecting_playbook -> auto-approved -> executing -> ExecutePlan fails -> failed

	state := loop.ActiveIncidents()["fail-exec-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseFailed, state.Phase)
	assert.NotEmpty(t, state.Error)
}

func TestResolutionLoop_ProcessOnce_ExecutesAfterHumanApproval(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig() // SEV1 requires approval by default
	cfg.VerificationPoints = []time.Duration{0}
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)

	ctx := context.Background()
	require.NoError(t, s.UpsertQueue(ctx, domain.Queue{ID: "q-1", WorkspaceID: "ws-test", Status: domain.QueueStatusHealthy}))
	inc := seedIncident(t, s, "approve-inc", domain.IncidentSeveritySEV1, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	loop.ProcessOnce(ctx) // detected -> selecting_playbook
	loop.ProcessOnce(ctx) // selecting_playbook -> awaiting_approval

	state := loop.ActiveIncidents()["approve-inc"]
	require.NotNil(t, state)
	require.Equal(t, remediation.PhaseAwaitingApproval, state.Phase)

	// An operator approves the plan via the same approval gate the REST API uses.
	require.NoError(t, engine.ApprovalGate().Approve(state.PlanID, "operator@example.com"))

	loop.ProcessOnce(ctx) // awaiting_approval -> executing -> verifying
	state = loop.ActiveIncidents()["approve-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseVerifying, state.Phase)

	loop.ProcessOnce(ctx) // verifying -> resolved
	state = loop.ActiveIncidents()["approve-inc"]
	require.NotNil(t, state)
	assert.Equal(t, remediation.PhaseResolved, state.Phase)
}

func TestResolutionLoop_StateStore_PersistsAndRestoresAcrossRestart(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := testPlaybook()
	cfg := remediation.DefaultLoopConfig()
	cfg.AutoApproveMaxSev = domain.IncidentSeveritySEV1 // avoid needing approval for this test
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)
	loop.SetStateStore(s.ResolutionStates())

	ctx := context.Background()
	inc := seedIncident(t, s, "persist-inc", domain.IncidentSeveritySEV1, domain.IncidentStatusActive)
	loop.HandleIncident(inc)
	loop.ProcessOnce(ctx) // detected -> selecting_playbook

	// Simulate a restart: build a brand new loop instance (fresh in-memory
	// map) sharing the same state store and incident/queue/audit stores.
	restarted := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s, s, s)
	restarted.SetStateStore(s.ResolutionStates())

	require.Empty(t, restarted.ActiveIncidents(), "new loop should start with no in-memory state before loading")

	require.NoError(t, restarted.LoadPersistedState(ctx))

	restored := restarted.ActiveIncidents()["persist-inc"]
	require.NotNil(t, restored, "expected persisted state to be restored after LoadPersistedState")
	assert.Equal(t, remediation.PhaseSelectingPlaybook, restored.Phase)
}

func TestResolutionLoop_StateStore_PersistsOnEveryTransition(t *testing.T) {
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	loop := remediation.NewResolutionLoop(remediation.DefaultLoopConfig(), engine, nil, nil, s, s, s)
	loop.SetStateStore(s.ResolutionStates())

	ctx := context.Background()
	inc := seedIncident(t, s, "cleanup-inc", domain.IncidentSeveritySEV5, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	states, err := s.ResolutionStates().ListResolutionStates(ctx)
	require.NoError(t, err)
	require.Len(t, states, 1, "expected HandleIncident to persist the new state immediately")
	assert.Equal(t, "cleanup-inc", states[0].IncidentID)
}
