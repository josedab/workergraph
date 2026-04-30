// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/graph"
)

// GetIncidentCorrelationGraph handles GET /v1/incidents/{incident_id}/correlation-graph.
// It returns the full correlation analysis for an incident including evidence chains.
func (h *Handler) GetIncidentCorrelationGraph(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}

	if h.correlationEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "correlation engine not available")
		return
	}

	ctx, cancel := storeCtx(r)
	defer cancel()

	result, err := h.correlationEngine.CorrelateIncident(ctx, incidentID)
	if err != nil {
		h.writeStoreError(w, err, "failed to compute correlations")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

// QueryCorrelations handles POST /v1/correlations/query.
// It searches for correlations across all active incidents.
func (h *Handler) QueryCorrelations(w http.ResponseWriter, r *http.Request) {
	if h.correlationEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "correlation engine not available")
		return
	}

	ctx, cancel := storeCtx(r)
	defer cancel()

	query := graph.CorrelationQuery{
		MinStrength: 0.3,
		MaxResults:  50,
	}

	if incidentID := r.URL.Query().Get("incident_id"); incidentID != "" {
		query.IncidentID = incidentID
	}
	if minStr := r.URL.Query().Get("min_strength"); minStr != "" {
		if v, err := strconv.ParseFloat(minStr, 64); err == nil {
			query.MinStrength = v
		}
	}
	if maxResults := r.URL.Query().Get("max_results"); maxResults != "" {
		if v, err := strconv.Atoi(maxResults); err == nil && v > 0 {
			query.MaxResults = v
		}
	}
	if windowStr := r.URL.Query().Get("window"); windowStr != "" {
		if d, err := time.ParseDuration(windowStr); err == nil {
			query.TimeWindow = d
		}
	}

	results, err := h.correlationEngine.QueryCorrelations(ctx, query)
	if err != nil {
		h.writeStoreError(w, err, "failed to query correlations")
		return
	}

	if results == nil {
		results = []graph.CorrelationResult{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": results,
		"meta": map[string]any{
			"count":        len(results),
			"generated_at": time.Now().UTC(),
		},
	})
}
