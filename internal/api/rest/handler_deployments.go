// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"net/http"
	"time"

	apimiddleware "github.com/workergraph/workergraph/internal/middleware"

	"github.com/workergraph/workergraph/internal/domain"
)

// CreateDeployment handles POST /v1/deployments for ingesting deployment events.
func (h *Handler) CreateDeployment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Service     string `json:"service"`
		SHA         string `json:"sha"`
		Environment string `json:"environment"`
		Source      string `json:"source"`
		Status      string `json:"status"`
		Actor       string `json:"actor"`
		Description string `json:"description"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Service == "" {
		writeError(w, http.StatusBadRequest, "service is required")
		return
	}
	if req.SHA == "" {
		writeError(w, http.StatusBadRequest, "sha is required")
		return
	}

	// Validate workspace ownership when RBAC is active
	if apiKey := apimiddleware.GetAPIKey(r.Context()); apiKey != nil && req.WorkspaceID != "" {
		if apiKey.WorkspaceID != "" && apiKey.WorkspaceID != req.WorkspaceID {
			writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
			return
		}
	}

	deploy := domain.Deployment{
		ID:          newID("deploy"),
		WorkspaceID: req.WorkspaceID,
		Service:     req.Service,
		SHA:         req.SHA,
		Environment: req.Environment,
		DeployedAt:  time.Now().UTC(),
		Source:      req.Source,
		Status:      req.Status,
		Actor:       req.Actor,
		Description: req.Description,
	}

	ctx, cancel := storeCtx(r)
	defer cancel()
	if err := h.deployments.UpsertDeployment(ctx, deploy); err != nil {
		h.writeStoreError(w, err, "failed to store deployment")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"data": deploy})
}

// ListDeployments handles GET /v1/deployments.
func (h *Handler) ListDeployments(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := storeCtx(r)
	defer cancel()
	deploys, err := h.deployments.ListDeployments(ctx)
	if err != nil {
		h.writeStoreError(w, err, "failed to list deployments")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		filtered := make([]domain.Deployment, 0, len(deploys))
		for _, d := range deploys {
			if d.WorkspaceID == "" || d.WorkspaceID == wsID {
				filtered = append(filtered, d)
			}
		}
		deploys = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": deploys})
}
