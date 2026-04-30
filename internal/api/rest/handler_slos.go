// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/domain"
)

// ListSLOs handles GET /v1/slos.
func (h *Handler) ListSLOs(w http.ResponseWriter, r *http.Request) {
	if h.sloStore == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	slos, err := h.sloStore.ListSLOs(ctx)
	if err != nil {
		h.writeStoreError(w, err, "failed to list SLOs")
		return
	}

	wsID := callerWorkspaceID(r.Context())

	type sloWithStatus struct {
		domain.SLO
		SLI    *domain.SLI         `json:"sli,omitempty"`
		Budget *domain.ErrorBudget `json:"budget,omitempty"`
	}

	results := make([]sloWithStatus, 0, len(slos))
	for _, s := range slos {
		if wsID != "" && s.WorkspaceID != wsID {
			continue
		}
		item := sloWithStatus{SLO: s}
		if h.sloComputer != nil {
			if sli, ok := h.sloComputer.GetSLI(s.ID); ok {
				item.SLI = &sli
			}
			if budget, ok := h.sloComputer.GetErrorBudget(s.ID); ok {
				item.Budget = &budget
			}
		}
		results = append(results, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": results})
}

// CreateSLO handles POST /v1/slos.
func (h *Handler) CreateSLO(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if h.sloStore == nil {
		writeError(w, http.StatusServiceUnavailable, "SLO store not configured")
		return
	}
	var req domain.SLO
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || req.QueueID == "" || req.Metric == "" {
		writeError(w, http.StatusBadRequest, "name, queue_id, and metric are required")
		return
	}
	if req.ID == "" {
		req.ID = newID("slo")
	}
	req.CreatedAt = time.Now().UTC()
	req.UpdatedAt = req.CreatedAt
	if req.Window == "" {
		req.Window = "7d"
	}
	req.WorkspaceID = callerWorkspaceID(r.Context())

	ctx, cancel := storeCtx(r)
	defer cancel()
	if err := h.sloStore.UpsertSLO(ctx, req); err != nil {
		h.writeStoreError(w, err, "failed to create SLO")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": req})
}

// GetSLO handles GET /v1/slos/{slo_id}.
func (h *Handler) GetSLO(w http.ResponseWriter, r *http.Request) {
	sloID := chi.URLParam(r, "slo_id")
	if sloID == "" {
		writeError(w, http.StatusBadRequest, "slo_id is required")
		return
	}
	if h.sloStore == nil {
		writeError(w, http.StatusServiceUnavailable, "SLO store not configured")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	s, err := h.sloStore.GetSLO(ctx, sloID)
	if err != nil {
		h.writeStoreError(w, err, "SLO not found")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && s.WorkspaceID != wsID {
		writeError(w, http.StatusNotFound, "SLO not found")
		return
	}
	response := map[string]any{"data": s}
	if h.sloComputer != nil {
		if sli, ok := h.sloComputer.GetSLI(sloID); ok {
			response["sli"] = sli
		}
		if budget, ok := h.sloComputer.GetErrorBudget(sloID); ok {
			response["budget"] = budget
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// DeleteSLO handles DELETE /v1/slos/{slo_id}.
func (h *Handler) DeleteSLO(w http.ResponseWriter, r *http.Request) {
	sloID := chi.URLParam(r, "slo_id")
	if sloID == "" {
		writeError(w, http.StatusBadRequest, "slo_id is required")
		return
	}
	if h.sloStore == nil {
		writeError(w, http.StatusServiceUnavailable, "SLO store not configured")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()

	// Verify workspace ownership before deleting
	s, err := h.sloStore.GetSLO(ctx, sloID)
	if err != nil {
		h.writeStoreError(w, err, "failed to delete SLO")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && s.WorkspaceID != wsID {
		writeError(w, http.StatusNotFound, "failed to delete SLO")
		return
	}

	if err := h.sloStore.DeleteSLO(ctx, sloID); err != nil {
		h.writeStoreError(w, err, "failed to delete SLO")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}
