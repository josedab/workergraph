// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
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
	PhaseDetected           LoopPhase = "detected"
	PhaseAnalyzing          LoopPhase = "analyzing"
	PhaseSelectingPlaybook  LoopPhase = "selecting_playbook"
	PhaseAwaitingApproval   LoopPhase = "awaiting_approval"
	PhaseExecuting          LoopPhase = "executing"
	PhaseVerifying          LoopPhase = "verifying"
	PhaseResolved           LoopPhase = "resolved"
	PhaseFailed             LoopPhase = "failed"
	PhaseEscalated          LoopPhase = "escalated"
)

// LoopConfig configures the autonomous resolution loop.
type LoopConfig struct {
	PollInterval        time.Duration
	VerificationDelay   time.Duration
	MaxRetries          int
	AutoApproveMaxSev   domain.IncidentSeverity // auto-approve up to this severity
	EnableLLMFallback   bool
	DryRun              bool
	VerificationPoints  []time.Duration // T+30s, T+60s, T+5m checks
	MaxAttemptsPerHour  int             // circuit breaker: max per incident type per hour
	TrustThreshold      int             // successes needed to auto-promote from dry-run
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
	IncidentID         string            `json:"incident_id"`
	Phase              LoopPhase         `json:"phase"`
	RCAResult          *rca.Analysis     `json:"rca_result,omitempty"`
	PlaybookName       string            `json:"playbook_name,omitempty"`
	PlanID             string            `json:"plan_id,omitempty"`
	Retries            int               `json:"retries"`
	StartedAt          time.Time         `json:"started_at"`
	UpdatedAt          time.Time         `json:"updated_at"`
	Error              string            `json:"error,omitempty"`
	VerificationStep   int               `json:"verification_step"`
	PreIncidentBaseline map[string]float64 `json:"pre_incident_baseline,omitempty"`
}

// ResolutionLoop is the autonomous incident resolution coordinator.
// Flow: detect → RCA → playbook select → approve → execute → verify → resolve
type ResolutionLoop struct {
	cfg        LoopConfig
	engine     *Engine
	rcaEngine  *rca.Engine
	playbooks  []*playbook.Playbook
	incidents  store.IncidentStore
	queues     store.QueueStore
	audit      store.AuditStore

	mu         sync.RWMutex
	active     map[string]*IncidentState // incidentID → state
	stopCh     chan struct{}

	// Circuit breaker: tracks attempts per incident type per hour
	cbMu           sync.Mutex
	cbAttempts     map[string][]time.Time // incidentType → attempt timestamps

	// Progressive trust: tracks consecutive successes for auto-promotion
	trustMu        sync.Mutex
	trustSuccesses map[string]int // incidentType → consecutive success count
}

// NewResolutionLoop creates a new resolution loop coordinator.
func NewResolutionLoop(
	cfg LoopConfig,
	engine *Engine,
	rcaEngine *rca.Engine,
	playbooks []*playbook.Playbook,
	incidents store.IncidentStore,
	queues store.QueueStore,
	audit store.AuditStore,
) *ResolutionLoop {
	return &ResolutionLoop{
		cfg:            cfg,
		engine:         engine,
		rcaEngine:      rcaEngine,
		playbooks:      playbooks,
		incidents:      incidents,
		queues:         queues,
		audit:          audit,
		active:         make(map[string]*IncidentState),
		stopCh:         make(chan struct{}),
		cbAttempts:     make(map[string][]time.Time),
		trustSuccesses: make(map[string]int),
	}
}

// Start begins the resolution loop in the background.
func (rl *ResolutionLoop) Start(ctx context.Context) {
	go rl.run(ctx)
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
	defer rl.mu.Unlock()
	if _, exists := rl.active[incident.ID]; exists {
		return
	}
	rl.active[incident.ID] = &IncidentState{
		IncidentID: incident.ID,
		Phase:      PhaseDetected,
		StartedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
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
			rl.scanForNewIncidents(ctx)
			rl.processActiveIncidents(ctx)
		}
	}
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
	defer rl.mu.Unlock()
	for _, inc := range incidents {
		if _, exists := rl.active[inc.ID]; !exists {
			rl.active[inc.ID] = &IncidentState{
				IncidentID: inc.ID,
				Phase:      PhaseDetected,
				StartedAt:  time.Now().UTC(),
				UpdatedAt:  time.Now().UTC(),
			}
		}
	}
}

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
		case PhaseAnalyzing:
			rl.phaseSelectPlaybook(ctx, state)
		case PhaseSelectingPlaybook:
			rl.phaseCheckApproval(ctx, state)
		case PhaseAwaitingApproval:
			rl.phaseCheckApproval(ctx, state)
		case PhaseExecuting:
			rl.phaseVerify(ctx, state)
		case PhaseVerifying:
			rl.phaseResolve(ctx, state)
		case PhaseResolved, PhaseFailed, PhaseEscalated:
			rl.cleanupState(state)
		}
	}
}

func (rl *ResolutionLoop) phaseAnalyze(ctx context.Context, state *IncidentState) {
	rl.updatePhase(state, PhaseAnalyzing)

	incident, err := rl.incidents.GetIncident(ctx, state.IncidentID)
	if err != nil {
		rl.failState(state, fmt.Sprintf("failed to get incident: %v", err))
		return
	}

	if rl.rcaEngine != nil {
		analysisCtx := rca.AnalysisContext{
			IncidentID:     incident.ID,
			IncidentType:   string(incident.IncType),
			Severity:       string(incident.Severity),
			AffectedQueues: incident.QueueIDs,
			FirstSeenAt:    incident.FirstSeenAt,
		}
		analysis, err := rl.rcaEngine.Analyze(ctx, analysisCtx)
		if err != nil {
			slog.Warn("resolution_loop: RCA failed, continuing with playbook match", "incident_id", state.IncidentID, "error", err)
		} else {
			state.RCAResult = analysis
		}
	}

	rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "rca_completed", "Resolution loop completed RCA analysis")
	rl.updatePhase(state, PhaseSelectingPlaybook)
}

func (rl *ResolutionLoop) phaseSelectPlaybook(ctx context.Context, state *IncidentState) {
	incident, err := rl.incidents.GetIncident(ctx, state.IncidentID)
	if err != nil {
		rl.failState(state, fmt.Sprintf("failed to get incident: %v", err))
		return
	}

	var matchedPlaybook *playbook.Playbook
	for _, pb := range rl.playbooks {
		if pb.Matches(incident) {
			matchedPlaybook = pb
			break
		}
	}

	if matchedPlaybook == nil {
		if rl.cfg.EnableLLMFallback && state.RCAResult != nil && len(state.RCAResult.Recommendations) > 0 {
			slog.Info("resolution_loop: no playbook matched, using RCA recommendations", "incident_id", state.IncidentID)
			rl.updatePhase(state, PhaseEscalated)
			rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "escalated", "No matching playbook; RCA recommendations available for manual review")
			return
		}
		rl.updatePhase(state, PhaseEscalated)
		rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "escalated", "No matching playbook found")
		return
	}

	state.PlaybookName = matchedPlaybook.Name

	// Determine if auto-approval is allowed based on severity
	if rl.canAutoApprove(incident.Severity) && !rl.cfg.DryRun {
		rl.updatePhase(state, PhaseExecuting)
		rl.executePlaybook(ctx, state, incident, matchedPlaybook)
	} else {
		rl.updatePhase(state, PhaseAwaitingApproval)
		rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "approval_requested",
			fmt.Sprintf("Playbook %q requires approval for severity %s", matchedPlaybook.Name, incident.Severity))
	}
}

func (rl *ResolutionLoop) phaseCheckApproval(ctx context.Context, state *IncidentState) {
	if state.PlanID != "" && rl.engine.ApprovalGate().IsApproved(state.PlanID) {
		incident, err := rl.incidents.GetIncident(ctx, state.IncidentID)
		if err != nil {
			rl.failState(state, fmt.Sprintf("failed to get incident: %v", err))
			return
		}

		var matchedPlaybook *playbook.Playbook
		for _, pb := range rl.playbooks {
			if pb.Name == state.PlaybookName {
				matchedPlaybook = pb
				break
			}
		}
		if matchedPlaybook == nil {
			rl.failState(state, "playbook no longer available")
			return
		}

		rl.updatePhase(state, PhaseExecuting)
		rl.executePlaybook(ctx, state, incident, matchedPlaybook)
	}
}

func (rl *ResolutionLoop) executePlaybook(ctx context.Context, state *IncidentState, incident domain.Incident, pb *playbook.Playbook) {
	// Circuit breaker check
	if !rl.circuitBreakerAllows(string(incident.IncType)) {
		rl.updatePhase(state, PhaseEscalated)
		rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "circuit_breaker_tripped",
			fmt.Sprintf("Max remediation attempts per hour reached for %s", incident.IncType))
		return
	}

	// Capture pre-incident baseline for verification comparison
	rl.CaptureBaseline(ctx, state, incident.QueueIDs)

	planID := fmt.Sprintf("plan-%s-%d", state.IncidentID, time.Now().UnixNano())
	state.PlanID = planID

	steps := make([]domain.RemediationStep, len(pb.Actions))
	for i, action := range pb.Actions {
		params := make(map[string]interface{}, len(action.Parameters))
		for k, v := range action.Parameters {
			params[k] = v
		}
		steps[i] = domain.RemediationStep{
			Step:       i + 1,
			Action:     action.Type,
			Target:     action.Target,
			Parameters: params,
		}
	}

	plan := domain.RemediationPlan{
		ID:          planID,
		WorkspaceID: incident.WorkspaceID,
		IncidentID:  incident.ID,
		RiskLevel:   severityToRisk(incident.Severity),
		Status:      "executing",
		Summary:     fmt.Sprintf("Auto-remediation for %s via playbook %q", incident.IncType, pb.Name),
		Steps:       steps,
	}

	results, err := rl.engine.ExecutePlan(ctx, plan, rl.cfg.DryRun)
	if err != nil {
		if state.Retries < rl.cfg.MaxRetries {
			state.Retries++
			rl.updatePhase(state, PhaseAwaitingApproval)
			return
		}
		rl.failState(state, fmt.Sprintf("execution failed after %d retries: %v", state.Retries, err))
		return
	}

	allSuccess := true
	for _, r := range results {
		if !r.Success {
			allSuccess = false
			break
		}
	}

	if allSuccess {
		rl.updatePhase(state, PhaseVerifying)
		rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "remediation_executed",
			fmt.Sprintf("Playbook %q executed successfully (%d steps)", pb.Name, len(results)))
	} else {
		if state.Retries < rl.cfg.MaxRetries {
			state.Retries++
			rl.updatePhase(state, PhaseExecuting)
		} else {
			rl.failState(state, "remediation steps failed")
		}
	}
}

func (rl *ResolutionLoop) phaseVerify(ctx context.Context, state *IncidentState) {
	// Multi-point verification: T+30s, T+60s, T+5m
	points := rl.cfg.VerificationPoints
	if len(points) == 0 {
		points = []time.Duration{rl.cfg.VerificationDelay}
	}

	// Determine which verification point we're at
	elapsed := time.Since(state.UpdatedAt)
	step := state.VerificationStep
	if step >= len(points) {
		// All verification points passed — resolve
		rl.updatePhase(state, PhaseResolved)
		return
	}

	if elapsed < points[step] {
		return // Not yet time for this verification point
	}

	incident, err := rl.incidents.GetIncident(ctx, state.IncidentID)
	if err != nil {
		rl.failState(state, fmt.Sprintf("verification failed: %v", err))
		return
	}

	if incident.Status == domain.IncidentStatusResolved {
		rl.mu.Lock()
		state.VerificationStep++
		rl.mu.Unlock()
		if state.VerificationStep >= len(points) {
			rl.updatePhase(state, PhaseResolved)
			rl.recordTrustSuccess(string(incident.IncType))
		}
		return
	}

	// Compare against pre-incident baselines
	resolved := true
	for _, qid := range incident.QueueIDs {
		q, err := rl.queues.GetQueue(ctx, qid)
		if err != nil {
			continue
		}
		if q.Status == domain.QueueStatusStalled || q.Status == domain.QueueStatusDegraded {
			resolved = false
			break
		}
		// Check if backlog has improved compared to baseline
		if state.PreIncidentBaseline != nil {
			if baseline, ok := state.PreIncidentBaseline[qid]; ok {
				if float64(q.BacklogDepth) > baseline*1.5 {
					resolved = false
					break
				}
			}
		}
	}

	if resolved {
		rl.mu.Lock()
		state.VerificationStep++
		rl.mu.Unlock()
		if state.VerificationStep >= len(points) {
			rl.updatePhase(state, PhaseResolved)
			rl.recordTrustSuccess(string(incident.IncType))
		}
	} else if state.Retries < rl.cfg.MaxRetries {
		state.Retries++
		rl.mu.Lock()
		state.VerificationStep = 0
		rl.mu.Unlock()
		rl.updatePhase(state, PhaseExecuting)
		slog.Info("resolution_loop: verification failed, retrying",
			"incident_id", state.IncidentID,
			"retry", state.Retries,
			"step", step,
		)
	} else {
		rl.updatePhase(state, PhaseEscalated)
		rl.recordTrustFailure(string(incident.IncType))
		rl.logAudit(ctx, "", state.IncidentID, "escalated", "Verification failed after max retries")
	}
}

func (rl *ResolutionLoop) phaseResolve(ctx context.Context, state *IncidentState) {
	incident, err := rl.incidents.GetIncident(ctx, state.IncidentID)
	if err != nil {
		return
	}

	incident.Status = domain.IncidentStatusResolved
	incident.ResolvedAt = time.Now().UTC()
	if err := rl.incidents.UpsertIncident(ctx, incident); err != nil {
		slog.Warn("resolution_loop: failed to resolve incident", "incident_id", state.IncidentID, "error", err)
	}

	rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "incident_resolved", "Autonomous resolution loop resolved incident")
	rl.updatePhase(state, PhaseResolved)
}

func (rl *ResolutionLoop) cleanupState(state *IncidentState) {
	if time.Since(state.UpdatedAt) > 10*time.Minute {
		rl.mu.Lock()
		delete(rl.active, state.IncidentID)
		rl.mu.Unlock()
	}
}

func (rl *ResolutionLoop) updatePhase(state *IncidentState, phase LoopPhase) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	state.Phase = phase
	state.UpdatedAt = time.Now().UTC()
}

func (rl *ResolutionLoop) failState(state *IncidentState, reason string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	state.Phase = PhaseFailed
	state.Error = reason
	state.UpdatedAt = time.Now().UTC()
	slog.Error("resolution_loop: incident resolution failed", "incident_id", state.IncidentID, "reason", reason)
}

func (rl *ResolutionLoop) canAutoApprove(severity domain.IncidentSeverity) bool {
	order := map[domain.IncidentSeverity]int{
		domain.IncidentSeveritySEV1: 1,
		domain.IncidentSeveritySEV2: 2,
		domain.IncidentSeveritySEV3: 3,
		domain.IncidentSeveritySEV4: 4,
		domain.IncidentSeveritySEV5: 5,
	}
	threshold := order[rl.cfg.AutoApproveMaxSev]
	if threshold == 0 {
		threshold = 4
	}
	return order[severity] >= threshold
}

func (rl *ResolutionLoop) logAudit(ctx context.Context, workspaceID, incidentID, action, details string) {
	if rl.audit == nil {
		return
	}
	rl.audit.AppendAuditEntry(ctx, domain.AuditEntry{
		ID:          fmt.Sprintf("rl-%s-%d", incidentID, time.Now().UnixNano()),
		WorkspaceID: workspaceID,
		Action:      action,
		Actor:       "resolution_loop",
		TargetType:  "incident",
		TargetID:    incidentID,
		Detail:      map[string]interface{}{"details": details},
		CreatedAt:   time.Now().UTC(),
	})
}

func severityToRisk(sev domain.IncidentSeverity) domain.RiskLevel {
	switch sev {
	case domain.IncidentSeveritySEV1:
		return domain.RiskLevelCritical
	case domain.IncidentSeveritySEV2:
		return domain.RiskLevelHigh
	case domain.IncidentSeveritySEV3:
		return domain.RiskLevelMedium
	default:
		return domain.RiskLevelLow
	}
}

// circuitBreakerAllows checks if the circuit breaker allows another attempt
// for this incident type within the hour window.
func (rl *ResolutionLoop) circuitBreakerAllows(incidentType string) bool {
	rl.cbMu.Lock()
	defer rl.cbMu.Unlock()

	maxAttempts := rl.cfg.MaxAttemptsPerHour
	if maxAttempts <= 0 {
		maxAttempts = 3
	}

	now := time.Now()
	cutoff := now.Add(-1 * time.Hour)

	// Prune old entries
	var recent []time.Time
	for _, t := range rl.cbAttempts[incidentType] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	rl.cbAttempts[incidentType] = recent

	if len(recent) >= maxAttempts {
		slog.Warn("resolution_loop: circuit breaker tripped",
			"incident_type", incidentType,
			"attempts", len(recent),
			"max", maxAttempts,
		)
		return false
	}

	rl.cbAttempts[incidentType] = append(rl.cbAttempts[incidentType], now)
	return true
}

// recordTrustSuccess records a successful remediation for the trust model.
func (rl *ResolutionLoop) recordTrustSuccess(incidentType string) {
	rl.trustMu.Lock()
	defer rl.trustMu.Unlock()
	rl.trustSuccesses[incidentType]++
	count := rl.trustSuccesses[incidentType]
	if rl.cfg.TrustThreshold > 0 && count >= rl.cfg.TrustThreshold {
		slog.Info("resolution_loop: trust threshold reached, auto-promotion eligible",
			"incident_type", incidentType,
			"successes", count,
		)
	}
}

// recordTrustFailure resets the trust counter for an incident type.
func (rl *ResolutionLoop) recordTrustFailure(incidentType string) {
	rl.trustMu.Lock()
	defer rl.trustMu.Unlock()
	rl.trustSuccesses[incidentType] = 0
}

// IsTrusted returns true if the incident type has exceeded the trust threshold.
func (rl *ResolutionLoop) IsTrusted(incidentType string) bool {
	rl.trustMu.Lock()
	defer rl.trustMu.Unlock()
	if rl.cfg.TrustThreshold <= 0 {
		return false
	}
	return rl.trustSuccesses[incidentType] >= rl.cfg.TrustThreshold
}

// TrustStats returns the progressive trust model statistics.
func (rl *ResolutionLoop) TrustStats() map[string]int {
	rl.trustMu.Lock()
	defer rl.trustMu.Unlock()
	result := make(map[string]int, len(rl.trustSuccesses))
	for k, v := range rl.trustSuccesses {
		result[k] = v
	}
	return result
}

// CaptureBaseline captures pre-incident queue metrics for later comparison.
func (rl *ResolutionLoop) CaptureBaseline(ctx context.Context, state *IncidentState, queueIDs []string) {
	baseline := make(map[string]float64, len(queueIDs))
	for _, qid := range queueIDs {
		q, err := rl.queues.GetQueue(ctx, qid)
		if err != nil {
			continue
		}
		baseline[qid] = float64(q.BacklogDepth)
	}
	rl.mu.Lock()
	state.PreIncidentBaseline = baseline
	rl.mu.Unlock()
}
