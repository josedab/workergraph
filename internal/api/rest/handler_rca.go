// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/rca"
)

// SubmitRCAFeedback handles POST /v1/incidents/{incident_id}/root-cause/feedback.
func (h *Handler) SubmitRCAFeedback(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if h.rcaEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "RCA engine not available")
		return
	}

	var req struct {
		Rating      string `json:"rating"`
		ActualCause string `json:"actual_cause,omitempty"`
		Comments    string `json:"comments,omitempty"`
		SubmittedBy string `json:"submitted_by,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		slog.Error("rca: invalid feedback request", "error", err)
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	rating := rca.FeedbackRating(req.Rating)
	switch rating {
	case rca.RatingAccurate, rca.RatingPartial, rca.RatingInaccurate, rca.RatingUseless:
		// valid
	default:
		writeError(w, http.StatusBadRequest, "rating must be one of: accurate, partial, inaccurate, useless")
		return
	}

	fb := rca.Feedback{
		ID:          fmt.Sprintf("fb-%s-%d", incidentID, time.Now().UnixNano()),
		IncidentID:  incidentID,
		Rating:      rating,
		ActualCause: req.ActualCause,
		Comments:    req.Comments,
		SubmittedBy: req.SubmittedBy,
		SubmittedAt: time.Now().UTC(),
	}
	h.rcaEngine.SubmitFeedback(fb)
	writeJSON(w, http.StatusCreated, map[string]any{"data": fb})
}

// GetRCAFeedback handles GET /v1/incidents/{incident_id}/root-cause/feedback.
func (h *Handler) GetRCAFeedback(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if h.rcaEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "RCA engine not available")
		return
	}

	fb, ok := h.rcaEngine.FeedbackStore().Get(incidentID)
	if !ok {
		writeError(w, http.StatusNotFound, "no feedback found for this incident")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": fb})
}

// GetRCAFeedbackStats handles GET /v1/rca/feedback/stats.
func (h *Handler) GetRCAFeedbackStats(w http.ResponseWriter, _ *http.Request) {
	if h.rcaEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "RCA engine not available")
		return
	}
	stats := h.rcaEngine.FeedbackStore().Stats()
	writeJSON(w, http.StatusOK, map[string]any{"data": stats})
}
