// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/domain"
)

// ListIncidents handles GET /v1/incidents. It returns incidents filtered by
// status, severity, and queue_id with pagination support.
func (h *Handler) ListIncidents(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request parameters")
		return
	}
	incStatus := domain.IncidentStatus(r.URL.Query().Get("status"))
	if !incStatus.Valid() {
		writeError(w, http.StatusBadRequest, "invalid status value")
		return
	}
	incSeverity := domain.IncidentSeverity(r.URL.Query().Get("severity"))
	if !incSeverity.Valid() {
		writeError(w, http.StatusBadRequest, "invalid severity value")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	wsID := callerWorkspaceID(r.Context())
	incidents, err := h.incidents.ListIncidents(ctx, domain.IncidentFilters{Status: incStatus, Severity: incSeverity, QueueID: r.URL.Query().Get("queue_id"), WorkspaceID: wsID, Limit: limit, Offset: offset})
	if err != nil {
		h.writeStoreError(w, err, "failed to list incidents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": incidents})
}

// GetIncident handles GET /v1/incidents/{incident_id}. It returns incident
// details along with associated remediation plans and audit entries.
func (h *Handler) GetIncident(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	incident, err := h.incidents.GetIncident(ctx, incidentID)
	if err != nil {
		h.writeStoreError(w, err, "incident not found")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && incident.WorkspaceID != wsID {
		writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
		return
	}
	response := map[string]any{"data": incident}
	if h.remediations != nil {
		if plans, err := h.findRemediationPlans(ctx, incidentID); err == nil {
			response["remediations"] = plans
		}
	}
	if h.audit != nil {
		if entries, err := h.findAuditEntries(ctx, "incident", incidentID, 20); err == nil {
			response["audit"] = entries
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// GetIncidentRootCause handles GET /v1/incidents/{incident_id}/root-cause.
// It performs root cause analysis using the correlation engine.
func (h *Handler) GetIncidentRootCause(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if h.correlator == nil {
		writeError(w, http.StatusServiceUnavailable, "root cause analysis not available")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	// Validate workspace ownership before returning root cause data
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		incident, err := h.incidents.GetIncident(ctx, incidentID)
		if err != nil {
			h.writeStoreError(w, err, "incident not found")
			return
		}
		if incident.WorkspaceID != wsID {
			writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
			return
		}
	}
	rc, err := h.correlator.AnalyzeRootCause(ctx, incidentID)
	if err != nil {
		h.writeStoreError(w, err, "failed to analyze root cause")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rc})
}

// ListIncidentClusters handles GET /v1/incidents/clusters.
func (h *Handler) ListIncidentClusters(w http.ResponseWriter, r *http.Request) {
	if h.clusterEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	if err := h.clusterEngine.RebuildClusters(ctx); err != nil {
		slog.Error("failed to rebuild incident clusters", "error", err)
	}
	clusters := h.clusterEngine.ListClusters()

	// Filter clusters by workspace to prevent cross-tenant data leakage
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		incidents, err := h.incidents.ListIncidents(ctx, domain.IncidentFilters{WorkspaceID: wsID})
		if err == nil {
			wsIncidentIDs := make(map[string]struct{}, len(incidents))
			for _, inc := range incidents {
				wsIncidentIDs[inc.ID] = struct{}{}
			}
			filtered := make([]domain.IncidentCluster, 0, len(clusters))
			for _, c := range clusters {
				for _, incID := range c.IncidentIDs {
					if _, ok := wsIncidentIDs[incID]; ok {
						filtered = append(filtered, c)
						break
					}
				}
			}
			clusters = filtered
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": clusters})
}

// IncidentAction handles POST /v1/incidents/{incident_id}/action for feedback loop.
func (h *Handler) IncidentAction(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}

	var req struct {
		Action    string `json:"action"`
		Actor     string `json:"actor"`
		Suppress  bool   `json:"suppress"`
		ExpiresIn string `json:"expires_in"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Action == "" {
		writeError(w, http.StatusBadRequest, "action is required (dismiss, acknowledge, resolve)")
		return
	}

	ctx, cancel := storeCtx(r)
	defer cancel()
	incident, err := h.incidents.GetIncident(ctx, incidentID)
	if err != nil {
		h.writeStoreError(w, err, "incident not found")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && incident.WorkspaceID != wsID {
		writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
		return
	}

	if !applyIncidentAction(&incident, req.Action) {
		writeError(w, http.StatusBadRequest, "action must be dismiss, acknowledge, or resolve")
		return
	}

	if err := h.incidents.UpsertIncident(ctx, incident); err != nil {
		h.writeStoreError(w, err, "failed to update incident")
		return
	}

	if req.Suppress && h.clusterEngine != nil && incident.Fingerprint != "" {
		expiresAt, err := suppressionExpiry(req.ExpiresIn)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		h.clusterEngine.AddSuppression(domain.SuppressionRule{
			ID:          newID("supp"),
			Fingerprint: incident.Fingerprint,
			Action:      req.Action,
			CreatedBy:   req.Actor,
			ExpiresAt:   expiresAt,
			CreatedAt:   time.Now().UTC(),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": incident})
}

// applyIncidentAction mutates incident's status (and ResolvedAt, for
// "resolve") according to action, reporting false if action is not one of
// the supported dismiss/acknowledge/resolve values.
func applyIncidentAction(incident *domain.Incident, action string) bool {
	switch action {
	case "dismiss":
		incident.Status = domain.IncidentStatusResolved
	case "acknowledge":
		incident.Status = domain.IncidentStatusInvestigating
	case "resolve":
		incident.Status = domain.IncidentStatusResolved
		incident.ResolvedAt = time.Now().UTC()
	default:
		return false
	}
	return true
}

// suppressionExpiry computes the suppression expiry time from a requested
// duration string, defaulting to 1 hour when expiresIn is empty and
// rejecting durations that are invalid, non-positive, or exceed
// maxSnoozeDuration.
func suppressionExpiry(expiresIn string) (time.Time, error) {
	if expiresIn == "" {
		return time.Now().Add(1 * time.Hour), nil
	}
	d, err := time.ParseDuration(expiresIn)
	if err != nil || d <= 0 {
		return time.Time{}, errors.New("invalid expires_in duration")
	}
	if d > maxSnoozeDuration {
		return time.Time{}, errors.New("suppression duration cannot exceed 7 days")
	}
	return time.Now().Add(d), nil
}

// GetIncidentCorrelations handles GET /v1/incidents/{incident_id}/correlations.
func (h *Handler) GetIncidentCorrelations(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if h.changeCorrelator == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	// Validate workspace ownership
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		incident, err := h.incidents.GetIncident(ctx, incidentID)
		if err != nil {
			h.writeStoreError(w, err, "incident not found")
			return
		}
		if incident.WorkspaceID != wsID {
			writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
			return
		}
	}
	correlations, err := h.changeCorrelator.CorrelateIncident(ctx, incidentID)
	if err != nil {
		h.writeStoreError(w, err, "failed to compute correlations")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": correlations})
}

// GetCascadeAnalysis handles GET /v1/incidents/{incident_id}/cascade.
func (h *Handler) GetCascadeAnalysis(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if h.cascadeEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "cascade analysis not available")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	// Validate workspace ownership
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		incident, err := h.incidents.GetIncident(ctx, incidentID)
		if err != nil {
			h.writeStoreError(w, err, "incident not found")
			return
		}
		if incident.WorkspaceID != wsID {
			writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
			return
		}
	}
	result, err := h.cascadeEngine.FindRootCause(ctx, incidentID)
	if err != nil {
		h.writeStoreError(w, err, "failed to analyze cascade")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

// ListCascadeCorrelations handles GET /v1/correlations/cascades.
func (h *Handler) ListCascadeCorrelations(w http.ResponseWriter, r *http.Request) {
	if h.cascadeEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	correlations, err := h.cascadeEngine.AnalyzeIncidents(ctx)
	if err != nil {
		h.writeStoreError(w, err, "failed to analyze cascades")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": correlations})
}
