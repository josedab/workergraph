package rest

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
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
		writeError(w, http.StatusNotFound, err.Error())
		return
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
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": correlationIDs,
		"meta": map[string]any{
			"count":        len(correlationIDs),
			"generated_at": time.Now().UTC(),
		},
	})
}
