// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package topology provides data structures and builders for interactive
// graph visualization of queue → worker → dependency → incident relationships.
package topology

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// NodeType identifies the type of topology node.
type NodeType string

const (
	NodeTypeQueue      NodeType = "queue"
	NodeTypeWorker     NodeType = "worker"
	NodeTypeWorkerPool NodeType = "worker_pool"
	NodeTypeDependency NodeType = "dependency"
	NodeTypeIncident   NodeType = "incident"
)

// Node represents a single node in the topology graph (React Flow compatible).
type Node struct {
	ID       string                 `json:"id"`
	Type     NodeType               `json:"type"`
	Label    string                 `json:"label"`
	Status   string                 `json:"status"`
	Position *Position              `json:"position,omitempty"`
	Data     map[string]interface{} `json:"data"`
}

// Position defines the visual position of a node.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Edge represents a connection between two nodes (React Flow compatible).
type Edge struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	Target   string `json:"target"`
	Label    string `json:"label,omitempty"`
	EdgeType string `json:"type"`
	Animated bool   `json:"animated,omitempty"`
}

// TopologyGraph is the complete graph for visualization.
type TopologyGraph struct {
	Nodes       []Node       `json:"nodes"`
	Edges       []Edge       `json:"edges"`
	GeneratedAt time.Time    `json:"generated_at"`
	Summary     GraphSummary `json:"summary"`
}

// GraphSummary provides aggregate statistics.
type GraphSummary struct {
	TotalQueues     int `json:"total_queues"`
	TotalWorkers    int `json:"total_workers"`
	TotalIncidents  int `json:"total_incidents"`
	HealthyQueues   int `json:"healthy_queues"`
	DegradedQueues  int `json:"degraded_queues"`
	StalledQueues   int `json:"stalled_queues"`
	ActiveIncidents int `json:"active_incidents"`
}

// Builder constructs topology graphs from store data.
type Builder struct {
	queueStore    store.QueueStore
	workerStore   store.WorkerStore
	poolStore     store.WorkerPoolStore
	incidentStore store.IncidentStore
}

// NewBuilder creates a topology builder.
func NewBuilder(
	qs store.QueueStore,
	ws store.WorkerStore,
	ps store.WorkerPoolStore,
	is store.IncidentStore,
) *Builder {
	return &Builder{
		queueStore:    qs,
		workerStore:   ws,
		poolStore:     ps,
		incidentStore: is,
	}
}

// Build constructs the full topology graph.
func (b *Builder) Build(ctx context.Context) (*TopologyGraph, error) {
	graph := &TopologyGraph{GeneratedAt: time.Now().UTC()}

	queues, err := b.queueStore.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("topology: list queues: %w", err)
	}

	pools, err := b.poolStore.ListWorkerPools(ctx)
	if err != nil {
		return nil, fmt.Errorf("topology: list pools: %w", err)
	}

	workers, err := b.workerStore.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		return nil, fmt.Errorf("topology: list workers: %w", err)
	}

	incidents, err := b.incidentStore.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		return nil, fmt.Errorf("topology: list incidents: %w", err)
	}

	// Queue nodes (left column)
	for i, q := range queues {
		graph.Nodes = append(graph.Nodes, Node{
			ID: q.ID, Type: NodeTypeQueue, Label: q.Name, Status: string(q.Status),
			Position: &Position{X: 100, Y: float64(i * 150)},
			Data: map[string]interface{}{
				"technology": string(q.Technology), "environment": q.Environment,
				"backlog_depth": q.BacklogDepth, "risk_score": q.RiskScore, "retry_rate": q.RetryRate,
			},
		})
		graph.Summary.TotalQueues++
		switch q.Status {
		case domain.QueueStatusHealthy:
			graph.Summary.HealthyQueues++
		case domain.QueueStatusDegraded:
			graph.Summary.DegradedQueues++
		case domain.QueueStatusStalled:
			graph.Summary.StalledQueues++
		}
	}

	// Worker pool nodes (middle column)
	for i, pool := range pools {
		graph.Nodes = append(graph.Nodes, Node{
			ID: pool.ID, Type: NodeTypeWorkerPool, Label: pool.Service, Status: string(pool.Status),
			Position: &Position{X: 400, Y: float64(i * 150)},
			Data: map[string]interface{}{
				"technology": string(pool.Technology),
				"desired":    pool.DesiredCapacity, "actual": pool.ActualCapacity,
			},
		})
	}

	// Worker nodes (right column)
	workerIdx := 0
	for _, w := range workers {
		graph.Nodes = append(graph.Nodes, Node{
			ID: w.ID, Type: NodeTypeWorker, Label: w.Host, Status: string(w.Status),
			Position: &Position{X: 700, Y: float64(workerIdx * 100)},
			Data: map[string]interface{}{
				"technology": string(w.Technology), "occupancy": w.Occupancy, "region": w.Region,
			},
		})
		graph.Summary.TotalWorkers++

		// Edge: pool → worker
		if w.PoolID != "" {
			graph.Edges = append(graph.Edges, Edge{
				ID: fmt.Sprintf("pool-%s-w-%s", w.PoolID, w.ID),
				Source: w.PoolID, Target: w.ID, EdgeType: "pool_worker",
			})
		}
		workerIdx++
	}

	// Edges: queue → pool by technology
	for _, q := range queues {
		for _, pool := range pools {
			if q.Technology == pool.Technology {
				graph.Edges = append(graph.Edges, Edge{
					ID: fmt.Sprintf("q-%s-p-%s", q.ID, pool.ID),
					Source: q.ID, Target: pool.ID, EdgeType: "queue_pool", Label: "processes",
				})
			}
		}
	}

	// Incident nodes and edges
	for i, inc := range incidents {
		if inc.Status == domain.IncidentStatus("resolved") {
			continue
		}
		graph.Summary.TotalIncidents++
		if inc.Status == domain.IncidentStatus("active") {
			graph.Summary.ActiveIncidents++
		}

		graph.Nodes = append(graph.Nodes, Node{
			ID: inc.ID, Type: NodeTypeIncident, Label: string(inc.IncType), Status: string(inc.Status),
			Position: &Position{X: 100, Y: float64((len(queues) + i) * 150)},
			Data: map[string]interface{}{
				"severity": string(inc.Severity), "first_seen": inc.FirstSeenAt.Format(time.RFC3339),
			},
		})

		for _, qID := range inc.QueueIDs {
			graph.Edges = append(graph.Edges, Edge{
				ID: fmt.Sprintf("inc-%s-q-%s", inc.ID, qID),
				Source: inc.ID, Target: qID, EdgeType: "incident_queue", Animated: true, Label: string(inc.Severity),
			})
		}
	}

	return graph, nil
}

// TopologyHandler provides HTTP handlers.
type TopologyHandler struct {
	builder *Builder
}

// NewTopologyHandler creates topology HTTP handlers.
func NewTopologyHandler(builder *Builder) *TopologyHandler {
	return &TopologyHandler{builder: builder}
}

// HandleGetTopology serves GET /v1/topology.
func (h *TopologyHandler) HandleGetTopology(w http.ResponseWriter, r *http.Request) {
	graph, err := h.builder.Build(r.Context())
	if err != nil {
		slog.Error("topology: build failed", "error", err)
		http.Error(w, `{"error":"failed to build topology"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(graph)
}
