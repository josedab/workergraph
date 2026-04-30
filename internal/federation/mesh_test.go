// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package federation

import (
	"testing"
	"time"
)

func TestCRDTStore_SetAndGet(t *testing.T) {
	store := NewCRDTStore("node-1")
	store.SetIncidentField("inc-1", "status", "investigating")
	store.SetIncidentField("inc-1", "severity", "sev2")

	result, ok := store.GetIncident("inc-1")
	if !ok {
		t.Fatal("expected incident to exist")
	}
	if result["status"] != "investigating" {
		t.Fatalf("expected status=investigating, got %v", result["status"])
	}
	if result["severity"] != "sev2" {
		t.Fatalf("expected severity=sev2, got %v", result["severity"])
	}
}

func TestCRDTStore_MergeOperation(t *testing.T) {
	store := NewCRDTStore("node-1")
	store.SetIncidentField("inc-1", "status", "active")

	// Merge a newer operation from another node
	op := CRDTOperation{
		Key:       "incident:inc-1:status",
		Value:     "resolved",
		Timestamp: time.Now().UTC().Add(1 * time.Second),
		NodeID:    "node-2",
		Counter:   1,
	}

	merged := store.MergeOperation(op)
	if !merged {
		t.Fatal("expected operation to be merged")
	}

	result, _ := store.GetIncident("inc-1")
	if result["status"] != "resolved" {
		t.Fatalf("expected status=resolved after merge, got %v", result["status"])
	}
}

func TestCRDTStore_MergeOlderRejected(t *testing.T) {
	store := NewCRDTStore("node-1")
	store.SetIncidentField("inc-1", "status", "resolved")

	// Try to merge an older operation
	op := CRDTOperation{
		Key:       "incident:inc-1:status",
		Value:     "active",
		Timestamp: time.Now().UTC().Add(-1 * time.Hour),
		NodeID:    "node-2",
		Counter:   1,
	}

	merged := store.MergeOperation(op)
	if merged {
		t.Fatal("expected stale operation to be rejected")
	}

	result, _ := store.GetIncident("inc-1")
	if result["status"] != "resolved" {
		t.Fatal("status should remain resolved")
	}
}

func TestMeshHub_PeerManagement(t *testing.T) {
	hub := NewMeshHub("node-1", "us-east-1")
	hub.Join("https://node1.example.com")

	hub.AddPeer(PeerInfo{
		NodeID:   "node-2",
		Endpoint: "https://node2.example.com",
		Region:   "eu-west-1",
	})

	peers := hub.ListPeers()
	if len(peers) != 2 {
		t.Fatalf("expected 2 peers, got %d", len(peers))
	}

	hub.RemovePeer("node-2")
	peers = hub.ListPeers()
	if len(peers) != 1 {
		t.Fatalf("expected 1 peer after removal, got %d", len(peers))
	}
}

func TestMeshHub_GossipSync(t *testing.T) {
	hub1 := NewMeshHub("node-1", "us-east-1")
	hub1.Join("https://node1.example.com")

	hub2 := NewMeshHub("node-2", "eu-west-1")
	hub2.Join("https://node2.example.com")

	// Hub1 adds peer info for hub2
	hub1.AddPeer(PeerInfo{NodeID: "node-2", Endpoint: "https://node2.example.com", Region: "eu-west-1"})
	hub2.AddPeer(PeerInfo{NodeID: "node-1", Endpoint: "https://node1.example.com", Region: "us-east-1"})

	// Hub1 makes a change
	hub1.SetIncidentField("inc-1", "status", "active")
	hub1.SetIncidentField("inc-1", "severity", "sev1")

	// Prepare gossip message from hub1
	msg := hub1.PrepareGossipSync()
	if len(msg.Operations) != 2 {
		t.Fatalf("expected 2 operations, got %d", len(msg.Operations))
	}

	// Hub2 receives gossip
	merged := hub2.ReceiveGossip(msg)
	if merged != 2 {
		t.Fatalf("expected 2 merged operations, got %d", merged)
	}

	// Verify hub2 has the data
	result, ok := hub2.GetIncident("inc-1")
	if !ok {
		t.Fatal("expected incident on hub2")
	}
	if result["status"] != "active" {
		t.Fatalf("expected status=active on hub2, got %v", result["status"])
	}
}

func TestMeshHub_LeaderElection(t *testing.T) {
	hub := NewMeshHub("node-1", "us-east-1")
	hub.Join("https://node1.example.com")
	hub.AddPeer(PeerInfo{NodeID: "node-2", Endpoint: "https://node2.example.com", Region: "eu-west-1"})
	hub.AddPeer(PeerInfo{NodeID: "node-3", Endpoint: "https://node3.example.com", Region: "ap-southeast-1"})

	leader := hub.ElectLeader()
	if leader != "node-3" {
		t.Fatalf("expected node-3 as leader (highest ID), got %s", leader)
	}
}

func TestMeshHub_PeerDiscoveryViaGossip(t *testing.T) {
	hub1 := NewMeshHub("node-1", "us-east-1")
	hub1.Join("https://node1.example.com")

	hub2 := NewMeshHub("node-2", "eu-west-1")
	hub2.Join("https://node2.example.com")
	hub2.AddPeer(PeerInfo{NodeID: "node-3", Endpoint: "https://node3.example.com", Region: "ap-southeast-1"})

	// Hub1 doesn't know about node-3 yet
	peers1 := hub1.ListPeers()
	if len(peers1) != 1 {
		t.Fatalf("hub1 should only know about itself, got %d peers", len(peers1))
	}

	// Hub2 sends gossip with peer list
	msg := hub2.PrepareGossipSync()
	hub1.ReceiveGossip(msg)

	// Now hub1 should discover node-2 and node-3
	peers1 = hub1.ListPeers()
	if len(peers1) != 3 {
		t.Fatalf("hub1 should know about 3 peers after gossip, got %d", len(peers1))
	}
}
