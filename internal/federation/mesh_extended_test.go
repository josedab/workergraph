// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package federation

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// --- LWWRegister concurrent writer tests ---

func TestLWWRegister_ConcurrentWriters_LatestWins(t *testing.T) {
	t.Parallel()
	cs := NewCRDTStore("node-A")

	// Simulate two writes at different times
	cs.SetIncidentField("inc-1", "status", "open")
	time.Sleep(time.Millisecond) // ensure later timestamp
	cs.SetIncidentField("inc-1", "status", "resolved")

	fields, ok := cs.GetIncident("inc-1")
	if !ok {
		t.Fatal("expected incident to exist")
	}
	if fields["status"] != "resolved" {
		t.Errorf("expected latest value 'resolved', got %v", fields["status"])
	}
}

func TestLWWRegister_TieBreaking_HigherNodeIDWins(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()

	// Node B has higher ID, should win ties
	csA := NewCRDTStore("node-A")
	csB := NewCRDTStore("node-B")

	opA := CRDTOperation{
		Key:       "incident:inc-1:severity",
		Value:     "warning",
		Timestamp: now,
		NodeID:    "node-A",
		Counter:   1,
	}
	opB := CRDTOperation{
		Key:       "incident:inc-1:severity",
		Value:     "critical",
		Timestamp: now, // same timestamp
		NodeID:    "node-B",
		Counter:   1,
	}

	// Apply both ops to node A — node B's value should win
	csA.MergeOperation(opA)
	merged := csA.MergeOperation(opB)
	if !merged {
		t.Error("expected node-B's op to win tie")
	}

	fields, _ := csA.GetIncident("inc-1")
	if fields["severity"] != "critical" {
		t.Errorf("expected critical (from node-B), got %v", fields["severity"])
	}

	// Apply in reverse order to node B — should get same result
	csB.MergeOperation(opB)
	csB.MergeOperation(opA) // should be rejected
	fieldsB, _ := csB.GetIncident("inc-1")
	if fieldsB["severity"] != "critical" {
		t.Errorf("expected critical on node-B too, got %v", fieldsB["severity"])
	}
}

func TestCRDTStore_MergeOperation_Idempotency(t *testing.T) {
	t.Parallel()
	cs := NewCRDTStore("node-A")

	op := CRDTOperation{
		Key:       "incident:inc-1:status",
		Value:     "open",
		Timestamp: time.Now().UTC(),
		NodeID:    "node-B",
		Counter:   1,
	}

	first := cs.MergeOperation(op)
	if !first {
		t.Error("expected first merge to succeed")
	}
	second := cs.MergeOperation(op) // same op again
	if second {
		t.Error("expected second merge of identical op to be no-op")
	}
}

func TestCRDTStore_MergeOperation_SLO(t *testing.T) {
	t.Parallel()
	cs := NewCRDTStore("node-A")

	op := CRDTOperation{
		Key:       "slo:slo-1",
		Value:     "99.9",
		Timestamp: time.Now().UTC(),
		NodeID:    "node-B",
	}
	if !cs.MergeOperation(op) {
		t.Error("expected SLO merge to succeed")
	}

	// Older op should be rejected
	olderOp := CRDTOperation{
		Key:       "slo:slo-1",
		Value:     "99.5",
		Timestamp: op.Timestamp.Add(-time.Hour),
		NodeID:    "node-B",
	}
	if cs.MergeOperation(olderOp) {
		t.Error("expected older SLO merge to be rejected")
	}
}

func TestCRDTStore_MergeOperation_Config(t *testing.T) {
	t.Parallel()
	cs := NewCRDTStore("node-A")

	op := CRDTOperation{
		Key:       "config:poll_interval",
		Value:     "10s",
		Timestamp: time.Now().UTC(),
		NodeID:    "node-B",
	}
	if !cs.MergeOperation(op) {
		t.Error("expected config merge to succeed")
	}
}

func TestCRDTStore_MergeOperation_InvalidKey(t *testing.T) {
	t.Parallel()
	cs := NewCRDTStore("node-A")

	op := CRDTOperation{
		Key:       "invalid", // no colon separator
		Value:     "data",
		Timestamp: time.Now().UTC(),
		NodeID:    "node-B",
	}
	if cs.MergeOperation(op) {
		t.Error("expected invalid key merge to fail")
	}
}

func TestCRDTStore_MergeOperation_UnknownKind(t *testing.T) {
	t.Parallel()
	cs := NewCRDTStore("node-A")

	op := CRDTOperation{
		Key:       "unknown:id:field",
		Value:     "data",
		Timestamp: time.Now().UTC(),
		NodeID:    "node-B",
	}
	if cs.MergeOperation(op) {
		t.Error("expected unknown kind merge to fail")
	}
}

// --- MeshHub gossip sync tests ---

func TestMeshHub_SetIncidentField_ReceiveGossip(t *testing.T) {
	t.Parallel()
	hub1 := NewMeshHub("node-1", "us-east")
	hub2 := NewMeshHub("node-2", "eu-west")

	hub1.Join("node1:8080")
	hub2.Join("node2:8080")

	// Set field on hub1
	hub1.SetIncidentField("inc-1", "status", "open")
	hub1.SetIncidentField("inc-1", "severity", "critical")

	// Prepare gossip from hub1
	gossip := hub1.PrepareGossipSync()
	if len(gossip.Operations) != 2 {
		t.Fatalf("expected 2 ops in gossip, got %d", len(gossip.Operations))
	}

	// Receive on hub2
	merged := hub2.ReceiveGossip(gossip)
	if merged != 2 {
		t.Errorf("expected 2 merged ops, got %d", merged)
	}

	// Verify hub2 has the data
	fields, ok := hub2.GetIncident("inc-1")
	if !ok {
		t.Fatal("expected incident on hub2")
	}
	if fields["status"] != "open" || fields["severity"] != "critical" {
		t.Errorf("unexpected fields: %v", fields)
	}
}

func TestMeshHub_ReceiveGossip_NilMessage(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-1", "us-east")
	merged := hub.ReceiveGossip(nil)
	if merged != 0 {
		t.Errorf("expected 0 merged for nil message, got %d", merged)
	}
}

func TestMeshHub_PrepareGossipSync_ClearsPending(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-1", "us-east")
	hub.Join("node1:8080")

	hub.SetIncidentField("inc-1", "status", "open")
	msg1 := hub.PrepareGossipSync()
	if len(msg1.Operations) != 1 {
		t.Errorf("expected 1 op, got %d", len(msg1.Operations))
	}

	// Second call should have no pending ops
	msg2 := hub.PrepareGossipSync()
	if len(msg2.Operations) != 0 {
		t.Errorf("expected 0 ops after drain, got %d", len(msg2.Operations))
	}
}

// --- Leader election tests ---

func TestMeshHub_LeaderElection_HighestNodeIDWins(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-B", "us-east")
	hub.Join("nodeB:8080")
	hub.AddPeer(PeerInfo{NodeID: "node-A", Endpoint: "nodeA:8080"})
	hub.AddPeer(PeerInfo{NodeID: "node-C", Endpoint: "nodeC:8080"})

	leader := hub.ElectLeader()
	if leader != "node-C" {
		t.Errorf("expected node-C as leader (highest ID), got %q", leader)
	}
}

func TestMeshHub_LeaderElection_ExpiredPeersExcluded(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.Join("nodeA:8080")

	// Add an expired peer
	hub.mu.Lock()
	hub.peers["node-Z"] = &PeerInfo{
		NodeID:   "node-Z",
		LastSeen: time.Now().Add(-60 * time.Second), // expired (>30s)
	}
	hub.mu.Unlock()

	leader := hub.ElectLeader()
	// node-Z should be excluded due to 30s timeout
	if leader != "node-A" {
		t.Errorf("expected node-A as leader (node-Z expired), got %q", leader)
	}
}

func TestMeshHub_LeaderElection_NoPeers(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	// Don't join — no peers at all
	leader := hub.ElectLeader()
	if leader != "node-A" {
		t.Errorf("expected self as leader with no peers, got %q", leader)
	}
}

func TestMeshHub_IsLeader(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.Join("nodeA:8080")
	hub.ElectLeader()

	if !hub.IsLeader() {
		t.Error("expected to be leader when only peer")
	}

	hub.AddPeer(PeerInfo{NodeID: "node-Z", Endpoint: "nodeZ:8080"})
	hub.ElectLeader()
	if hub.IsLeader() {
		t.Error("expected not to be leader when node-Z has higher ID")
	}
}

func TestMeshHub_GetLeader(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.Join("nodeA:8080")
	hub.ElectLeader()

	if hub.GetLeader() != "node-A" {
		t.Errorf("expected leader node-A, got %q", hub.GetLeader())
	}
}

// --- SelectGossipTargets tests ---

func TestMeshHub_SelectGossipTargets_FanoutLimit(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.Join("nodeA:8080")

	// Add 5 peers (more than fanout of 3)
	for i := 0; i < 5; i++ {
		hub.AddPeer(PeerInfo{
			NodeID:   fmt.Sprintf("node-%d", i),
			Endpoint: fmt.Sprintf("node%d:8080", i),
		})
	}

	targets := hub.SelectGossipTargets()
	if len(targets) != 3 {
		t.Errorf("expected fanout of 3, got %d targets", len(targets))
	}

	// Verify self is excluded
	for _, target := range targets {
		if target.NodeID == "node-A" {
			t.Error("self should not be in gossip targets")
		}
	}
}

func TestMeshHub_SelectGossipTargets_FewerThanFanout(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.Join("nodeA:8080")
	hub.AddPeer(PeerInfo{NodeID: "node-B", Endpoint: "nodeB:8080"})

	targets := hub.SelectGossipTargets()
	if len(targets) != 1 {
		t.Errorf("expected 1 target (all peers), got %d", len(targets))
	}
}

func TestMeshHub_SelectGossipTargets_NoPeers(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.Join("nodeA:8080")

	targets := hub.SelectGossipTargets()
	if len(targets) != 0 {
		t.Errorf("expected 0 targets with no other peers, got %d", len(targets))
	}
}

// --- RunGossipLoop tests ---

func TestMeshHub_RunGossipLoop_ContextCancellation(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.Join("nodeA:8080")
	hub.syncLatency = 10 * time.Millisecond // speed up for test

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		hub.RunGossipLoop(ctx, func(_ PeerInfo, _ *GossipMessage) error { return nil })
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunGossipLoop did not exit after context cancellation")
	}
}

// --- Cross-region and serialization tests ---

func TestMeshHub_CrossRegionIncidents(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.SetIncidentField("inc-1", "status", "open")
	hub.SetIncidentField("inc-2", "status", "resolved")

	incidents := hub.CrossRegionIncidents()
	if len(incidents) != 2 {
		t.Errorf("expected 2 cross-region incidents, got %d", len(incidents))
	}
}

func TestGossipMessage_MarshalUnmarshal(t *testing.T) {
	t.Parallel()
	msg := &GossipMessage{
		FromNodeID: "node-A",
		Type:       "sync",
		Operations: []CRDTOperation{
			{Key: "incident:inc-1:status", Value: "open", Timestamp: time.Now().UTC(), NodeID: "node-A"},
		},
		Timestamp: time.Now().UTC(),
	}

	data, err := MarshalGossipMessage(msg)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	parsed, err := UnmarshalGossipMessage(data)
	if err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if parsed.FromNodeID != "node-A" {
		t.Errorf("expected node-A, got %q", parsed.FromNodeID)
	}
	if len(parsed.Operations) != 1 {
		t.Errorf("expected 1 op, got %d", len(parsed.Operations))
	}
}

func TestUnmarshalGossipMessage_InvalidJSON(t *testing.T) {
	t.Parallel()
	_, err := UnmarshalGossipMessage([]byte("not json"))
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

// --- Concurrent thread safety ---

func TestCRDTStore_ConcurrentAccess(t *testing.T) {
	t.Parallel()
	cs := NewCRDTStore("node-A")

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			cs.SetIncidentField(fmt.Sprintf("inc-%d", n%5), "status", fmt.Sprintf("val-%d", n))
			cs.GetIncident(fmt.Sprintf("inc-%d", n%5))
			cs.MergeOperation(CRDTOperation{
				Key:       fmt.Sprintf("incident:inc-%d:status", n%5),
				Value:     fmt.Sprintf("merged-%d", n),
				Timestamp: time.Now().UTC(),
				NodeID:    fmt.Sprintf("node-%d", n),
			})
		}(i)
	}
	wg.Wait()
}

func TestMeshHub_ConcurrentAccess(t *testing.T) {
	t.Parallel()
	hub := NewMeshHub("node-A", "us-east")
	hub.Join("nodeA:8080")

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			hub.SetIncidentField("inc-1", "field", fmt.Sprintf("val-%d", n))
			hub.PrepareGossipSync()
			hub.SelectGossipTargets()
			hub.ElectLeader()
			hub.IsLeader()
			hub.GetLeader()
			hub.CrossRegionIncidents()
		}(i)
	}
	wg.Wait()
}
