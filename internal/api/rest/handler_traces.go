// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/workergraph/workergraph/internal/trace"
)

// GetTrace handles GET /v1/traces/{correlation_id}.
func (h *Handler) GetTrace(w http.ResponseWriter, r *http.Request) {
	correlationID := chi.URLParam(r, "correlation_id")
	if correlationID == "" {
		writeError(w, http.StatusBadRequest, "correlation_id is required")
		return
	}

	txn, err := h.traceAssembler.AssembleTrace(r.Context(), correlationID)
	if err != nil {
		slog.Error("failed to assemble trace", "correlation_id", correlationID, "error", err)
		writeError(w, http.StatusNotFound, "trace not found")
		return
	}

	// Validate workspace ownership via the trace's queue/job workspace
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		if !h.traceOwnedByWorkspace(r.Context(), txn, wsID) {
			writeError(w, http.StatusNotFound, "trace not found")
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": txn,
		"meta": map[string]any{
			"generated_at": time.Now().UTC(),
		},
	})
}

// ListTraces handles GET /v1/traces.
func (h *Handler) ListTraces(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 && v <= 200 {
			limit = v
		}
	}

	correlationIDs, err := h.traceAssembler.ListTraces(r.Context(), limit)
	if err != nil {
		slog.Error("failed to list traces", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to list traces")
		return
	}

	// Filter traces by workspace ownership
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		filtered := make([]string, 0, len(correlationIDs))
		for _, cid := range correlationIDs {
			txn, err := h.traceAssembler.AssembleTrace(r.Context(), cid)
			if err != nil {
				continue
			}
			if h.traceOwnedByWorkspace(r.Context(), txn, wsID) {
				filtered = append(filtered, cid)
			}
		}
		correlationIDs = filtered
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": correlationIDs,
		"meta": map[string]any{
			"count":        len(correlationIDs),
			"generated_at": time.Now().UTC(),
		},
	})
}

// traceOwnedByWorkspace checks if any span in the trace belongs to the workspace.
func (h *Handler) traceOwnedByWorkspace(ctx context.Context, txn *trace.Transaction, wsID string) bool {
	if txn == nil {
		return false
	}
	for _, span := range txn.Spans {
		if span.QueueID != "" {
			q, err := h.queues.GetQueue(ctx, span.QueueID)
			if err == nil && q.WorkspaceID == wsID {
				return true
			}
		}
	}
	return false
}
