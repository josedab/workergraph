// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// PlanRemediation handles POST /v1/remediations/plan. It creates a new
// remediation plan with ordered steps, rollback instructions, and audit entry.
func (h *Handler) PlanRemediation(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req remediationPlanRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.IncidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if len(req.RequestedActions) == 0 {
		writeError(w, http.StatusBadRequest, "requested_actions is required")
		return
	}
	for _, action := range req.RequestedActions {
		if err := validateActionParams(action.Type, action.Parameters); err != nil {
			writeError(w, http.StatusBadRequest, "invalid action parameters")
			return
		}
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	incident, err := h.incidents.GetIncident(ctx, req.IncidentID)
	if err != nil {
		h.writeStoreError(w, err, "incident not found")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && incident.WorkspaceID != wsID {
		writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
		return
	}

	steps, rollback := remediationStepsAndRollback(req.RequestedActions)
	plan := domain.RemediationPlan{
		ID:                newID("plan"),
		WorkspaceID:       incident.WorkspaceID,
		IncidentID:        req.IncidentID,
		RiskLevel:         domain.RiskLevelMedium,
		Status:            "approval_required",
		Summary:           fmt.Sprintf("Execute %d requested remediation action(s) for incident %s.", len(req.RequestedActions), req.IncidentID),
		RequiredApprovals: []string{"operator", "queue_owner"},
		Steps:             steps,
		Rollback:          rollback,
		Evidence:          evidenceFromIncident(incident),
		CreatedBy:         "api",
		CreatedAt:         time.Now().UTC(),
	}
	if err := h.remediations.UpsertRemediationPlan(ctx, plan); err != nil {
		h.writeStoreError(w, err, "failed to create remediation plan")
		return
	}
	if h.audit != nil {
		if err := h.audit.AppendAuditEntry(ctx, domain.AuditEntry{ID: newID("audit"), WorkspaceID: incident.WorkspaceID, Action: "remediation_plan_created", Actor: "api", TargetType: "remediation_plan", TargetID: plan.ID, Detail: map[string]interface{}{"incident_id": req.IncidentID, "status": plan.Status}, CreatedAt: time.Now().UTC()}); err != nil {
			slog.Error("failed to write audit entry", "action", "remediation_plan_created", "error", err)
		}
	}
	writeJSON(w, http.StatusCreated, plan)
}

// evidenceFromIncident extracts remediation-plan evidence strings from an
// incident's findings (each finding's non-empty summary followed by its
// evidence refs, in finding order), falling back to a generic placeholder
// when the incident has no findings to cite.
func evidenceFromIncident(incident domain.Incident) []string {
	evidence := make([]string, 0)
	for _, finding := range incident.Findings {
		if finding.Summary != "" {
			evidence = append(evidence, finding.Summary)
		}
		evidence = append(evidence, finding.EvidenceRefs...)
	}
	if len(evidence) == 0 {
		evidence = []string{"requested actions captured from API request"}
	}
	return evidence
}

// remediationStepsAndRollback converts requested remediation actions into
// ordered plan steps and their corresponding rollback instructions.
func remediationStepsAndRollback(actions []remediationActionRequest) ([]domain.RemediationStep, []string) {
	steps := make([]domain.RemediationStep, 0, len(actions))
	rollback := make([]string, 0, len(actions))
	for i, action := range actions {
		steps = append(steps, domain.RemediationStep{Step: i + 1, Action: action.Type, Target: action.Target, ExpectedEffect: expectedEffect(action.Type), Parameters: action.Parameters})
		rollback = append(rollback, rollbackAction(action.Type, action.Target, action.Parameters))
	}
	return steps, rollback
}

// ApproveRemediation handles POST /v1/remediations/{id}/approve. It transitions
// a remediation plan to "approved" status and records an audit entry.
func (h *Handler) ApproveRemediation(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	planID := chi.URLParam(r, "id")
	if planID == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	plan, ok, err := h.findRemediationPlan(ctx, planID)
	if err != nil {
		h.writeStoreError(w, err, "failed to load remediation plan")
		return
	}
	if !ok {
		h.writeStoreError(w, store.ErrNotFound, "remediation plan not found")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && plan.WorkspaceID != wsID {
		writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
		return
	}
	plan.Status = "approved"
	if err := h.remediations.UpsertRemediationPlan(ctx, plan); err != nil {
		h.writeStoreError(w, err, "failed to approve remediation plan")
		return
	}
	if h.audit != nil {
		if err := h.audit.AppendAuditEntry(ctx, domain.AuditEntry{ID: newID("audit"), WorkspaceID: plan.WorkspaceID, Action: "remediation_plan_approved", Actor: "api", TargetType: "remediation_plan", TargetID: plan.ID, Detail: map[string]interface{}{"status": plan.Status}, CreatedAt: time.Now().UTC()}); err != nil {
			slog.Error("failed to write audit entry", "action", "remediation_plan_approved", "error", err)
		}
	}
	writeJSON(w, http.StatusOK, plan)
}

// allowedActionParams returns the valid parameter keys per remediation action type.
func allowedActionParams() map[string]map[string]struct{} {
	return map[string]map[string]struct{}{
		"pause_queue":         {"reason": {}, "duration": {}},
		"resume_queue":        {"reason": {}},
		"scale_worker_pool":   {"desired_capacity": {}, "previous_capacity": {}, "reason": {}},
		"restart_worker_pool": {"rolling": {}, "reason": {}},
	}
}

func validateActionParams(actionType string, params map[string]interface{}) error {
	normalized := strings.ToLower(actionType)
	allowed, known := allowedActionParams()[normalized]
	if !known {
		return fmt.Errorf("unknown remediation action type: %s", actionType)
	}
	for key := range params {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("unknown parameter %q for action %q", key, actionType)
		}
	}
	return nil
}

func expectedEffect(action string) string {
	switch strings.ToLower(action) {
	case "pause_queue":
		return "Stops new work intake and reduces retry amplification"
	case "scale_worker_pool":
		return "Increases worker capacity to improve drain speed"
	case "resume_queue":
		return "Resumes normal queue processing"
	case "restart_worker_pool":
		return "Refreshes workers to clear stuck or unhealthy processes"
	default:
		return "Applies the requested remediation action"
	}
}

func rollbackAction(action, target string, params map[string]interface{}) string {
	switch strings.ToLower(action) {
	case "pause_queue":
		return fmt.Sprintf("resume queue %s", target)
	case "resume_queue":
		return fmt.Sprintf("pause queue %s", target)
	case "scale_worker_pool":
		if previous, ok := params["previous_capacity"]; ok {
			return fmt.Sprintf("scale worker pool %s to %v", target, previous)
		}
		return fmt.Sprintf("restore worker pool %s to previous capacity", target)
	case "restart_worker_pool":
		return fmt.Sprintf("restart worker pool %s again if rollback is required", target)
	default:
		return fmt.Sprintf("rollback %s for %s", action, target)
	}
}
