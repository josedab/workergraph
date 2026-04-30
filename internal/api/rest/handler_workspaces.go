// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
	"github.com/workergraph/workergraph/internal/tenant"
)

// CreateWorkspace handles POST /v1/workspaces.
func (h *Handler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Name       string `json:"name"`
		OwnerEmail string `json:"owner_email"`
		Plan       string `json:"plan"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	ws := tenant.Workspace{Name: req.Name, OwnerEmail: req.OwnerEmail, Plan: req.Plan}
	if ws.Plan == "" {
		ws.Plan = "free"
	}
	if err := h.workspaces.Create(ws); err != nil {
		slog.Error("workspace creation failed", "error", err, "name", req.Name)
		writeError(w, http.StatusConflict, "workspace creation failed")
		return
	}
	writeJSON(w, http.StatusCreated, ws)
}

// ListWorkspaces handles GET /v1/workspaces.
func (h *Handler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	wsID := callerWorkspaceID(r.Context())
	all := h.workspaces.List()
	if wsID != "" {
		filtered := make([]tenant.Workspace, 0)
		for _, ws := range all {
			if ws.ID == wsID {
				filtered = append(filtered, ws)
			}
		}
		all = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": all})
}

// InviteToWorkspace handles POST /v1/workspaces/{workspace_id}/invitations.
func (h *Handler) InviteToWorkspace(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	wsID := chi.URLParam(r, "workspace_id")
	if wsID == "" {
		writeError(w, http.StatusBadRequest, "workspace_id is required")
		return
	}

	// Validate workspace ownership when RBAC is active
	if apiKey := apimiddleware.GetAPIKey(r.Context()); apiKey != nil {
		if apiKey.WorkspaceID != "" && apiKey.WorkspaceID != wsID {
			writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
			return
		}
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Email == "" {
		writeError(w, http.StatusBadRequest, "email is required")
		return
	}
	if req.Role == "" {
		req.Role = "viewer"
	}
	inv := tenant.Invitation{WorkspaceID: wsID, Email: req.Email, Role: req.Role}
	if err := h.workspaces.CreateInvitation(inv); err != nil {
		slog.Error("invitation creation failed", "error", err, "workspace_id", wsID)
		writeError(w, http.StatusInternalServerError, "failed to create invitation")
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}
