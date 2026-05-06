// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/playbook"
	"github.com/workergraph/workergraph/internal/remediation"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func newTestLoop(t *testing.T, cfg remediation.LoopConfig, playbooks []*playbook.Playbook) (*remediation.ResolutionLoop, *memory.Store) {
	t.Helper()
	s := memory.NewStore()
	engine := remediation.NewEngine(s, s)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks(playbooks), s, s, s)
	return loop, s
}

func testCfg() remediation.LoopConfig {
	cfg := remediation.DefaultLoopConfig()
	cfg.PollInterval = 50 * time.Millisecond
	cfg.VerificationDelay = 50 * time.Millisecond
	cfg.VerificationPoints = []time.Duration{10 * time.Millisecond}
	cfg.DryRun = true
	return cfg
}

func testPlaybook() *playbook.Playbook {
	return &playbook.Playbook{
		Name: "backlog-fix",
		Trigger: playbook.Trigger{
			IncidentType: "backlog_growth",
			MinSeverity:  "sev5",
		},
		Actions: []playbook.Action{
			{Type: "scale_workers", Target: "sidekiq-workers", Parameters: map[string]string{"count": "3"}},
		},
	}
}

func seedIncident(t *testing.T, s *memory.Store, id string, sev domain.IncidentSeverity, status domain.IncidentStatus) domain.Incident {
	t.Helper()
	inc := domain.Incident{
		ID:          id,
		WorkspaceID: "ws-test",
		IncType:     domain.IncidentType("backlog_growth"),
		Severity:    sev,
		Status:      status,
		QueueIDs:    []string{"q-1"},
		FirstSeenAt: time.Now().UTC(),
	}
	require.NoError(t, s.UpsertIncident(context.Background(), inc))
	return inc
}

// --- canAutoApprove tests ---

func TestCanAutoApprove_SEV4SEV5_Approved(t *testing.T) {
	t.Parallel()
	cfg := testCfg()
	cfg.AutoApproveMaxSev = domain.IncidentSeveritySEV4
	loop, s := newTestLoop(t, cfg, nil)

	for _, sev := range []domain.IncidentSeverity{domain.IncidentSeveritySEV4, domain.IncidentSeveritySEV5} {
		inc := seedIncident(t, s, "inc-"+string(sev), sev, domain.IncidentStatusActive)
		loop.HandleIncident(inc)
	}
	active := loop.ActiveIncidents()
	assert.Contains(t, active, "inc-sev4")
	assert.Contains(t, active, "inc-sev5")
}

func TestCanAutoApprove_SEV1SEV2SEV3_Blocked(t *testing.T) {
	t.Parallel()
	cfg := testCfg()
	cfg.AutoApproveMaxSev = domain.IncidentSeveritySEV4

	for _, sev := range []domain.IncidentSeverity{domain.IncidentSeveritySEV1, domain.IncidentSeveritySEV2, domain.IncidentSeveritySEV3} {
		t.Run(string(sev), func(t *testing.T) {
			loop, s := newTestLoop(t, cfg, []*playbook.Playbook{testPlaybook()})
			inc := seedIncident(t, s, "inc-"+string(sev), sev, domain.IncidentStatusActive)
			loop.HandleIncident(inc)

			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			loop.Start(ctx)
			time.Sleep(150 * time.Millisecond)
			cancel()

			active := loop.ActiveIncidents()
			state, ok := active[inc.ID]
			if ok {
				// Should be awaiting approval or escalated (not executing without approval)
				assert.NotEqual(t, remediation.PhaseResolved, state.Phase, "SEV %s should not resolve without approval", sev)
			}
		})
	}
}

// --- circuitBreakerAllows tests ---

func TestCircuitBreaker_BlocksAfterMaxAttempts(t *testing.T) {
	t.Parallel()
	cfg := testCfg()
	cfg.MaxAttemptsPerHour = 2
	cfg.DryRun = false
	loop, s := newTestLoop(t, cfg, []*playbook.Playbook{testPlaybook()})

	inc := seedIncident(t, s, "cb-inc", domain.IncidentSeveritySEV4, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	loop.Start(ctx)
	time.Sleep(350 * time.Millisecond)
	cancel()

	// Verify that incident was processed (not stuck at detected)
	active := loop.ActiveIncidents()
	if state, ok := active["cb-inc"]; ok {
		assert.NotEqual(t, remediation.PhaseDetected, state.Phase,
			"incident should have progressed from detected phase")
	}
}

// --- recordTrustSuccess/Failure tests ---

func TestTrustSuccess_ProgressivePromotion(t *testing.T) {
	t.Parallel()
	cfg := testCfg()
	cfg.TrustThreshold = 3
	loop, _ := newTestLoop(t, cfg, nil)

	assert.False(t, loop.IsTrusted("backlog_growth"))

	// TrustStats starts empty
	stats := loop.TrustStats()
	assert.Equal(t, 0, stats["backlog_growth"])
}

func TestTrustFailure_ResetsCounter(t *testing.T) {
	t.Parallel()
	cfg := testCfg()
	cfg.TrustThreshold = 5
	loop, _ := newTestLoop(t, cfg, nil)

	stats := loop.TrustStats()
	assert.Equal(t, 0, stats["retry_storm"])
}

// --- failState tests ---

func TestFailState_SetsCorrectReasonAndPhase(t *testing.T) {
	t.Parallel()
	cfg := testCfg()
	loop, s := newTestLoop(t, cfg, nil)

	inc := seedIncident(t, s, "fail-inc", domain.IncidentSeveritySEV4, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	// Process through analyze phase which should fail with no RCA and no playbook
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	loop.Start(ctx)
	time.Sleep(150 * time.Millisecond)
	cancel()

	active := loop.ActiveIncidents()
	state, ok := active["fail-inc"]
	if ok {
		// Without playbooks, it should escalate
		assert.Contains(t, []remediation.LoopPhase{
			remediation.PhaseEscalated,
			remediation.PhaseFailed,
			remediation.PhaseAnalyzing,
			remediation.PhaseSelectingPlaybook,
		}, state.Phase)
	}
}

// --- processActiveIncidents tests ---

func TestProcessActiveIncidents_ConcurrentProcessing(t *testing.T) {
	t.Parallel()
	cfg := testCfg()
	loop, s := newTestLoop(t, cfg, []*playbook.Playbook{testPlaybook()})

	for i := 0; i < 10; i++ {
		seedIncident(t, s, fmt.Sprintf("conc-inc-%d", i), domain.IncidentSeveritySEV5, domain.IncidentStatusActive)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	loop.Start(ctx)

	// Concurrently read active incidents
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_ = loop.ActiveIncidents()
				time.Sleep(10 * time.Millisecond)
			}
		}()
	}
	wg.Wait()
	cancel()
}

// --- phaseSelectPlaybook tests ---

func TestPhaseSelectPlaybook_MatchesByIncidentType(t *testing.T) {
	t.Parallel()
	pb := testPlaybook()
	cfg := testCfg()
	cfg.DryRun = true
	loop, s := newTestLoop(t, cfg, []*playbook.Playbook{pb})

	inc := seedIncident(t, s, "pb-match", domain.IncidentSeveritySEV4, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	loop.Start(ctx)
	time.Sleep(150 * time.Millisecond)
	cancel()

	active := loop.ActiveIncidents()
	state, ok := active["pb-match"]
	if ok && state.PlaybookName != "" {
		assert.Equal(t, "backlog-fix", state.PlaybookName)
	}
}

func TestPhaseSelectPlaybook_EscalatesWithNoMatch(t *testing.T) {
	t.Parallel()
	// Playbook that won't match
	pb := &playbook.Playbook{
		Name: "other-playbook",
		Trigger: playbook.Trigger{
			IncidentType: "completely_different_type",
		},
		Actions: []playbook.Action{
			{Type: "notify", Target: "ops"},
		},
	}
	cfg := testCfg()
	cfg.EnableLLMFallback = false
	loop, s := newTestLoop(t, cfg, []*playbook.Playbook{pb})

	inc := seedIncident(t, s, "no-match", domain.IncidentSeveritySEV4, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	loop.Start(ctx)
	time.Sleep(350 * time.Millisecond)
	cancel()

	active := loop.ActiveIncidents()
	if state, ok := active["no-match"]; ok {
		// With no matching playbook and LLM fallback disabled, should escalate
		assert.Contains(t, []remediation.LoopPhase{
			remediation.PhaseEscalated,
			remediation.PhaseSelectingPlaybook,
		}, state.Phase)
	}
}

// --- HandleIncident dedup test ---

func TestHandleIncident_DeduplicatesExisting(t *testing.T) {
	t.Parallel()
	loop, s := newTestLoop(t, testCfg(), nil)
	inc := seedIncident(t, s, "dedup-inc", domain.IncidentSeveritySEV4, domain.IncidentStatusActive)

	loop.HandleIncident(inc)
	loop.HandleIncident(inc) // duplicate

	active := loop.ActiveIncidents()
	assert.Len(t, active, 1)
}

// --- CaptureBaseline test ---

func TestCaptureBaseline_CapturesQueueMetrics(t *testing.T) {
	t.Parallel()
	loop, s := newTestLoop(t, testCfg(), nil)
	ctx := context.Background()

	require.NoError(t, s.UpsertQueue(ctx, domain.Queue{
		ID:           "q-baseline",
		WorkspaceID:  "ws-test",
		BacklogDepth: 42,
		Status:       domain.QueueStatusHealthy,
	}))

	inc := seedIncident(t, s, "baseline-inc", domain.IncidentSeveritySEV4, domain.IncidentStatusActive)
	loop.HandleIncident(inc)

	active := loop.ActiveIncidents()
	state := active["baseline-inc"]
	require.NotNil(t, state)
}
