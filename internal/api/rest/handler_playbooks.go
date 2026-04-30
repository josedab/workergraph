// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/workergraph/workergraph/internal/playbook"
)

// ValidatePlaybook handles POST /v1/playbooks/validate. It validates a YAML playbook.
func (h *Handler) ValidatePlaybook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	pb, err := playbook.Parse(body)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": "invalid playbook syntax"})
		return
	}
	if err := pb.Validate(); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": "playbook validation failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true, "playbook": pb})
}

// RegisterPlaybook handles POST /v1/playbooks. It registers a new playbook.
func (h *Handler) RegisterPlaybook(w http.ResponseWriter, r *http.Request) {
	if h.playbookEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "playbook engine not available")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	pb, err := playbook.Parse(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid playbook syntax")
		return
	}
	pb.WorkspaceID = callerWorkspaceID(r.Context())
	if err := h.playbookEngine.Register(pb); err != nil {
		slog.Error("playbook registration failed", "error", err)
		writeError(w, http.StatusBadRequest, "playbook registration failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": pb})
}

// ListPlaybooks handles GET /v1/playbooks.
func (h *Handler) ListPlaybooks(w http.ResponseWriter, r *http.Request) {
	if h.playbookEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	all := h.playbookEngine.List()
	wsID := callerWorkspaceID(r.Context())
	if wsID != "" {
		filtered := make([]*playbook.Playbook, 0, len(all))
		for _, pb := range all {
			if pb.WorkspaceID == wsID {
				filtered = append(filtered, pb)
			}
		}
		all = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": all})
}

// ListPlaybookExecutions handles GET /v1/playbooks/executions.
func (h *Handler) ListPlaybookExecutions(w http.ResponseWriter, r *http.Request) {
	if h.playbookEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	all := h.playbookEngine.ListExecutions()
	wsID := callerWorkspaceID(r.Context())
	if wsID != "" {
		filtered := make([]*playbook.Execution, 0, len(all))
		for _, exec := range all {
			if exec.WorkspaceID == wsID {
				filtered = append(filtered, exec)
			}
		}
		all = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": all})
}

// GetPlaybookExecution handles GET /v1/playbooks/executions/{exec_id}.
func (h *Handler) GetPlaybookExecution(w http.ResponseWriter, r *http.Request) {
	execID := chi.URLParam(r, "exec_id")
	if execID == "" {
		writeError(w, http.StatusBadRequest, "exec_id is required")
		return
	}
	if h.playbookEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "playbook engine not available")
		return
	}
	exec, err := h.playbookEngine.GetExecution(execID)
	if err != nil {
		writeError(w, http.StatusNotFound, "execution not found")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && exec.WorkspaceID != wsID {
		writeError(w, http.StatusNotFound, "execution not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": exec})
}

// ApprovePlaybookExecution handles POST /v1/playbooks/executions/{exec_id}/approve.
func (h *Handler) ApprovePlaybookExecution(w http.ResponseWriter, r *http.Request) {
	execID := chi.URLParam(r, "exec_id")
	if execID == "" {
		writeError(w, http.StatusBadRequest, "exec_id is required")
		return
	}
	if h.playbookEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "playbook engine not available")
		return
	}

	// Verify workspace isolation before mutation
	if existing, err := h.playbookEngine.GetExecution(execID); err == nil {
		if wsID := callerWorkspaceID(r.Context()); wsID != "" && existing.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "execution not found")
			return
		}
	}

	var req struct {
		Approver string `json:"approver"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Approver == "" {
		req.Approver = "system"
	}

	ctx, cancel := storeCtx(r)
	defer cancel()
	exec, err := h.playbookEngine.ApproveExecution(ctx, execID, req.Approver)
	if err != nil {
		slog.Error("playbook approval failed", "error", err, "exec_id", execID)
		writeError(w, http.StatusBadRequest, "approval failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": exec})
}

// RejectPlaybookExecution handles POST /v1/playbooks/executions/{exec_id}/reject.
func (h *Handler) RejectPlaybookExecution(w http.ResponseWriter, r *http.Request) {
	execID := chi.URLParam(r, "exec_id")
	if execID == "" {
		writeError(w, http.StatusBadRequest, "exec_id is required")
		return
	}
	if h.playbookEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "playbook engine not available")
		return
	}

	// Verify workspace isolation before mutation
	if existing, err := h.playbookEngine.GetExecution(execID); err == nil {
		if wsID := callerWorkspaceID(r.Context()); wsID != "" && existing.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "execution not found")
			return
		}
	}

	var req struct {
		Rejector string `json:"rejector"`
		Reason   string `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Rejector == "" {
		req.Rejector = "system"
	}

	exec, err := h.playbookEngine.RejectExecution(execID, req.Rejector, req.Reason)
	if err != nil {
		slog.Error("playbook rejection failed", "error", err, "exec_id", execID)
		writeError(w, http.StatusBadRequest, "rejection failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": exec})
}

// RollbackPlaybookExecution handles POST /v1/playbooks/executions/{exec_id}/rollback.
func (h *Handler) RollbackPlaybookExecution(w http.ResponseWriter, r *http.Request) {
	execID := chi.URLParam(r, "exec_id")
	if execID == "" {
		writeError(w, http.StatusBadRequest, "exec_id is required")
		return
	}
	if h.playbookEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "playbook engine not available")
		return
	}

	// Verify workspace isolation before mutation
	if existing, err := h.playbookEngine.GetExecution(execID); err == nil {
		if wsID := callerWorkspaceID(r.Context()); wsID != "" && existing.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "execution not found")
			return
		}
	}

	var req struct {
		Actor string `json:"actor"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Actor == "" {
		req.Actor = "system"
	}

	ctx, cancel := storeCtx(r)
	defer cancel()
	exec, err := h.playbookEngine.RollbackExecution(ctx, execID, req.Actor)
	if err != nil {
		slog.Error("playbook rollback failed", "error", err, "exec_id", execID)
		writeError(w, http.StatusBadRequest, "rollback failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": exec})
}
