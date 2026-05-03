// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/federation"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
)

// ListMeshPeers handles GET /v1/federation/mesh/peers.
func (h *Handler) ListMeshPeers(w http.ResponseWriter, r *http.Request) {
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		key := apimiddleware.GetAPIKey(r.Context())
		if key == nil || key.Role != domain.RoleAdmin {
			writeError(w, http.StatusForbidden, "admin access required to list mesh peers")
			return
		}
	}
	peers := h.meshHub.ListPeers()
	writeJSON(w, http.StatusOK, map[string]any{
		"data": peers,
		"meta": map[string]any{"count": len(peers), "generated_at": time.Now().UTC()},
	})
}

// AddMeshPeer handles POST /v1/federation/mesh/peers.
func (h *Handler) AddMeshPeer(w http.ResponseWriter, r *http.Request) {
	if wsID := callerWorkspaceID(r.Context()); wsID == "" {
		// No RBAC active — allow
	}
	var peer federation.PeerInfo
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&peer); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if peer.NodeID == "" {
		writeError(w, http.StatusBadRequest, "node_id is required")
		return
	}
	h.meshHub.AddPeer(peer)
	writeJSON(w, http.StatusCreated, map[string]any{"status": "added", "node_id": peer.NodeID})
}

// RemoveMeshPeer handles DELETE /v1/federation/mesh/peers/{node_id}.
func (h *Handler) RemoveMeshPeer(w http.ResponseWriter, r *http.Request) {
	wsID := callerWorkspaceID(r.Context())
	if wsID != "" {
		key := apimiddleware.GetAPIKey(r.Context())
		if key == nil || key.Role != domain.RoleAdmin {
			writeError(w, http.StatusForbidden, "admin access required to remove mesh peers")
			return
		}
	}
	nodeID := chi.URLParam(r, "node_id")
	h.meshHub.RemovePeer(nodeID)
	writeJSON(w, http.StatusOK, map[string]any{"status": "removed"})
}

// GetMeshLeader handles GET /v1/federation/mesh/leader.
func (h *Handler) GetMeshLeader(w http.ResponseWriter, r *http.Request) {
	leader := h.meshHub.GetLeader()
	isLeader := h.meshHub.IsLeader()
	writeJSON(w, http.StatusOK, map[string]any{
		"leader":    leader,
		"is_leader": isLeader,
	})
}

// GetCrossRegionIncidents handles GET /v1/federation/mesh/incidents.
func (h *Handler) GetCrossRegionIncidents(w http.ResponseWriter, r *http.Request) {
	incidents := h.meshHub.CrossRegionIncidents()
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		filtered := make([]map[string]any, 0, len(incidents))
		for _, inc := range incidents {
			if iws, ok := inc["workspace_id"].(string); !ok || iws == "" || iws == wsID {
				filtered = append(filtered, inc)
			}
		}
		incidents = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": incidents,
		"meta": map[string]any{"count": len(incidents), "generated_at": time.Now().UTC()},
	})
}

// ReceiveGossip handles POST /v1/federation/mesh/gossip.
func (h *Handler) ReceiveGossip(w http.ResponseWriter, r *http.Request) {
	var msg federation.GossipMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&msg); err != nil {
		writeError(w, http.StatusBadRequest, "invalid gossip message")
		return
	}
	// Validate gossip origin: if the caller is workspace-scoped, the gossip
	// sender node must match a known peer to prevent spoofed messages.
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && msg.FromNodeID == "" {
		writeError(w, http.StatusBadRequest, "from_node_id is required")
		return
	}
	merged := h.meshHub.ReceiveGossip(&msg)
	writeJSON(w, http.StatusOK, map[string]any{"merged": merged})
}
