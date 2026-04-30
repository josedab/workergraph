// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

const maxSnoozeDuration = 7 * 24 * time.Hour // 7 days

// ListAlertStates handles GET /v1/alerts/states.
func (h *Handler) ListAlertStates(w http.ResponseWriter, r *http.Request) {
	states := h.alertRouter.ListAlertStates()
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		filtered := make([]interface{}, 0, len(states))
		for _, s := range states {
			// Validate alert belongs to workspace via incident lookup
			if s.IncidentID != "" {
				inc, err := h.incidents.GetIncident(ctx, s.IncidentID)
				if err != nil || (inc.WorkspaceID != "" && inc.WorkspaceID != wsID) {
					continue
				}
			}
			filtered = append(filtered, s)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"data": filtered,
			"meta": map[string]any{"count": len(filtered), "generated_at": time.Now().UTC()},
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": states,
		"meta": map[string]any{"count": len(states), "generated_at": time.Now().UTC()},
	})
}

// AcknowledgeAlert handles POST /v1/alerts/{incident_id}/acknowledge.
func (h *Handler) AcknowledgeAlert(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	// Validate workspace ownership
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		inc, err := h.incidents.GetIncident(ctx, incidentID)
		if err != nil {
			writeError(w, http.StatusNotFound, "alert not found")
			return
		}
		if inc.WorkspaceID != "" && inc.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "alert not found")
			return
		}
	}
	ok := h.alertRouter.AcknowledgeAlert(incidentID)
	if !ok {
		writeError(w, http.StatusNotFound, "alert not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "acknowledged"})
}

// SnoozeAlert handles POST /v1/alerts/{fingerprint}/snooze.
func (h *Handler) SnoozeAlert(w http.ResponseWriter, r *http.Request) {
	fingerprint := chi.URLParam(r, "fingerprint")
	if fingerprint == "" {
		writeError(w, http.StatusBadRequest, "fingerprint is required")
		return
	}
	var body struct {
		Duration string `json:"duration"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	dur := 30 * time.Minute
	if body.Duration != "" {
		if d, err := time.ParseDuration(body.Duration); err == nil && d > 0 {
			dur = d
		}
	}
	if dur > maxSnoozeDuration {
		writeError(w, http.StatusBadRequest, "snooze duration cannot exceed 7 days")
		return
	}
	h.alertRouter.SnoozeAlert(fingerprint, dur)
	writeJSON(w, http.StatusOK, map[string]any{"status": "snoozed", "until": time.Now().Add(dur).UTC()})
}

// GetAlertFatigue handles GET /v1/alerts/fatigue/{fingerprint}.
func (h *Handler) GetAlertFatigue(w http.ResponseWriter, r *http.Request) {
	fingerprint := chi.URLParam(r, "fingerprint")
	metrics, ok := h.alertRouter.GetFatigueMetrics(fingerprint)
	if !ok {
		writeError(w, http.StatusNotFound, "no fatigue data for fingerprint")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": metrics})
}
