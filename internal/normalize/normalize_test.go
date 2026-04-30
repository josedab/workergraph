// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package normalize_test

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/normalize"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestNormalizerProcessesEnvelopeTypes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	normalizer := normalize.New(store.Queues(), store.Jobs(), store.Attempts(), store.Workers())
	now := time.Date(2025, 5, 2, 15, 0, 0, 0, time.UTC)

	queueEnvelope := domain.Envelope{
		EventID:     "queue-evt",
		WorkspaceID: "ws-1",
		Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "prod-cluster"},
		EntityType:  "queue",
		EntityID:    "queue-1",
		EventType:   "queue.snapshot",
		OccurredAt:  now,
		Normalized:  domain.NormalizedData{QueueID: "queue-1", Status: string(domain.QueueStatusDegraded)},
		SourceMetadata: map[string]any{
			"name":              "critical-payments",
			"environment":       "prod",
			"risk_score":        88.0,
			"backlog_depth":     120,
			"retry_rate":        0.33,
			"drain_eta_seconds": 240,
			"owner_id":          "payments",
			"policy_ids":        []string{"policy-1", "policy-2"},
		},
	}
	jobEnvelope := domain.Envelope{
		EventID:     "job-evt",
		WorkspaceID: "ws-1",
		Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "prod-cluster"},
		EntityType:  "job",
		EntityID:    "job-1",
		EventType:   "job.failed",
		OccurredAt:  now.Add(time.Minute),
		Normalized:  domain.NormalizedData{QueueID: "queue-1", JobID: "job-1", FailureReason: "timeout"},
		SourceMetadata: map[string]any{
			"job_type":               "sync_customer_invoice",
			"correlation_id":         "corr-123",
			"payload_classification": "restricted",
		},
	}
	attemptEnvelope := domain.Envelope{
		EventID:     "attempt-evt",
		WorkspaceID: "ws-1",
		Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "prod-cluster"},
		EntityType:  "attempt",
		EntityID:    "attempt-1",
		EventType:   "attempt.failed",
		OccurredAt:  now.Add(2 * time.Minute),
		Normalized:  domain.NormalizedData{JobID: "job-1", WorkerID: "worker-1", FailureReason: "dependency timeout"},
		SourceMetadata: map[string]any{
			"number":         2,
			"started_at":     now.Format(time.RFC3339),
			"failure_reason": "dependency timeout",
			"dependency":     "billing-api",
		},
	}
	workerEnvelope := domain.Envelope{
		EventID:     "worker-evt",
		WorkspaceID: "ws-1",
		Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "prod-cluster"},
		EntityType:  "worker",
		EntityID:    "worker-1",
		EventType:   "worker.heartbeat",
		OccurredAt:  now.Add(3 * time.Minute),
		Normalized:  domain.NormalizedData{WorkerID: "worker-1", Status: string(domain.WorkerStatusBusy)},
		SourceMetadata: map[string]any{
			"pool_id":   "pool-1",
			"host":      "worker-1.internal",
			"region":    "us-east-1",
			"occupancy": 0.75,
		},
	}

	for _, envelope := range []domain.Envelope{queueEnvelope, jobEnvelope, attemptEnvelope, workerEnvelope} {
		if err := normalizer.Process(ctx, envelope); err != nil {
			t.Fatalf("process %s: %v", envelope.EntityType, err)
		}
	}

	queue, err := store.GetQueue(ctx, "queue-1")
	if err != nil {
		t.Fatalf("get queue: %v", err)
	}
	if queue.Name != "critical-payments" || queue.Status != domain.QueueStatusDegraded || queue.Technology != domain.TechnologySidekiq {
		t.Fatalf("unexpected queue: %+v", queue)
	}
	if len(queue.PolicyIDs) != 2 || queue.PolicyIDs[0] != "policy-1" {
		t.Fatalf("unexpected queue policy ids: %+v", queue.PolicyIDs)
	}

	job, err := store.GetJob(ctx, "job-1")
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if job.QueueID != "queue-1" || job.Status != domain.JobStatusFailed || job.CorrelationID != "corr-123" {
		t.Fatalf("unexpected job: %+v", job)
	}

	attempt, err := store.GetAttempt(ctx, "attempt-1")
	if err != nil {
		t.Fatalf("get attempt: %v", err)
	}
	if attempt.Status != domain.AttemptStatusFailed || attempt.Dependency != "billing-api" || attempt.WorkerID != "worker-1" || attempt.EndedAt.IsZero() {
		t.Fatalf("unexpected attempt: %+v", attempt)
	}

	worker, err := store.GetWorker(ctx, "worker-1")
	if err != nil {
		t.Fatalf("get worker: %v", err)
	}
	if worker.PoolID != "pool-1" || worker.Status != domain.WorkerStatusBusy || worker.Host != "worker-1.internal" {
		t.Fatalf("unexpected worker: %+v", worker)
	}
}
