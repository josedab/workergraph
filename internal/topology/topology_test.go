// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package topology_test

import (
	"context"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
	"github.com/workergraph/workergraph/internal/topology"
)

func TestBuilder_Build(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()

	// Seed data
	store.UpsertQueue(ctx, domain.Queue{
		ID: "q1", Name: "emails", Technology: domain.TechnologyBullMQ,
		Status: domain.QueueStatusHealthy, BacklogDepth: 5,
	})
	store.UpsertQueue(ctx, domain.Queue{
		ID: "q2", Name: "payments", Technology: domain.TechnologySidekiq,
		Status: domain.QueueStatusDegraded, BacklogDepth: 25,
	})

	store.UpsertWorkerPool(ctx, domain.WorkerPool{
		ID: "pool1", Service: "email-workers", Technology: domain.TechnologyBullMQ,
		DesiredCapacity: 5, ActualCapacity: 4, Status: domain.WorkerPoolStatus("healthy"),
	})

	store.UpsertWorker(ctx, domain.Worker{
		ID: "w1", PoolID: "pool1", Host: "worker-1.local",
		Technology: domain.TechnologyBullMQ, Status: domain.WorkerStatusBusy, Occupancy: 0.75,
	})
	store.UpsertWorker(ctx, domain.Worker{
		ID: "w2", PoolID: "pool1", Host: "worker-2.local",
		Technology: domain.TechnologyBullMQ, Status: domain.WorkerStatusIdle, Occupancy: 0.1,
	})

	store.UpsertIncident(ctx, domain.Incident{
		ID: "inc1", IncType: domain.IncidentType("backlog_spike"),
		Severity: domain.IncidentSeverity("sev2"), Status: domain.IncidentStatus("active"),
		QueueIDs: []string{"q2"},
	})

	builder := topology.NewBuilder(store, store, store, store)
	graph, err := builder.Build(ctx)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	if graph.Summary.TotalQueues != 2 {
		t.Errorf("expected 2 queues, got %d", graph.Summary.TotalQueues)
	}
	if graph.Summary.TotalWorkers != 2 {
		t.Errorf("expected 2 workers, got %d", graph.Summary.TotalWorkers)
	}
	if graph.Summary.HealthyQueues != 1 {
		t.Errorf("expected 1 healthy queue, got %d", graph.Summary.HealthyQueues)
	}
	if graph.Summary.DegradedQueues != 1 {
		t.Errorf("expected 1 degraded queue, got %d", graph.Summary.DegradedQueues)
	}
	if graph.Summary.ActiveIncidents != 1 {
		t.Errorf("expected 1 active incident, got %d", graph.Summary.ActiveIncidents)
	}

	// Check nodes
	nodeTypes := map[topology.NodeType]int{}
	for _, n := range graph.Nodes {
		nodeTypes[n.Type]++
		if n.Position == nil {
			t.Errorf("node %s has no position", n.ID)
		}
		if n.Data == nil {
			t.Errorf("node %s has no data", n.ID)
		}
	}

	if nodeTypes[topology.NodeTypeQueue] != 2 {
		t.Errorf("expected 2 queue nodes, got %d", nodeTypes[topology.NodeTypeQueue])
	}
	if nodeTypes[topology.NodeTypeWorker] != 2 {
		t.Errorf("expected 2 worker nodes, got %d", nodeTypes[topology.NodeTypeWorker])
	}
	if nodeTypes[topology.NodeTypeWorkerPool] != 1 {
		t.Errorf("expected 1 pool node, got %d", nodeTypes[topology.NodeTypeWorkerPool])
	}
	if nodeTypes[topology.NodeTypeIncident] != 1 {
		t.Errorf("expected 1 incident node, got %d", nodeTypes[topology.NodeTypeIncident])
	}

	// Check edges
	if len(graph.Edges) < 3 {
		t.Errorf("expected at least 3 edges, got %d", len(graph.Edges))
	}

	edgeTypes := map[string]int{}
	for _, e := range graph.Edges {
		edgeTypes[e.EdgeType]++
	}

	if edgeTypes["pool_worker"] != 2 {
		t.Errorf("expected 2 pool_worker edges, got %d", edgeTypes["pool_worker"])
	}
	if edgeTypes["incident_queue"] != 1 {
		t.Errorf("expected 1 incident_queue edge, got %d", edgeTypes["incident_queue"])
	}
}

func TestBuilder_EmptyStore(t *testing.T) {
	store := memory.NewStore()
	builder := topology.NewBuilder(store, store, store, store)

	graph, err := builder.Build(context.Background())
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	if len(graph.Nodes) != 0 {
		t.Errorf("expected 0 nodes, got %d", len(graph.Nodes))
	}
	if len(graph.Edges) != 0 {
		t.Errorf("expected 0 edges, got %d", len(graph.Edges))
	}
}
