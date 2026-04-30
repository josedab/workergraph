// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/detect"
)

// ListFingerprints handles GET /v1/fingerprints.
func (h *Handler) ListFingerprints(w http.ResponseWriter, r *http.Request) {
	fps := h.fingerprintLib.ListFingerprints()
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		queueIDs := h.wsQueueIDs(ctx, wsID)
		filtered := make([]detect.AnomalyFingerprint, 0, len(fps))
		for _, fp := range fps {
			if h.fingerprintMatchesWorkspace(fp, queueIDs) {
				filtered = append(filtered, fp)
			}
		}
		fps = filtered
	}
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
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		queueIDs := h.wsQueueIDs(ctx, wsID)
		if !h.fingerprintMatchesWorkspace(*fp, queueIDs) {
			writeError(w, http.StatusNotFound, "fingerprint not found")
			return
		}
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
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && incident.WorkspaceID != "" && incident.WorkspaceID != wsID {
		writeError(w, http.StatusNotFound, "incident not found")
		return
	}
	suggestions := h.fingerprintLib.Match(incident, nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"data": suggestions,
		"meta": map[string]any{"count": len(suggestions), "incident_id": incidentID},
	})
}

// fingerprintMatchesWorkspace checks if a fingerprint relates to the workspace
// by verifying its queue patterns overlap with workspace queues.
func (h *Handler) fingerprintMatchesWorkspace(fp detect.AnomalyFingerprint, wsQueueIDs map[string]struct{}) bool {
	if len(fp.QueuePatterns) == 0 {
		return true // no queue scope restriction
	}
	for _, qp := range fp.QueuePatterns {
		if _, ok := wsQueueIDs[qp]; ok {
			return true
		}
	}
	return false
}
