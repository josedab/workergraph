package rest

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// ListFingerprints handles GET /v1/fingerprints.
func (h *Handler) ListFingerprints(w http.ResponseWriter, r *http.Request) {
	fps := h.fingerprintLib.ListFingerprints()
	writeJSON(w, http.StatusOK, map[string]any{
		"data": fps,
		"meta": map[string]any{"count": len(fps), "generated_at": time.Now().UTC()},
	})
}

// GetFingerprint handles GET /v1/fingerprints/{id}.
func (h *Handler) GetFingerprint(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	fp, ok := h.fingerprintLib.GetFingerprint(id)
	if !ok {
		writeError(w, http.StatusNotFound, "fingerprint not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": fp})
}

// GetPlaybookSuggestions handles POST /v1/fingerprints/match.
func (h *Handler) GetPlaybookSuggestions(w http.ResponseWriter, r *http.Request) {
	incidentID := r.URL.Query().Get("incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id query parameter required")
		return
	}
	incident, err := h.incidents.GetIncident(r.Context(), incidentID)
	if err != nil {
		writeError(w, http.StatusNotFound, "incident not found")
		return
	}
	suggestions := h.fingerprintLib.Match(incident, nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"data": suggestions,
		"meta": map[string]any{"count": len(suggestions), "incident_id": incidentID},
	})
}
