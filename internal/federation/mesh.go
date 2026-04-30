// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package federation

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"
)

// CRDTOperation represents a CRDT state change.
type CRDTOperation struct {
	Key       string    `json:"key"`
	Value     any       `json:"value"`
	Timestamp time.Time `json:"timestamp"`
	NodeID    string    `json:"node_id"`
	Counter   uint64    `json:"counter"`
}

// LWWRegister implements a Last-Writer-Wins register CRDT.
type LWWRegister struct {
	Key       string    `json:"key"`
	Value     any       `json:"value"`
	Timestamp time.Time `json:"timestamp"`
	NodeID    string    `json:"node_id"`
}

// IncidentCRDT wraps incident state as a CRDT for conflict-free replication.
type IncidentCRDT struct {
	IncidentID string                  `json:"incident_id"`
	Fields     map[string]*LWWRegister `json:"fields"`
}

// CRDTStore manages CRDT state for active-active replication.
type CRDTStore struct {
	mu        sync.RWMutex
	incidents map[string]*IncidentCRDT
	slos      map[string]*LWWRegister
	config    map[string]*LWWRegister
	nodeID    string
	counter   uint64
}

// NewCRDTStore creates a new CRDT store for the given node.
func NewCRDTStore(nodeID string) *CRDTStore {
	return &CRDTStore{
		incidents: make(map[string]*IncidentCRDT),
		slos:      make(map[string]*LWWRegister),
		config:    make(map[string]*LWWRegister),
		nodeID:    nodeID,
	}
}

// SetIncidentField sets a field on an incident using LWW semantics.
func (cs *CRDTStore) SetIncidentField(incidentID, field string, value any) CRDTOperation {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	cs.counter++
	now := time.Now().UTC()

	ic, ok := cs.incidents[incidentID]
	if !ok {
		ic = &IncidentCRDT{
			IncidentID: incidentID,
			Fields:     make(map[string]*LWWRegister),
		}
		cs.incidents[incidentID] = ic
	}

	existing, exists := ic.Fields[field]
	if !exists || now.After(existing.Timestamp) ||
		(now.Equal(existing.Timestamp) && cs.nodeID > existing.NodeID) {
		ic.Fields[field] = &LWWRegister{
			Key:       field,
			Value:     value,
			Timestamp: now,
			NodeID:    cs.nodeID,
		}
	}

	return CRDTOperation{
		Key:       fmt.Sprintf("incident:%s:%s", incidentID, field),
		Value:     value,
		Timestamp: now,
		NodeID:    cs.nodeID,
		Counter:   cs.counter,
	}
}

// MergeOperation merges a remote CRDT operation into local state.
func (cs *CRDTStore) MergeOperation(op CRDTOperation) bool {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	// Parse operation key to determine type (format: "kind:id:field")
	parts := strings.SplitN(op.Key, ":", 3)
	if len(parts) < 2 {
		return false
	}
	kind := parts[0]
	id := parts[1]
	field := ""
	if len(parts) >= 3 {
		field = parts[2]
	}

	switch kind {
	case "incident":
		ic, ok := cs.incidents[id]
		if !ok {
			ic = &IncidentCRDT{
				IncidentID: id,
				Fields:     make(map[string]*LWWRegister),
			}
			cs.incidents[id] = ic
		}
		existing, exists := ic.Fields[field]
		if !exists || op.Timestamp.After(existing.Timestamp) ||
			(op.Timestamp.Equal(existing.Timestamp) && op.NodeID > existing.NodeID) {
			ic.Fields[field] = &LWWRegister{
				Key:       field,
				Value:     op.Value,
				Timestamp: op.Timestamp,
				NodeID:    op.NodeID,
			}
			return true
		}
	case "slo":
		existing, exists := cs.slos[id]
		if !exists || op.Timestamp.After(existing.Timestamp) {
			cs.slos[id] = &LWWRegister{
				Key:       id,
				Value:     op.Value,
				Timestamp: op.Timestamp,
				NodeID:    op.NodeID,
			}
			return true
		}
	case "config":
		existing, exists := cs.config[id]
		if !exists || op.Timestamp.After(existing.Timestamp) {
			cs.config[id] = &LWWRegister{
				Key:       id,
				Value:     op.Value,
				Timestamp: op.Timestamp,
				NodeID:    op.NodeID,
			}
			return true
		}
	}

	return false
}

// GetIncident returns the merged incident state.
func (cs *CRDTStore) GetIncident(incidentID string) (map[string]any, bool) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	ic, ok := cs.incidents[incidentID]
	if !ok {
		return nil, false
	}
	result := make(map[string]any, len(ic.Fields))
	for k, v := range ic.Fields {
		result[k] = v.Value
	}
	return result, true
}

// PeerInfo represents a node in the federation mesh.
type PeerInfo struct {
	NodeID    string    `json:"node_id"`
	Endpoint  string    `json:"endpoint"`
	Region    string    `json:"region"`
	JoinedAt  time.Time `json:"joined_at"`
	LastSeen  time.Time `json:"last_seen"`
	IsLeader  bool      `json:"is_leader"`
}

// GossipMessage carries state synchronization data between peers.
type GossipMessage struct {
	FromNodeID string          `json:"from_node_id"`
	Type       string          `json:"type"` // "sync", "join", "leave", "heartbeat"
	Operations []CRDTOperation `json:"operations,omitempty"`
	PeerList   []PeerInfo      `json:"peer_list,omitempty"`
	Timestamp  time.Time       `json:"timestamp"`
}

// MeshHub implements active-active federation with CRDT state and gossip.
type MeshHub struct {
	mu           sync.RWMutex
	nodeID       string
	region       string
	peers        map[string]*PeerInfo
	crdtStore    *CRDTStore
	pendingOps   []CRDTOperation
	leaderID     string
	leaderExpiry time.Time
	gossipFanout int
	syncLatency  time.Duration
}

// NewMeshHub creates a new active-active mesh federation hub.
func NewMeshHub(nodeID, region string) *MeshHub {
	return &MeshHub{
		nodeID:       nodeID,
		region:       region,
		peers:        make(map[string]*PeerInfo),
		crdtStore:    NewCRDTStore(nodeID),
		pendingOps:   make([]CRDTOperation, 0),
		gossipFanout: 3,
		syncLatency:  500 * time.Millisecond,
	}
}

// Join adds this node to the mesh.
func (mh *MeshHub) Join(endpoint string) *PeerInfo {
	mh.mu.Lock()
	defer mh.mu.Unlock()

	self := &PeerInfo{
		NodeID:   mh.nodeID,
		Endpoint: endpoint,
		Region:   mh.region,
		JoinedAt: time.Now().UTC(),
		LastSeen: time.Now().UTC(),
	}
	mh.peers[mh.nodeID] = self
	return self
}

// AddPeer registers a remote peer.
func (mh *MeshHub) AddPeer(peer PeerInfo) {
	mh.mu.Lock()
	defer mh.mu.Unlock()
	peer.LastSeen = time.Now().UTC()
	mh.peers[peer.NodeID] = &peer
}

// RemovePeer removes a peer from the mesh.
func (mh *MeshHub) RemovePeer(nodeID string) {
	mh.mu.Lock()
	defer mh.mu.Unlock()
	delete(mh.peers, nodeID)
}

// ListPeers returns all known peers.
func (mh *MeshHub) ListPeers() []PeerInfo {
	mh.mu.RLock()
	defer mh.mu.RUnlock()

	result := make([]PeerInfo, 0, len(mh.peers))
	for _, p := range mh.peers {
		result = append(result, *p)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].NodeID < result[j].NodeID })
	return result
}

// PrepareGossipSync creates a gossip message with pending operations.
func (mh *MeshHub) PrepareGossipSync() *GossipMessage {
	mh.mu.Lock()
	defer mh.mu.Unlock()

	msg := &GossipMessage{
		FromNodeID: mh.nodeID,
		Type:       "sync",
		Operations: make([]CRDTOperation, len(mh.pendingOps)),
		Timestamp:  time.Now().UTC(),
	}
	copy(msg.Operations, mh.pendingOps)
	mh.pendingOps = mh.pendingOps[:0]

	// Include peer list for discovery
	msg.PeerList = mh.peerListLocked()
	return msg
}

// ReceiveGossip processes an incoming gossip message.
func (mh *MeshHub) ReceiveGossip(msg *GossipMessage) int {
	if msg == nil {
		return 0
	}

	// Update peer info
	mh.mu.Lock()
	if peer, ok := mh.peers[msg.FromNodeID]; ok {
		peer.LastSeen = time.Now().UTC()
	}

	// Merge peer list for discovery
	for _, p := range msg.PeerList {
		if _, exists := mh.peers[p.NodeID]; !exists && p.NodeID != mh.nodeID {
			mh.peers[p.NodeID] = &PeerInfo{
				NodeID:   p.NodeID,
				Endpoint: p.Endpoint,
				Region:   p.Region,
				JoinedAt: p.JoinedAt,
				LastSeen: time.Now().UTC(),
			}
		}
	}
	mh.mu.Unlock()

	// Merge operations
	merged := 0
	for _, op := range msg.Operations {
		if mh.crdtStore.MergeOperation(op) {
			merged++
		}
	}

	return merged
}

// SetIncidentField updates an incident field and queues the operation for sync.
func (mh *MeshHub) SetIncidentField(incidentID, field string, value any) {
	op := mh.crdtStore.SetIncidentField(incidentID, field, value)
	mh.mu.Lock()
	mh.pendingOps = append(mh.pendingOps, op)
	mh.mu.Unlock()
}

// GetIncident returns the CRDT-merged incident state.
func (mh *MeshHub) GetIncident(incidentID string) (map[string]any, bool) {
	return mh.crdtStore.GetIncident(incidentID)
}

// SelectGossipTargets chooses random peers for gossip fanout.
func (mh *MeshHub) SelectGossipTargets() []PeerInfo {
	mh.mu.RLock()
	defer mh.mu.RUnlock()

	var others []PeerInfo
	for _, p := range mh.peers {
		if p.NodeID != mh.nodeID {
			others = append(others, *p)
		}
	}

	if len(others) <= mh.gossipFanout {
		return others
	}

	// Shuffle and take fanout count
	rand.Shuffle(len(others), func(i, j int) {
		others[i], others[j] = others[j], others[i]
	})
	return others[:mh.gossipFanout]
}

// ElectLeader performs simple leader election (highest node ID wins).
func (mh *MeshHub) ElectLeader() string {
	mh.mu.Lock()
	defer mh.mu.Unlock()

	var candidates []string
	now := time.Now().UTC()
	for id, p := range mh.peers {
		if now.Sub(p.LastSeen) < 30*time.Second {
			candidates = append(candidates, id)
		}
	}
	if len(candidates) == 0 {
		mh.leaderID = mh.nodeID
		return mh.nodeID
	}

	sort.Strings(candidates)
	mh.leaderID = candidates[len(candidates)-1]
	mh.leaderExpiry = now.Add(30 * time.Second)

	// Update leader flag
	for _, p := range mh.peers {
		p.IsLeader = p.NodeID == mh.leaderID
	}

	return mh.leaderID
}

// IsLeader returns whether this node is the current leader.
func (mh *MeshHub) IsLeader() bool {
	mh.mu.RLock()
	defer mh.mu.RUnlock()
	return mh.leaderID == mh.nodeID
}

// GetLeader returns the current leader node ID.
func (mh *MeshHub) GetLeader() string {
	mh.mu.RLock()
	defer mh.mu.RUnlock()
	return mh.leaderID
}

// CrossRegionIncidents correlates incidents across regions.
func (mh *MeshHub) CrossRegionIncidents() []map[string]any {
	cs := mh.crdtStore
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	var result []map[string]any
	for id, ic := range cs.incidents {
		entry := map[string]any{"incident_id": id}
		for k, v := range ic.Fields {
			entry[k] = v.Value
		}
		result = append(result, entry)
	}
	return result
}

// RunGossipLoop starts the periodic gossip synchronization loop.
func (mh *MeshHub) RunGossipLoop(ctx context.Context, sendFn func(peer PeerInfo, msg *GossipMessage) error) {
	ticker := time.NewTicker(mh.syncLatency)
	defer ticker.Stop()

	leaderTicker := time.NewTicker(10 * time.Second)
	defer leaderTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			msg := mh.PrepareGossipSync()
			if len(msg.Operations) == 0 && len(msg.PeerList) <= 1 {
				continue
			}
			targets := mh.SelectGossipTargets()
			for _, target := range targets {
				if err := sendFn(target, msg); err != nil {
					slog.Error("gossip send failed", "target", target.NodeID, "error", err)
				}
			}
		case <-leaderTicker.C:
			mh.ElectLeader()
		}
	}
}

// MarshalGossipMessage serializes a gossip message.
func MarshalGossipMessage(msg *GossipMessage) ([]byte, error) {
	return json.Marshal(msg)
}

// UnmarshalGossipMessage deserializes a gossip message.
func UnmarshalGossipMessage(data []byte) (*GossipMessage, error) {
	var msg GossipMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, fmt.Errorf("federation: unmarshal gossip: %w", err)
	}
	return &msg, nil
}

func (mh *MeshHub) peerListLocked() []PeerInfo {
	result := make([]PeerInfo, 0, len(mh.peers))
	for _, p := range mh.peers {
		result = append(result, *p)
	}
	return result
}
