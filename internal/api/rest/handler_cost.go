package rest

import (
	"log/slog"
	"net/http"
)

// GetCostQueues handles GET /v1/cost/queues.
func (h *Handler) GetCostQueues(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	if err := h.costEngine.ComputeAll(ctx); err != nil {
		slog.Error("failed to compute cost data", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to compute cost data")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.costEngine.ListQueueCosts()})
}

// GetCostOwners handles GET /v1/cost/owners.
func (h *Handler) GetCostOwners(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.costEngine.ListOwnerCosts()})
}

// GetCostAnomalies handles GET /v1/cost/anomalies.
func (h *Handler) GetCostAnomalies(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.costEngine.ListAnomalies()})
}
