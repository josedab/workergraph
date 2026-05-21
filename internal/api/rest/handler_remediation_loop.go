// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// resolutionLoopStatusResponse describes the current state of the
// autonomous remediation resolution loop for operators/dashboards.
type resolutionLoopStatusResponse struct {
	Enabled          bool                   `json:"enabled"`
	ActiveIncidents  map[string]interface{} `json:"active_incidents,omitempty"`
	TrustStats       map[string]int         `json:"trust_stats,omitempty"`
	PendingApprovals int                    `json:"pending_approvals"`
}

// GetResolutionLoopStatus handles GET /v1/remediations/loop/status. It
// reports whether the autonomous resolution loop is enabled and, if so, a
// snapshot of the incidents it is currently tracking plus its progressive
// trust statistics. Intended for operational dashboards and health checks.
func (h *Handler) GetResolutionLoopStatus(w http.ResponseWriter, r *http.Request) {
	if h.resolutionLoop == nil {
		writeJSON(w, http.StatusOK, resolutionLoopStatusResponse{Enabled: false})
		return
	}

	active := h.resolutionLoop.ActiveIncidents()
	incidents := make(map[string]interface{}, len(active))
	for id, state := range active {
		incidents[id] = state
	}

	pending := 0
	if h.remediationEngine != nil {
		pending = len(h.remediationEngine.ApprovalGate().ListPending())
	}

	writeJSON(w, http.StatusOK, resolutionLoopStatusResponse{
		Enabled:          true,
		ActiveIncidents:  incidents,
		TrustStats:       h.resolutionLoop.TrustStats(),
		PendingApprovals: pending,
	})
}

// ListPendingRemediationApprovals handles GET /v1/remediations/loop/approvals.
// It returns the remediation plans currently awaiting human approval before
// the autonomous resolution loop will execute them.
func (h *Handler) ListPendingRemediationApprovals(w http.ResponseWriter, r *http.Request) {
	if h.remediationEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []any{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.remediationEngine.ApprovalGate().ListPending()})
}

// ApproveRemediationPlan handles
// POST /v1/remediations/loop/approvals/{plan_id}/approve. Approving a plan
// lets the resolution loop proceed to execute it on its next poll; it does
// not execute anything synchronously.
func (h *Handler) ApproveRemediationPlan(w http.ResponseWriter, r *http.Request) {
	if h.remediationEngine == nil {
		writeError(w, http.StatusNotFound, "autonomous remediation is not enabled")
		return
	}
	planID := chi.URLParam(r, "plan_id")
	if planID == "" {
		writeError(w, http.StatusBadRequest, "plan_id is required")
		return
	}

	var req struct {
		Approver string `json:"approver"`
	}
	_ = readJSON(r, &req) // body is optional
	if req.Approver == "" {
		req.Approver = "system"
	}

	if err := h.remediationEngine.ApprovalGate().Approve(planID, req.Approver); err != nil {
		writeError(w, http.StatusNotFound, "no pending approval for that plan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "approved", "plan_id": planID})
}
