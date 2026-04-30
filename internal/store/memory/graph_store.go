// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"

	"github.com/workergraph/workergraph/internal/domain"
)

func (s *Store) QueryGraph(ctx context.Context, query domain.GraphQuery) (domain.GraphResponse, error) {
	if err := ctx.Err(); err != nil {
		return domain.GraphResponse{}, err
	}

	// Acquire all needed read locks in alphabetical order to prevent deadlocks.
	s.muAttempts.RLock()
	s.muJobs.RLock()
	s.muPools.RLock()
	s.muQueues.RLock()
	s.muWorkers.RLock()
	defer s.muWorkers.RUnlock()
	defer s.muQueues.RUnlock()
	defer s.muPools.RUnlock()
	defer s.muJobs.RUnlock()
	defer s.muAttempts.RUnlock()

	response := domain.GraphResponse{}
	for _, queue := range s.queues {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "queue", ID: queue.ID, Attributes: map[string]interface{}{"name": queue.Name, "status": queue.Status}})
	}
	for _, job := range s.jobs {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "job", ID: job.ID, Attributes: map[string]interface{}{"status": job.Status, "job_type": job.JobType}})
		response.Edges = append(response.Edges, domain.GraphEdge{Type: "queue_has_job", From: job.QueueID, To: job.ID})
	}
	for _, attempt := range s.attempts {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "attempt", ID: attempt.ID, Attributes: map[string]interface{}{"status": attempt.Status, "number": attempt.Number}})
		response.Edges = append(response.Edges, domain.GraphEdge{Type: "job_has_attempt", From: attempt.JobID, To: attempt.ID})
		if attempt.WorkerID != "" {
			response.Edges = append(response.Edges, domain.GraphEdge{Type: "attempt_ran_on", From: attempt.ID, To: attempt.WorkerID})
		}
	}
	for _, worker := range s.workers {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "worker", ID: worker.ID, Attributes: map[string]interface{}{"status": worker.Status, "pool_id": worker.PoolID}})
		if worker.PoolID != "" {
			response.Edges = append(response.Edges, domain.GraphEdge{Type: "pool_has_worker", From: worker.PoolID, To: worker.ID})
		}
	}
	for _, pool := range s.pools {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "worker_pool", ID: pool.ID, Attributes: map[string]interface{}{"status": pool.Status, "service": pool.Service}})
	}
	if query.Entity != "" {
		filtered := domain.GraphResponse{}
		for _, node := range response.Nodes {
			if node.Type == query.Entity {
				filtered.Nodes = append(filtered.Nodes, node)
			}
		}
		for _, edge := range response.Edges {
			if edge.Type == query.Entity {
				filtered.Edges = append(filtered.Edges, edge)
			}
		}
		if len(filtered.Nodes) > 0 || len(filtered.Edges) > 0 {
			response = filtered
		}
	}
	return response, nil
}
