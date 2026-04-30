// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package federation implements multi-cluster coordination and cross-region incident correlation.
package federation

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// ClusterInfo represents a registered cluster in the federation.
type ClusterInfo struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspace_id,omitempty"`
	Name          string    `json:"name"`
	Endpoint      string    `json:"endpoint"`
	Region        string    `json:"region"`
	Status        string    `json:"status"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	Version       string    `json:"version"`
}

// ClusterSnapshot represents a point-in-time snapshot from an edge cluster.
type ClusterSnapshot struct {
	ClusterID   string          `json:"cluster_id"`
	Timestamp   time.Time       `json:"timestamp"`
	Queues      []domain.Queue  `json:"queues"`
	Workers     []domain.Worker `json:"workers"`
	Incidents   []domain.Incident `json:"incidents"`
	VectorClock map[string]int64  `json:"vector_clock"`
}

// FederatedIncident wraps an incident with cluster context.
type FederatedIncident struct {
	domain.Incident
	ClusterID   string `json:"cluster_id"`
	ClusterName string `json:"cluster_name"`
}

// Hub is the central federation hub that aggregates snapshots from edge instances.
type Hub struct {
	mu           sync.RWMutex
	clusters     map[string]*ClusterInfo
	snapshots    map[string]*ClusterSnapshot
	vectorClocks map[string]map[string]int64
	heartbeatTTL time.Duration
}

// NewHub creates a new federation hub.
func NewHub() *Hub {
	return &Hub{
		clusters:     make(map[string]*ClusterInfo),
		snapshots:    make(map[string]*ClusterSnapshot),
		vectorClocks: make(map[string]map[string]int64),
		heartbeatTTL: 30 * time.Second,
	}
}

// RegisterCluster registers an edge cluster with the hub.
func (h *Hub) RegisterCluster(cluster ClusterInfo) error {
	if cluster.ID == "" {
		return fmt.Errorf("federation: cluster ID is required")
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	cluster.Status = "connected"
	cluster.LastHeartbeat = time.Now().UTC()
	h.clusters[cluster.ID] = &cluster
	h.vectorClocks[cluster.ID] = make(map[string]int64)
	return nil
}

// RemoveCluster removes a cluster from the federation.
func (h *Hub) RemoveCluster(clusterID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.clusters[clusterID]; !ok {
		return fmt.Errorf("federation: cluster %s not found", clusterID)
	}
	delete(h.clusters, clusterID)
	delete(h.snapshots, clusterID)
	delete(h.vectorClocks, clusterID)
	return nil
}

// Heartbeat updates the heartbeat timestamp for a cluster.
func (h *Hub) Heartbeat(clusterID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	cluster, ok := h.clusters[clusterID]
	if !ok {
		return fmt.Errorf("federation: cluster %s not found", clusterID)
	}
	cluster.LastHeartbeat = time.Now().UTC()
	cluster.Status = "connected"
	return nil
}

// PushSnapshot receives a snapshot from an edge cluster.
func (h *Hub) PushSnapshot(snapshot ClusterSnapshot) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	cluster, ok := h.clusters[snapshot.ClusterID]
	if !ok {
		return fmt.Errorf("federation: cluster %s not registered", snapshot.ClusterID)
	}

	// Last-write-wins conflict resolution with vector clocks
	if existing, ok := h.snapshots[snapshot.ClusterID]; ok {
		if !h.isNewer(snapshot.VectorClock, existing.VectorClock) {
			return nil // Stale snapshot, skip
		}
	}

	h.snapshots[snapshot.ClusterID] = &snapshot
	h.vectorClocks[snapshot.ClusterID] = snapshot.VectorClock
	cluster.LastHeartbeat = time.Now().UTC()
	cluster.Status = "connected"
	return nil
}

// PullSnapshot returns the latest snapshot for a cluster.
func (h *Hub) PullSnapshot(clusterID string) (*ClusterSnapshot, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	snap, ok := h.snapshots[clusterID]
	if !ok {
		return nil, fmt.Errorf("federation: no snapshot for cluster %s", clusterID)
	}
	return snap, nil
}

// ListClusters returns all registered clusters with status.
func (h *Hub) ListClusters() []ClusterInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()

	result := make([]ClusterInfo, 0, len(h.clusters))
	now := time.Now().UTC()
	for _, c := range h.clusters {
		info := *c
		if now.Sub(c.LastHeartbeat) > h.heartbeatTTL {
			info.Status = "disconnected"
		}
		result = append(result, info)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

// GetCluster returns details for a specific cluster.
func (h *Hub) GetCluster(clusterID string) (ClusterInfo, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	c, ok := h.clusters[clusterID]
	if !ok {
		return ClusterInfo{}, false
	}
	info := *c
	if time.Since(c.LastHeartbeat) > h.heartbeatTTL {
		info.Status = "disconnected"
	}
	return info, true
}

// AggregatedQueues returns queues from all clusters.
func (h *Hub) AggregatedQueues() []domain.Queue {
	h.mu.RLock()
	defer h.mu.RUnlock()

	var all []domain.Queue
	for _, snap := range h.snapshots {
		all = append(all, snap.Queues...)
	}
	return all
}

// AggregatedIncidents returns incidents from all clusters with cluster context.
func (h *Hub) AggregatedIncidents() []FederatedIncident {
	h.mu.RLock()
	defer h.mu.RUnlock()

	var all []FederatedIncident
	for clusterID, snap := range h.snapshots {
		clusterName := clusterID
		if c, ok := h.clusters[clusterID]; ok {
			clusterName = c.Name
		}
		for _, inc := range snap.Incidents {
			all = append(all, FederatedIncident{
				Incident:    inc,
				ClusterID:   clusterID,
				ClusterName: clusterName,
			})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].FirstSeenAt.After(all[j].FirstSeenAt) })
	return all
}

// GlobalHealth returns aggregate health status across all clusters.
func (h *Hub) GlobalHealth() map[string]any {
	clusters := h.ListClusters()
	connected := 0
	disconnected := 0
	totalQueues := 0
	totalIncidents := 0

	for _, c := range clusters {
		if c.Status == "connected" {
			connected++
		} else {
			disconnected++
		}
	}

	h.mu.RLock()
	for _, snap := range h.snapshots {
		totalQueues += len(snap.Queues)
		totalIncidents += len(snap.Incidents)
	}
	h.mu.RUnlock()

	return map[string]any{
		"total_clusters":   len(clusters),
		"connected":        connected,
		"disconnected":     disconnected,
		"total_queues":     totalQueues,
		"total_incidents":  totalIncidents,
	}
}

func (h *Hub) isNewer(incoming, existing map[string]int64) bool {
	for key, val := range incoming {
		if existVal, ok := existing[key]; ok && val <= existVal {
			return false
		}
	}
	return true
}

// MarshalSnapshot serializes a ClusterSnapshot to JSON.
func MarshalSnapshot(snap ClusterSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// UnmarshalSnapshot deserializes a ClusterSnapshot from JSON.
func UnmarshalSnapshot(data []byte) (*ClusterSnapshot, error) {
	var snap ClusterSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("federation: unmarshal snapshot: %w", err)
	}
	return &snap, nil
}

// MonitorClusters periodically checks cluster health.
func (h *Hub) MonitorClusters(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.mu.Lock()
			now := time.Now().UTC()
			for _, c := range h.clusters {
				if now.Sub(c.LastHeartbeat) > h.heartbeatTTL {
					if c.Status != "disconnected" {
						c.Status = "disconnected"
						slog.Warn("cluster disconnected", "cluster_id", c.ID, "name", c.Name)
					}
				}
			}
			h.mu.Unlock()
		}
	}
}
