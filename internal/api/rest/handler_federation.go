// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"log/slog"
	"net/http"

	"github.com/workergraph/workergraph/internal/federation"
)

// ListFederationClusters handles GET /v1/federation/clusters.
func (h *Handler) ListFederationClusters(w http.ResponseWriter, r *http.Request) {
	if h.federationHub == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	all := h.federationHub.ListClusters()
	wsID := callerWorkspaceID(r.Context())
	if wsID != "" {
		filtered := make([]federation.ClusterInfo, 0, len(all))
		for _, c := range all {
			if c.WorkspaceID == wsID {
				filtered = append(filtered, c)
			}
		}
		all = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": all})
}

// RegisterFederationCluster handles POST /v1/federation/clusters.
func (h *Handler) RegisterFederationCluster(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if h.federationHub == nil {
		writeError(w, http.StatusServiceUnavailable, "federation not enabled")
		return
	}
	var req federation.ClusterInfo
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ID == "" {
		req.ID = newID("cluster")
	}
	req.WorkspaceID = callerWorkspaceID(r.Context())
	if err := h.federationHub.RegisterCluster(req); err != nil {
		slog.Error("federation cluster registration failed", "error", err)
		writeError(w, http.StatusBadRequest, "cluster registration failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": req})
}

// PushFederationSnapshot handles POST /v1/federation/snapshots.
func (h *Handler) PushFederationSnapshot(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if h.federationHub == nil {
		writeError(w, http.StatusServiceUnavailable, "federation not enabled")
		return
	}
	var snap federation.ClusterSnapshot
	if err := readJSON(r, &snap); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if snap.ClusterID == "" {
		writeError(w, http.StatusBadRequest, "cluster_id is required")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		if cluster, ok := h.federationHub.GetCluster(snap.ClusterID); !ok || cluster.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "cluster not found")
			return
		}
	}
	if err := h.federationHub.PushSnapshot(snap); err != nil {
		slog.Error("federation snapshot push failed", "error", err)
		writeError(w, http.StatusBadRequest, "snapshot push failed")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "accepted"})
}

// FederationHeartbeat handles POST /v1/federation/heartbeat.
func (h *Handler) FederationHeartbeat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if h.federationHub == nil {
		writeError(w, http.StatusServiceUnavailable, "federation not enabled")
		return
	}
	var req struct {
		ClusterID string `json:"cluster_id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		if cluster, ok := h.federationHub.GetCluster(req.ClusterID); !ok || cluster.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "cluster not found")
			return
		}
	}
	if err := h.federationHub.Heartbeat(req.ClusterID); err != nil {
		writeError(w, http.StatusNotFound, "cluster not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// GetFederationGlobalHealth handles GET /v1/federation/health.
func (h *Handler) GetFederationGlobalHealth(w http.ResponseWriter, r *http.Request) {
	if h.federationHub == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.federationHub.GlobalHealth()})
}

// GetFederationIncidents handles GET /v1/federation/incidents.
func (h *Handler) GetFederationIncidents(w http.ResponseWriter, r *http.Request) {
	if h.federationHub == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	all := h.federationHub.AggregatedIncidents()
	wsID := callerWorkspaceID(r.Context())
	if wsID != "" {
		filtered := make([]federation.FederatedIncident, 0, len(all))
		for _, inc := range all {
			if inc.WorkspaceID == wsID {
				filtered = append(filtered, inc)
			}
		}
		all = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": all})
}
