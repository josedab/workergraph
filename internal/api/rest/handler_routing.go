package rest

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// ListAlertStates handles GET /v1/alerts/states.
func (h *Handler) ListAlertStates(w http.ResponseWriter, r *http.Request) {
	states := h.alertRouter.ListAlertStates()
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
