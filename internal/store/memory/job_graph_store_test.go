// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
	memory "github.com/workergraph/workergraph/internal/store/memory"
)

// --- Job Store ---

func TestJobStoreCRUD(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	job := domain.Job{
		ID:            "job-1",
		WorkspaceID:   "ws-1",
		QueueID:       "q-1",
		JobType:       "process_payment",
		Status:        domain.JobStatusRunning,
		CorrelationID: "corr-abc",
	}
	if err := store.UpsertJob(ctx, job); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	got, err := store.GetJob(ctx, "job-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.JobType != "process_payment" || got.QueueID != "q-1" {
		t.Fatalf("unexpected job: %+v", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("expected CreatedAt to be set")
	}
}

func TestJobStoreGetNonexistent(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	_, err := store.GetJob(ctx, "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestJobStoreEmptyID(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertJob(ctx, domain.Job{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestJobStoreListFilters(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	jobs := []domain.Job{
		{ID: "j-1", WorkspaceID: "ws-1", QueueID: "q-1", Status: domain.JobStatusRunning, JobType: "sync", CorrelationID: "corr-1"},
		{ID: "j-2", WorkspaceID: "ws-1", QueueID: "q-2", Status: domain.JobStatusFailed, JobType: "async", CorrelationID: "corr-2"},
		{ID: "j-3", WorkspaceID: "ws-2", QueueID: "q-1", Status: domain.JobStatusRunning, JobType: "sync", CorrelationID: "corr-1"},
		{ID: "j-4", WorkspaceID: "ws-1", QueueID: "q-1", Status: domain.JobStatusDeadLettered, JobType: "sync", CorrelationID: "corr-3"},
	}
	for _, j := range jobs {
		store.UpsertJob(ctx, j)
	}

	tests := []struct {
		name    string
		filters domain.JobFilters
		want    int
	}{
		{"by queue", domain.JobFilters{QueueID: "q-1"}, 3},
		{"by status", domain.JobFilters{Status: domain.JobStatusRunning}, 2},
		{"by workspace", domain.JobFilters{WorkspaceID: "ws-1"}, 3},
		{"by job type", domain.JobFilters{JobType: "sync"}, 3},
		{"by correlation", domain.JobFilters{CorrelationID: "corr-1"}, 2},
		{"combined", domain.JobFilters{QueueID: "q-1", Status: domain.JobStatusRunning}, 2},
		{"no filters", domain.JobFilters{}, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := store.ListJobs(ctx, tt.filters)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			if len(result) != tt.want {
				t.Fatalf("expected %d jobs, got %d", tt.want, len(result))
			}
		})
	}
}

func TestJobStoreListSorted(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	store.UpsertJob(ctx, domain.Job{ID: "j-c"})
	store.UpsertJob(ctx, domain.Job{ID: "j-a"})
	store.UpsertJob(ctx, domain.Job{ID: "j-b"})

	result, _ := store.ListJobs(ctx, domain.JobFilters{})
	if result[0].ID != "j-a" || result[1].ID != "j-b" || result[2].ID != "j-c" {
		t.Fatalf("expected sorted order, got %v", []string{result[0].ID, result[1].ID, result[2].ID})
	}
}

func TestJobStorePreservesCreatedAt(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	store.UpsertJob(ctx, domain.Job{ID: "j-1", JobType: "v1"})
	first, _ := store.GetJob(ctx, "j-1")

	store.UpsertJob(ctx, domain.Job{ID: "j-1", JobType: "v2"})
	second, _ := store.GetJob(ctx, "j-1")

	if second.JobType != "v2" {
		t.Fatalf("expected updated job type v2, got %s", second.JobType)
	}
	if !second.CreatedAt.Equal(first.CreatedAt) {
		t.Fatal("CreatedAt should be preserved on update")
	}
}

// --- Graph Store ---

func TestGraphStoreEmpty(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	resp, err := store.QueryGraph(ctx, domain.GraphQuery{})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(resp.Nodes) != 0 && len(resp.Edges) != 0 {
		t.Fatalf("expected empty graph, got %d nodes %d edges", len(resp.Nodes), len(resp.Edges))
	}
}

func TestGraphStoreEntityTypeFilter(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	store.UpsertQueue(ctx, domain.Queue{ID: "q-1", Name: "payments", Status: domain.QueueStatusHealthy})
	store.UpsertJob(ctx, domain.Job{ID: "j-1", QueueID: "q-1", Status: domain.JobStatusRunning})
	store.UpsertWorker(ctx, domain.Worker{ID: "w-1", PoolID: "pool-1", Status: domain.WorkerStatusBusy})

	t.Run("filter by queue", func(t *testing.T) {
		resp, err := store.QueryGraph(ctx, domain.GraphQuery{Entity: "queue"})
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		for _, node := range resp.Nodes {
			if node.Type != "queue" {
				t.Fatalf("expected only queue nodes, got %s", node.Type)
			}
		}
		if len(resp.Nodes) != 1 {
			t.Fatalf("expected 1 queue node, got %d", len(resp.Nodes))
		}
	})

	t.Run("filter by job", func(t *testing.T) {
		resp, err := store.QueryGraph(ctx, domain.GraphQuery{Entity: "job"})
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		if len(resp.Nodes) != 1 || resp.Nodes[0].Type != "job" {
			t.Fatalf("expected 1 job node, got %d", len(resp.Nodes))
		}
	})

	t.Run("no filter returns all", func(t *testing.T) {
		resp, err := store.QueryGraph(ctx, domain.GraphQuery{})
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		if len(resp.Nodes) < 3 {
			t.Fatalf("expected at least 3 nodes, got %d", len(resp.Nodes))
		}
	})
}

func TestGraphStoreEdges(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	store.UpsertQueue(ctx, domain.Queue{ID: "q-1"})
	store.UpsertJob(ctx, domain.Job{ID: "j-1", QueueID: "q-1"})
	store.UpsertAttempt(ctx, domain.Attempt{ID: "a-1", JobID: "j-1", WorkerID: "w-1"})
	store.UpsertWorker(ctx, domain.Worker{ID: "w-1", PoolID: "pool-1"})
	store.UpsertWorkerPool(ctx, domain.WorkerPool{ID: "pool-1"})

	resp, err := store.QueryGraph(ctx, domain.GraphQuery{})
	if err != nil {
		t.Fatalf("query: %v", err)
	}

	edgeTypes := make(map[string]bool)
	for _, e := range resp.Edges {
		edgeTypes[e.Type] = true
	}

	expected := []string{"queue_has_job", "job_has_attempt", "attempt_ran_on", "pool_has_worker"}
	for _, et := range expected {
		if !edgeTypes[et] {
			t.Errorf("expected edge type %s not found", et)
		}
	}
}

func TestGraphStoreCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := memory.NewStore()

	_, err := store.QueryGraph(ctx, domain.GraphQuery{})
	if err == nil {
		t.Fatal("expected context error")
	}
}
