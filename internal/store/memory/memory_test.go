// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
	memory "github.com/workergraph/workergraph/internal/store/memory"
)

func TestStoreCRUDFilteringAndPagination(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Date(2025, 5, 2, 12, 0, 0, 0, time.UTC)

	queues := []domain.Queue{
		{ID: "queue-a", WorkspaceID: "ws-1", Name: "alpha", Technology: domain.TechnologySidekiq, Environment: "prod", Status: domain.QueueStatusDegraded, RiskScore: 90, BacklogDepth: 120, RetryRate: 0.4, DrainETASeconds: 180, OwnerID: "payments", CreatedAt: now},
		{ID: "queue-b", WorkspaceID: "ws-1", Name: "beta", Technology: domain.TechnologyCelery, Environment: "staging", Status: domain.QueueStatusHealthy, RiskScore: 20, BacklogDepth: 10, RetryRate: 0.01, DrainETASeconds: 15, OwnerID: "ops", CreatedAt: now},
		{ID: "queue-c", WorkspaceID: "ws-1", Name: "gamma", Technology: domain.TechnologySidekiq, Environment: "prod", Status: domain.QueueStatusHealthy, RiskScore: 35, BacklogDepth: 15, RetryRate: 0.02, DrainETASeconds: 20, OwnerID: "ops", CreatedAt: now},
	}
	for _, queue := range queues {
		if err := store.UpsertQueue(ctx, queue); err != nil {
			t.Fatalf("upsert queue %s: %v", queue.ID, err)
		}
	}

	jobs := []domain.Job{
		{ID: "job-1", WorkspaceID: "ws-1", QueueID: "queue-a", JobType: "reconcile", Status: domain.JobStatusRunning, CorrelationID: "corr-1", PayloadClassification: "internal", CreatedAt: now},
		{ID: "job-2", WorkspaceID: "ws-1", QueueID: "queue-b", JobType: "fanout", Status: domain.JobStatusFailed, CorrelationID: "corr-2", PayloadClassification: "customer", CreatedAt: now},
	}
	for _, job := range jobs {
		if err := store.UpsertJob(ctx, job); err != nil {
			t.Fatalf("upsert job %s: %v", job.ID, err)
		}
	}

	attempts := []domain.Attempt{
		{ID: "attempt-1", WorkspaceID: "ws-1", JobID: "job-1", WorkerID: "worker-1", Number: 1, Status: domain.AttemptStatusRunning, StartedAt: now},
		{ID: "attempt-2", WorkspaceID: "ws-1", JobID: "job-2", WorkerID: "worker-2", Number: 2, Status: domain.AttemptStatusFailed, StartedAt: now, EndedAt: now.Add(2 * time.Minute), FailureReason: "timeout"},
	}
	for _, attempt := range attempts {
		if err := store.UpsertAttempt(ctx, attempt); err != nil {
			t.Fatalf("upsert attempt %s: %v", attempt.ID, err)
		}
	}

	workers := []domain.Worker{
		{ID: "worker-1", WorkspaceID: "ws-1", PoolID: "pool-a", Technology: domain.TechnologySidekiq, Host: "worker-1.internal", Region: "us-east-1", Status: domain.WorkerStatusBusy, Occupancy: 0.9, LastHeartbeatAt: now},
		{ID: "worker-2", WorkspaceID: "ws-1", PoolID: "pool-b", Technology: domain.TechnologyCelery, Host: "worker-2.internal", Region: "us-west-2", Status: domain.WorkerStatusIdle, Occupancy: 0.1, LastHeartbeatAt: now},
	}
	for _, worker := range workers {
		if err := store.UpsertWorker(ctx, worker); err != nil {
			t.Fatalf("upsert worker %s: %v", worker.ID, err)
		}
	}

	gotQueue, err := store.GetQueue(ctx, "queue-a")
	if err != nil {
		t.Fatalf("get queue: %v", err)
	}
	if gotQueue.Name != "alpha" || gotQueue.UpdatedAt.IsZero() {
		t.Fatalf("unexpected queue: %+v", gotQueue)
	}

	gotJob, err := store.GetJob(ctx, "job-1")
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if gotJob.JobType != "reconcile" || gotJob.UpdatedAt.IsZero() {
		t.Fatalf("unexpected job: %+v", gotJob)
	}

	gotAttempt, err := store.GetAttempt(ctx, "attempt-2")
	if err != nil {
		t.Fatalf("get attempt: %v", err)
	}
	if gotAttempt.FailureReason != "timeout" {
		t.Fatalf("unexpected attempt: %+v", gotAttempt)
	}

	gotWorker, err := store.GetWorker(ctx, "worker-1")
	if err != nil {
		t.Fatalf("get worker: %v", err)
	}
	if gotWorker.Region != "us-east-1" {
		t.Fatalf("unexpected worker: %+v", gotWorker)
	}

	prodQueues, err := store.ListQueues(ctx, domain.QueueFilters{Environment: "prod"})
	if err != nil {
		t.Fatalf("list prod queues: %v", err)
	}
	if len(prodQueues) != 2 {
		t.Fatalf("expected 2 prod queues, got %d", len(prodQueues))
	}

	sidekiqDegraded, err := store.ListQueues(ctx, domain.QueueFilters{Status: domain.QueueStatusDegraded, Technology: domain.TechnologySidekiq})
	if err != nil {
		t.Fatalf("list filtered queues: %v", err)
	}
	if len(sidekiqDegraded) != 1 || sidekiqDegraded[0].ID != "queue-a" {
		t.Fatalf("unexpected filtered queues: %+v", sidekiqDegraded)
	}

	runningJobs, err := store.ListJobs(ctx, domain.JobFilters{Status: domain.JobStatusRunning})
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(runningJobs) != 1 || runningJobs[0].ID != "job-1" {
		t.Fatalf("unexpected running jobs: %+v", runningJobs)
	}

	queueAttempts, err := store.ListAttempts(ctx, domain.JobFilters{QueueID: "queue-a"})
	if err != nil {
		t.Fatalf("list attempts: %v", err)
	}
	if len(queueAttempts) != 1 || queueAttempts[0].ID != "attempt-1" {
		t.Fatalf("unexpected attempts: %+v", queueAttempts)
	}

	busyWorkers, err := store.ListWorkers(ctx, domain.WorkerFilters{Status: domain.WorkerStatusBusy, Technology: domain.TechnologySidekiq})
	if err != nil {
		t.Fatalf("list workers: %v", err)
	}
	if len(busyWorkers) != 1 || busyWorkers[0].ID != "worker-1" {
		t.Fatalf("unexpected workers: %+v", busyWorkers)
	}

	pagedQueues, err := store.ListQueues(ctx, domain.QueueFilters{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("paginate queues: %v", err)
	}
	if len(pagedQueues) != 1 || pagedQueues[0].ID != "queue-b" {
		t.Fatalf("unexpected paged queues: %+v", pagedQueues)
	}

	pagedWorkers, err := store.ListWorkers(ctx, domain.WorkerFilters{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("paginate workers: %v", err)
	}
	if len(pagedWorkers) != 1 || pagedWorkers[0].ID != "worker-2" {
		t.Fatalf("unexpected paged workers: %+v", pagedWorkers)
	}
}

func TestStoreReturnsNotFoundErrors(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	tests := []struct {
		name string
		get  func() error
	}{
		{name: "queue", get: func() error { _, err := store.GetQueue(ctx, "missing"); return err }},
		{name: "job", get: func() error { _, err := store.GetJob(ctx, "missing"); return err }},
		{name: "attempt", get: func() error { _, err := store.GetAttempt(ctx, "missing"); return err }},
		{name: "worker", get: func() error { _, err := store.GetWorker(ctx, "missing"); return err }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.get()
			if !errors.Is(err, storepkg.ErrNotFound) {
				t.Fatalf("expected ErrNotFound, got %v", err)
			}
		})
	}
}

func TestStoreConcurrentAccessSafety(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	const goroutines = 16
	const perGoroutine = 12

	errCh := make(chan error, goroutines*perGoroutine)
	var wg sync.WaitGroup

	for g := 0; g < goroutines; g++ {
		g := g
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perGoroutine; i++ {
				idx := g*perGoroutine + i
				queueID := fmt.Sprintf("queue-%03d", idx)
				jobID := fmt.Sprintf("job-%03d", idx)
				workerID := fmt.Sprintf("worker-%03d", idx)
				attemptID := fmt.Sprintf("attempt-%03d", idx)

				if err := store.UpsertQueue(ctx, domain.Queue{ID: queueID, WorkspaceID: "ws", Name: queueID, Technology: domain.TechnologySidekiq, Environment: "prod", Status: domain.QueueStatusHealthy}); err != nil {
					errCh <- err
					return
				}
				if err := store.UpsertJob(ctx, domain.Job{ID: jobID, WorkspaceID: "ws", QueueID: queueID, JobType: "fanout", Status: domain.JobStatusRunning}); err != nil {
					errCh <- err
					return
				}
				if err := store.UpsertWorker(ctx, domain.Worker{ID: workerID, WorkspaceID: "ws", PoolID: "pool-shared", Technology: domain.TechnologySidekiq, Region: "local", Status: domain.WorkerStatusBusy}); err != nil {
					errCh <- err
					return
				}
				if err := store.UpsertAttempt(ctx, domain.Attempt{ID: attemptID, WorkspaceID: "ws", JobID: jobID, WorkerID: workerID, Number: 1, Status: domain.AttemptStatusRunning}); err != nil {
					errCh <- err
					return
				}

				if _, err := store.GetQueue(ctx, queueID); err != nil {
					errCh <- err
					return
				}
				if _, err := store.ListQueues(ctx, domain.QueueFilters{Technology: domain.TechnologySidekiq, Limit: 5}); err != nil {
					errCh <- err
					return
				}
				if _, err := store.ListJobs(ctx, domain.JobFilters{Status: domain.JobStatusRunning, Limit: 5}); err != nil {
					errCh <- err
					return
				}
				if _, err := store.ListWorkers(ctx, domain.WorkerFilters{Status: domain.WorkerStatusBusy, Limit: 5}); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent access returned error: %v", err)
		}
	}

	queues, err := store.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		t.Fatalf("list queues after concurrency run: %v", err)
	}
	if len(queues) != goroutines*perGoroutine {
		t.Fatalf("expected %d queues, got %d", goroutines*perGoroutine, len(queues))
	}

	jobs, err := store.ListJobs(ctx, domain.JobFilters{})
	if err != nil {
		t.Fatalf("list jobs after concurrency run: %v", err)
	}
	if len(jobs) != goroutines*perGoroutine {
		t.Fatalf("expected %d jobs, got %d", goroutines*perGoroutine, len(jobs))
	}

	attempts, err := store.ListAttempts(ctx, domain.JobFilters{})
	if err != nil {
		t.Fatalf("list attempts after concurrency run: %v", err)
	}
	if len(attempts) != goroutines*perGoroutine {
		t.Fatalf("expected %d attempts, got %d", goroutines*perGoroutine, len(attempts))
	}

	workers, err := store.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		t.Fatalf("list workers after concurrency run: %v", err)
	}
	if len(workers) != goroutines*perGoroutine {
		t.Fatalf("expected %d workers, got %d", goroutines*perGoroutine, len(workers))
	}
}
