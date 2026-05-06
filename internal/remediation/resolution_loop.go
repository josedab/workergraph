// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package remediation implements automated queue remediation, including the
// ResolutionLoop: an autonomous coordinator that walks each active incident
// through detection, root-cause analysis, playbook selection, approval,
// execution, and verification until it is resolved or escalated to a human.
package remediation

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/playbook"
	"github.com/workergraph/workergraph/internal/rca"
	"github.com/workergraph/workergraph/internal/store"
)

// LoopPhase represents the current phase of an incident resolution cycle.
type LoopPhase string

const (
	PhaseDetected          LoopPhase = "detected"
	PhaseAnalyzing         LoopPhase = "analyzing"
	PhaseSelectingPlaybook LoopPhase = "selecting_playbook"
	PhaseAwaitingApproval  LoopPhase = "awaiting_approval"
	PhaseExecuting         LoopPhase = "executing"
	PhaseVerifying         LoopPhase = "verifying"
	PhaseResolved          LoopPhase = "resolved"
	PhaseFailed            LoopPhase = "failed"
	PhaseEscalated         LoopPhase = "escalated"
)

// LoopConfig configures the autonomous resolution loop.
type LoopConfig struct {
	PollInterval       time.Duration
	VerificationDelay  time.Duration
	MaxRetries         int
	AutoApproveMaxSev  domain.IncidentSeverity // auto-approve up to this severity
	EnableLLMFallback  bool
	DryRun             bool
	VerificationPoints []time.Duration // T+30s, T+60s, T+5m checks
	MaxAttemptsPerHour int             // circuit breaker: max per incident type per hour
	TrustThreshold     int             // successes needed to auto-promote from dry-run
}

// DefaultLoopConfig returns production defaults.
func DefaultLoopConfig() LoopConfig {
	return LoopConfig{
		PollInterval:       30 * time.Second,
		VerificationDelay:  60 * time.Second,
		MaxRetries:         3,
		AutoApproveMaxSev:  domain.IncidentSeveritySEV4,
		EnableLLMFallback:  true,
		DryRun:             false,
		VerificationPoints: []time.Duration{30 * time.Second, 60 * time.Second, 5 * time.Minute},
		MaxAttemptsPerHour: 3,
		TrustThreshold:     5,
	}
}

// IncidentState tracks the resolution state for a single incident.
type IncidentState struct {
	IncidentID          string             `json:"incident_id"`
	Phase               LoopPhase          `json:"phase"`
	RCAResult           *rca.Analysis      `json:"rca_result,omitempty"`
	PlaybookName        string             `json:"playbook_name,omitempty"`
	PlanID              string             `json:"plan_id,omitempty"`
	Retries             int                `json:"retries"`
	StartedAt           time.Time          `json:"started_at"`
	UpdatedAt           time.Time          `json:"updated_at"`
	Error               string             `json:"error,omitempty"`
	VerificationStep    int                `json:"verification_step"`
	PreIncidentBaseline map[string]float64 `json:"pre_incident_baseline,omitempty"`
}

// PlaybookProvider supplies the set of playbooks a resolution loop matches
// incidents against. Implementations may return a live, mutable view (for
// example, playbook.Engine.List, so playbooks registered at runtime via the
// API take effect immediately) rather than a snapshot fixed at construction.
type PlaybookProvider interface {
	List() []*playbook.Playbook
}

// StaticPlaybooks wraps a fixed slice of playbooks as a PlaybookProvider.
// It is intended for tests and simple deployments that don't need playbooks
// to change at runtime.
func StaticPlaybooks(pbs []*playbook.Playbook) PlaybookProvider {
	return staticPlaybookList(pbs)
}

type staticPlaybookList []*playbook.Playbook

func (s staticPlaybookList) List() []*playbook.Playbook { return s }

// ResolutionLoop is the autonomous incident resolution coordinator.
// Flow: detect → RCA → playbook select → approve → execute → verify → resolve
type ResolutionLoop struct {
	cfg       LoopConfig
	engine    *Engine
	rcaEngine *rca.Engine
	playbooks PlaybookProvider
	incidents store.IncidentStore
	queues    store.QueueStore
	audit     store.AuditStore

	mu     sync.RWMutex
	active map[string]*IncidentState // incidentID → state
	stopCh chan struct{}

	breaker *remediationCircuitBreaker
	trust   *progressiveTrust

	// stateStore, if set via SetStateStore, persists active incident state
	// so it survives a process restart. Optional: when nil, the loop is
	// in-memory-only (any incident still active in the incident store is
	// still picked up again on the next scan, but from PhaseDetected,
	// losing its retry count, plan ID, and RCA context).
	stateStore store.ResolutionStateStore
}

// SetStateStore wires a store.ResolutionStateStore into the loop so its
// active incident states are persisted on every change and can be restored
// with LoadPersistedState after a restart. Must be called before Start/Run
// (and before LoadPersistedState) to take effect for incidents processed
// from that point on.
func (rl *ResolutionLoop) SetStateStore(s store.ResolutionStateStore) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.stateStore = s
}

// LoadPersistedState restores previously in-flight incident states from the
// configured StateStore (if any) into memory, so incidents don't lose their
// phase, retry count, plan ID, or RCA context across a process restart.
// It is a no-op if no state store has been configured. Call it once before
// Start/Run begins processing.
func (rl *ResolutionLoop) LoadPersistedState(ctx context.Context) error {
	rl.mu.RLock()
	s := rl.stateStore
	rl.mu.RUnlock()
	if s == nil {
		return nil
	}

	records, err := s.ListResolutionStates(ctx)
	if err != nil {
		return fmt.Errorf("load persisted resolution states: %w", err)
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()
	restored := 0
	for _, record := range records {
		var state IncidentState
		if err := json.Unmarshal(record.Payload, &state); err != nil {
			slog.Warn("resolution_loop: failed to unmarshal persisted state, skipping", "incident_id", record.IncidentID, "error", err)
			continue
		}
		rl.active[state.IncidentID] = &state
		restored++
	}
	if restored > 0 {
		slog.Info("resolution_loop: restored persisted incident states", "count", restored)
	}
	return nil
}

// persistState writes state to the configured StateStore, if any. Errors
// are logged rather than propagated: persistence is a durability nice-to-have
// on top of the in-memory loop, not a correctness requirement for a single
// process's own operation.
func (rl *ResolutionLoop) persistState(state IncidentState) {
	rl.mu.RLock()
	s := rl.stateStore
	rl.mu.RUnlock()
	if s == nil {
		return
	}
	payload, err := json.Marshal(state)
	if err != nil {
		slog.Warn("resolution_loop: failed to marshal incident state for persistence", "incident_id", state.IncidentID, "error", err)
		return
	}
	if err := s.UpsertResolutionState(context.Background(), store.ResolutionStateRecord{
		IncidentID: state.IncidentID,
		Payload:    payload,
		UpdatedAt:  state.UpdatedAt,
	}); err != nil {
		slog.Warn("resolution_loop: failed to persist incident state", "incident_id", state.IncidentID, "error", err)
	}
}

// deletePersistedState removes incidentID's persisted state, if a state
// store is configured. Errors are logged rather than propagated (see
// persistState).
func (rl *ResolutionLoop) deletePersistedState(incidentID string) {
	rl.mu.RLock()
	s := rl.stateStore
	rl.mu.RUnlock()
	if s == nil {
		return
	}
	if err := s.DeleteResolutionState(context.Background(), incidentID); err != nil {
		slog.Warn("resolution_loop: failed to delete persisted incident state", "incident_id", incidentID, "error", err)
	}
}

// NewResolutionLoop creates a new resolution loop coordinator. playbooks may
// be nil, in which case no playbook ever matches and incidents are escalated
// for manual review.
func NewResolutionLoop(
	cfg LoopConfig,
	engine *Engine,
	rcaEngine *rca.Engine,
	playbooks PlaybookProvider,
	incidents store.IncidentStore,
	queues store.QueueStore,
	audit store.AuditStore,
) *ResolutionLoop {
	if playbooks == nil {
		playbooks = StaticPlaybooks(nil)
	}
	return &ResolutionLoop{
		cfg:       cfg,
		engine:    engine,
		rcaEngine: rcaEngine,
		playbooks: playbooks,
		incidents: incidents,
		queues:    queues,
		audit:     audit,
		active:    make(map[string]*IncidentState),
		stopCh:    make(chan struct{}),
		breaker:   newRemediationCircuitBreaker(cfg.MaxAttemptsPerHour),
		trust:     newProgressiveTrust(cfg.TrustThreshold),
	}
}

// Start begins the resolution loop in the background.
func (rl *ResolutionLoop) Start(ctx context.Context) {
	go rl.run(ctx)
}

// Run blocks, polling and advancing incidents until ctx is cancelled or Stop
// is called. It follows the same Run(ctx) error convention used by the other
// long-running engines in this codebase (detect.Engine, metrics.Recorder,
// slo.Computer), making it a drop-in fit for an errgroup.Go call.
func (rl *ResolutionLoop) Run(ctx context.Context) error {
	rl.run(ctx)
	return nil
}

// Stop halts the resolution loop.
func (rl *ResolutionLoop) Stop() {
	close(rl.stopCh)
}

// ActiveIncidents returns the current resolution states.
func (rl *ResolutionLoop) ActiveIncidents() map[string]*IncidentState {
	rl.mu.RLock()
	defer rl.mu.RUnlock()
	result := make(map[string]*IncidentState, len(rl.active))
	for k, v := range rl.active {
		copied := *v
		result[k] = &copied
	}
	return result
}

// HandleIncident manually enqueues an incident for resolution.
func (rl *ResolutionLoop) HandleIncident(incident domain.Incident) {
	rl.mu.Lock()
	if _, exists := rl.active[incident.ID]; exists {
		rl.mu.Unlock()
		return
	}
	state := &IncidentState{
		IncidentID: incident.ID,
		Phase:      PhaseDetected,
		StartedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	rl.active[incident.ID] = state
	snapshot := *state
	rl.mu.Unlock()
	rl.persistState(snapshot)
}

func (rl *ResolutionLoop) run(ctx context.Context) {
	ticker := time.NewTicker(rl.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-rl.stopCh:
			return
		case <-ticker.C:
			rl.ProcessOnce(ctx)
		}
	}
}

// ProcessOnce runs a single scan-and-process iteration: it picks up any new
// active incidents from the store and advances every tracked incident by
// one phase step. It is exported so tests (and callers embedding the loop
// in their own scheduler) can drive the loop deterministically instead of
// relying on the internal ticker.
func (rl *ResolutionLoop) ProcessOnce(ctx context.Context) {
	rl.scanForNewIncidents(ctx)
	rl.processActiveIncidents(ctx)
}

func (rl *ResolutionLoop) scanForNewIncidents(ctx context.Context) {
	incidents, err := rl.incidents.ListIncidents(ctx, domain.IncidentFilters{
		Status: domain.IncidentStatusActive,
	})
	if err != nil {
		slog.Warn("resolution_loop: failed to list incidents", "error", err)
		return
	}

	rl.mu.Lock()
	var newStates []IncidentState
	for _, inc := range incidents {
		if _, exists := rl.active[inc.ID]; !exists {
			state := &IncidentState{
				IncidentID: inc.ID,
				Phase:      PhaseDetected,
				StartedAt:  time.Now().UTC(),
				UpdatedAt:  time.Now().UTC(),
			}
			rl.active[inc.ID] = state
			newStates = append(newStates, *state)
		}
	}
	rl.mu.Unlock()

	for _, state := range newStates {
		rl.persistState(state)
	}
}

// processActiveIncidents advances each tracked incident by exactly one
// phase step, dispatching to the handler for its current phase.
//
// Each handler owns the transition to its own successor phase (some, like
// phaseAnalyze, resolve fully synchronously in one call), so the mapping
// below must mirror the phase progression:
//
//	detected -> selecting_playbook -> awaiting_approval -> executing -> verifying -> resolved
//
// PhaseExecuting is only observed here when a prior attempt requested a
// retry (see retryOrFail / phaseVerify); the initial execution happens
// synchronously from within phaseSelectPlaybook or phaseCheckApproval.
func (rl *ResolutionLoop) processActiveIncidents(ctx context.Context) {
	rl.mu.RLock()
	ids := make([]string, 0, len(rl.active))
	for id := range rl.active {
		ids = append(ids, id)
	}
	rl.mu.RUnlock()

	for _, id := range ids {
		rl.mu.RLock()
		state := rl.active[id]
		rl.mu.RUnlock()
		if state == nil {
			continue
		}

		switch state.Phase {
		case PhaseDetected:
			rl.phaseAnalyze(ctx, state)
		case PhaseSelectingPlaybook:
			rl.phaseSelectPlaybook(ctx, state)
		case PhaseAwaitingApproval:
			rl.phaseCheckApproval(ctx, state)
		case PhaseExecuting:
			rl.resumeExecution(ctx, state)
		case PhaseVerifying:
			rl.phaseVerify(ctx, state)
		case PhaseResolved, PhaseFailed, PhaseEscalated:
			rl.cleanupState(state)
		}
	}
}
