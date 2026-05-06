// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/playbook"
	"github.com/workergraph/workergraph/internal/rca"
)

// phaseAnalyze runs root-cause analysis for a newly detected incident and
// advances it to PhaseSelectingPlaybook. RCA failures are non-fatal: the
// loop continues on to playbook matching without an analysis result.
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
			rl.mutateState(state, func(s *IncidentState) { s.RCAResult = analysis })
		}
	}

	rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "rca_completed", "Resolution loop completed RCA analysis")
	rl.updatePhase(state, PhaseSelectingPlaybook)
}

// phaseSelectPlaybook matches the incident against the configured playbooks
// and either begins execution (if auto-approved) or requests approval.
// Incidents with no matching playbook are escalated for manual review.
func (rl *ResolutionLoop) phaseSelectPlaybook(ctx context.Context, state *IncidentState) {
	incident, err := rl.incidents.GetIncident(ctx, state.IncidentID)
	if err != nil {
		rl.failState(state, fmt.Sprintf("failed to get incident: %v", err))
		return
	}

	rcaResult := rl.stateSnapshot(state).RCAResult

	matchedPlaybook := rl.matchPlaybook(incident)
	if matchedPlaybook == nil {
		if rl.cfg.EnableLLMFallback && rcaResult != nil && len(rcaResult.Recommendations) > 0 {
			slog.Info("resolution_loop: no playbook matched, using RCA recommendations", "incident_id", state.IncidentID)
			rl.updatePhase(state, PhaseEscalated)
			rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "escalated", "No matching playbook; RCA recommendations available for manual review")
			return
		}
		rl.updatePhase(state, PhaseEscalated)
		rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "escalated", "No matching playbook found")
		return
	}

	rl.mutateState(state, func(s *IncidentState) { s.PlaybookName = matchedPlaybook.Name })

	// Determine if auto-approval is allowed based on severity
	if rl.canAutoApprove(incident.Severity) && !rl.cfg.DryRun {
		rl.updatePhase(state, PhaseExecuting)
		rl.executePlaybook(ctx, state, incident, matchedPlaybook)
	} else {
		rl.requestManualApproval(ctx, state, incident, matchedPlaybook)
	}
}

// requestManualApproval assigns a plan ID to the incident and registers it
// with the remediation engine's approval gate, so it appears in
// ApprovalGate.ListPending() for an operator to review and approve via the
// API. Without this, an incident routed to PhaseAwaitingApproval would have
// no corresponding request for a human to act on.
func (rl *ResolutionLoop) requestManualApproval(ctx context.Context, state *IncidentState, incident domain.Incident, pb *playbook.Playbook) {
	planID := fmt.Sprintf("plan-%s-%d", state.IncidentID, time.Now().UnixNano())
	rl.mutateState(state, func(s *IncidentState) { s.PlanID = planID })

	rl.engine.ApprovalGate().RequestApproval(planID, Action{
		Type:   "execute_playbook",
		Target: pb.Name,
		Parameters: map[string]interface{}{
			"incident_id":   incident.ID,
			"incident_type": string(incident.IncType),
		},
	}, string(incident.Severity))

	rl.updatePhase(state, PhaseAwaitingApproval)
	rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "approval_requested",
		fmt.Sprintf("Playbook %q requires approval for severity %s (plan %s)", pb.Name, incident.Severity, planID))
}

// matchPlaybook returns the first configured playbook whose trigger matches
// the incident, or nil if none match.
func (rl *ResolutionLoop) matchPlaybook(incident domain.Incident) *playbook.Playbook {
	for _, pb := range rl.playbooks.List() {
		if pb.Matches(incident) {
			return pb
		}
	}
	return nil
}

// findPlaybookByName returns the configured playbook with the given name,
// or nil if it is no longer available.
func (rl *ResolutionLoop) findPlaybookByName(name string) *playbook.Playbook {
	for _, pb := range rl.playbooks.List() {
		if pb.Name == name {
			return pb
		}
	}
	return nil
}

// phaseCheckApproval polls for an approved remediation plan and, once
// approved, begins execution. It is a no-op until the plan is approved.
func (rl *ResolutionLoop) phaseCheckApproval(ctx context.Context, state *IncidentState) {
	planID := rl.stateSnapshot(state).PlanID
	if planID == "" || !rl.engine.ApprovalGate().IsApproved(planID) {
		return
	}
	rl.updatePhase(state, PhaseExecuting)
	rl.resumeExecution(ctx, state)
}

// resumeExecution re-fetches the incident and its matched playbook and
// re-runs executePlaybook. It is used both after an approval is granted and
// when a prior attempt left the incident parked at PhaseExecuting pending a
// retry (see retryOrFail).
func (rl *ResolutionLoop) resumeExecution(ctx context.Context, state *IncidentState) {
	incident, err := rl.incidents.GetIncident(ctx, state.IncidentID)
	if err != nil {
		rl.failState(state, fmt.Sprintf("failed to get incident: %v", err))
		return
	}

	playbookName := rl.stateSnapshot(state).PlaybookName
	matchedPlaybook := rl.findPlaybookByName(playbookName)
	if matchedPlaybook == nil {
		rl.failState(state, "playbook no longer available")
		return
	}

	rl.executePlaybook(ctx, state, incident, matchedPlaybook)
}

// executePlaybook builds a remediation plan from the playbook's actions and
// runs it through the remediation engine, respecting the circuit breaker
// and retry policy.
func (rl *ResolutionLoop) executePlaybook(ctx context.Context, state *IncidentState, incident domain.Incident, pb *playbook.Playbook) {
	if !rl.circuitBreakerAllows(string(incident.IncType)) {
		rl.updatePhase(state, PhaseEscalated)
		rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "circuit_breaker_tripped",
			fmt.Sprintf("Max remediation attempts per hour reached for %s", incident.IncType))
		return
	}

	// Capture pre-incident baseline for verification comparison
	rl.CaptureBaseline(ctx, state, incident.QueueIDs)

	// Reuse the plan ID assigned by requestManualApproval, if any, so the
	// engine's own approval check (for high-risk plans) sees the same plan
	// that was approved rather than minting a fresh, unapproved one.
	planID := rl.ensurePlanID(state)

	plan := domain.RemediationPlan{
		ID:          planID,
		WorkspaceID: incident.WorkspaceID,
		IncidentID:  incident.ID,
		RiskLevel:   severityToRisk(incident.Severity),
		Status:      "executing",
		Summary:     fmt.Sprintf("Auto-remediation for %s via playbook %q", incident.IncType, pb.Name),
		Steps:       remediationStepsFromPlaybook(pb),
	}

	results, err := rl.engine.ExecutePlan(ctx, plan, rl.cfg.DryRun)
	if err != nil {
		retries := rl.stateSnapshot(state).Retries
		rl.retryOrFail(state, fmt.Sprintf("execution failed after %d retries: %v", retries, err), PhaseAwaitingApproval)
		return
	}

	if allStepsSucceeded(results) {
		rl.updatePhase(state, PhaseVerifying)
		rl.logAudit(ctx, incident.WorkspaceID, state.IncidentID, "remediation_executed",
			fmt.Sprintf("Playbook %q executed successfully (%d steps)", pb.Name, len(results)))
		return
	}

	rl.retryOrFail(state, "remediation steps failed", PhaseExecuting)
}

// ensurePlanID returns state's plan ID, assigning a fresh one under lock if
// none has been set yet.
func (rl *ResolutionLoop) ensurePlanID(state *IncidentState) string {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if state.PlanID == "" {
		state.PlanID = fmt.Sprintf("plan-%s-%d", state.IncidentID, time.Now().UnixNano())
	}
	return state.PlanID
}

// remediationStepsFromPlaybook converts a playbook's actions into
// remediation plan steps, deep-copying each action's parameters.
func remediationStepsFromPlaybook(pb *playbook.Playbook) []domain.RemediationStep {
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
	return steps
}

// allStepsSucceeded reports whether every remediation step result succeeded.
func allStepsSucceeded(results []Result) bool {
	for _, r := range results {
		if !r.Success {
			return false
		}
	}
	return true
}

// retryOrFail retries the current attempt (returning to retryPhase) while
// under the configured retry budget, or permanently fails the incident.
func (rl *ResolutionLoop) retryOrFail(state *IncidentState, reason string, retryPhase LoopPhase) {
	rl.mu.Lock()
	canRetry := state.Retries < rl.cfg.MaxRetries
	if canRetry {
		state.Retries++
	}
	rl.mu.Unlock()

	if canRetry {
		rl.updatePhase(state, retryPhase)
		return
	}
	rl.failState(state, reason)
}

// phaseVerify checks the outcome of a remediation at each configured
// verification point (e.g. T+30s, T+60s, T+5m), comparing current queue
// health against the pre-incident baseline. It retries execution on
// regression and escalates once retries are exhausted.
func (rl *ResolutionLoop) phaseVerify(ctx context.Context, state *IncidentState) {
	points := rl.verificationPoints()

	snap := rl.stateSnapshot(state)
	step := snap.VerificationStep
	if step >= len(points) {
		rl.updatePhase(state, PhaseResolved)
		return
	}
	if time.Since(snap.UpdatedAt) < points[step] {
		return // Not yet time for this verification point
	}

	incident, err := rl.incidents.GetIncident(ctx, state.IncidentID)
	if err != nil {
		rl.failState(state, fmt.Sprintf("verification failed: %v", err))
		return
	}

	resolved := incident.Status == domain.IncidentStatusResolved || rl.queuesHealthy(ctx, incident, state)
	rl.applyVerificationOutcome(ctx, state, incident, resolved, step)
}

// queuesHealthy reports whether all of the incident's queues are healthy
// and, when a pre-incident baseline was captured, that backlog depth has
// not regressed beyond 1.5x the baseline.
func (rl *ResolutionLoop) queuesHealthy(ctx context.Context, incident domain.Incident, state *IncidentState) bool {
	baseline := rl.stateSnapshot(state).PreIncidentBaseline
	for _, qid := range incident.QueueIDs {
		q, err := rl.queues.GetQueue(ctx, qid)
		if err != nil {
			continue
		}
		if q.Status == domain.QueueStatusStalled || q.Status == domain.QueueStatusDegraded {
			return false
		}
		if base, ok := baseline[qid]; ok {
			if float64(q.BacklogDepth) > base*1.5 {
				return false
			}
		}
	}
	return true
}

// applyVerificationOutcome advances, retries, or escalates an incident
// based on the result of a single verification check. Once every
// verification point has passed it delegates to phaseResolve, which is
// responsible for persisting the resolved status back to the incident
// store (this handler only tracks in-memory loop state).
func (rl *ResolutionLoop) applyVerificationOutcome(ctx context.Context, state *IncidentState, incident domain.Incident, resolved bool, step int) {
	if resolved {
		rl.mu.Lock()
		state.VerificationStep++
		done := state.VerificationStep >= len(rl.verificationPoints())
		rl.mu.Unlock()
		if done {
			rl.phaseResolve(ctx, state)
			rl.recordTrustSuccess(string(incident.IncType))
		}
		return
	}

	rl.mu.Lock()
	canRetry := state.Retries < rl.cfg.MaxRetries
	if canRetry {
		state.Retries++
		state.VerificationStep = 0
	}
	retries := state.Retries
	rl.mu.Unlock()

	if canRetry {
		rl.updatePhase(state, PhaseExecuting)
		slog.Info("resolution_loop: verification failed, retrying",
			"incident_id", state.IncidentID,
			"retry", retries,
			"step", step,
		)
		return
	}

	rl.updatePhase(state, PhaseEscalated)
	rl.recordTrustFailure(string(incident.IncType))
	rl.logAudit(ctx, "", state.IncidentID, "escalated", "Verification failed after max retries")
}

// verificationPoints returns the configured verification checkpoints,
// falling back to a single check at VerificationDelay.
func (rl *ResolutionLoop) verificationPoints() []time.Duration {
	if len(rl.cfg.VerificationPoints) == 0 {
		return []time.Duration{rl.cfg.VerificationDelay}
	}
	return rl.cfg.VerificationPoints
}

// phaseResolve marks the underlying incident as resolved once all
// verification checks have passed.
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

// cleanupState removes terminal incident states that have been idle for
// more than 10 minutes, bounding memory growth of the active incident map.
func (rl *ResolutionLoop) cleanupState(state *IncidentState) {
	rl.mu.Lock()
	removed := time.Since(state.UpdatedAt) > 10*time.Minute
	if removed {
		delete(rl.active, state.IncidentID)
	}
	rl.mu.Unlock()
	if removed {
		rl.deletePersistedState(state.IncidentID)
	}
}

// updatePhase transitions state to phase and refreshes its update timestamp.
func (rl *ResolutionLoop) updatePhase(state *IncidentState, phase LoopPhase) {
	rl.mu.Lock()
	state.Phase = phase
	state.UpdatedAt = time.Now().UTC()
	snapshot := *state
	rl.mu.Unlock()
	rl.persistState(snapshot)
}

// failState marks an incident as permanently failed with reason.
func (rl *ResolutionLoop) failState(state *IncidentState, reason string) {
	rl.mu.Lock()
	state.Phase = PhaseFailed
	state.Error = reason
	state.UpdatedAt = time.Now().UTC()
	snapshot := *state
	rl.mu.Unlock()
	slog.Error("resolution_loop: incident resolution failed", "incident_id", state.IncidentID, "reason", reason)
	rl.persistState(snapshot)
}

// stateSnapshot returns a lock-protected copy of state, safe to inspect
// without racing the loop goroutine's own mutations or ActiveIncidents().
func (rl *ResolutionLoop) stateSnapshot(state *IncidentState) IncidentState {
	rl.mu.RLock()
	defer rl.mu.RUnlock()
	return *state
}

// mutateState applies fn to state while holding the loop's lock, then
// persists the result if a state store is configured. All direct field
// writes to a shared *IncidentState must go through this helper (or
// updatePhase/failState, which manage their own locking) so that concurrent
// readers such as ActiveIncidents never observe a torn write.
func (rl *ResolutionLoop) mutateState(state *IncidentState, fn func(*IncidentState)) {
	rl.mu.Lock()
	fn(state)
	snapshot := *state
	rl.mu.Unlock()
	rl.persistState(snapshot)
}

// canAutoApprove reports whether incidents of the given severity may skip
// human approval, based on the configured AutoApproveMaxSev threshold.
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

// logAudit appends an audit entry for a resolution loop action, if an audit
// store is configured.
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
