// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestListQueues_WorkspaceIsolation(t *testing.T) {
	s := NewStore()
	ctx := context.Background()

	s.UpsertQueue(ctx, domain.Queue{ID: "q-1", WorkspaceID: "ws-a", Name: "queue-a"})
	s.UpsertQueue(ctx, domain.Queue{ID: "q-2", WorkspaceID: "ws-b", Name: "queue-b"})
	s.UpsertQueue(ctx, domain.Queue{ID: "q-3", WorkspaceID: "ws-a", Name: "queue-c"})

	// No filter returns all
	all, err := s.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 queues, got %d", len(all))
	}

	// Filter by workspace A
	wsA, err := s.ListQueues(ctx, domain.QueueFilters{WorkspaceID: "ws-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(wsA) != 2 {
		t.Fatalf("expected 2 queues for ws-a, got %d", len(wsA))
	}
	for _, q := range wsA {
		if q.WorkspaceID != "ws-a" {
			t.Errorf("unexpected workspace %s", q.WorkspaceID)
		}
	}

	// Filter by workspace B
	wsB, err := s.ListQueues(ctx, domain.QueueFilters{WorkspaceID: "ws-b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(wsB) != 1 {
		t.Fatalf("expected 1 queue for ws-b, got %d", len(wsB))
	}
}

func TestListIncidents_WorkspaceIsolation(t *testing.T) {
	s := NewStore()
	ctx := context.Background()

	s.Incidents().UpsertIncident(ctx, domain.Incident{ID: "inc-1", WorkspaceID: "ws-a"})
	s.Incidents().UpsertIncident(ctx, domain.Incident{ID: "inc-2", WorkspaceID: "ws-b"})

	wsA, err := s.Incidents().ListIncidents(ctx, domain.IncidentFilters{WorkspaceID: "ws-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(wsA) != 1 {
		t.Fatalf("expected 1 incident for ws-a, got %d", len(wsA))
	}
	if wsA[0].ID != "inc-1" {
		t.Errorf("expected inc-1, got %s", wsA[0].ID)
	}
}

func TestListWorkers_WorkspaceIsolation(t *testing.T) {
	s := NewStore()
	ctx := context.Background()

	s.Workers().UpsertWorker(ctx, domain.Worker{ID: "w-1", WorkspaceID: "ws-a"})
	s.Workers().UpsertWorker(ctx, domain.Worker{ID: "w-2", WorkspaceID: "ws-b"})

	wsB, err := s.Workers().ListWorkers(ctx, domain.WorkerFilters{WorkspaceID: "ws-b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(wsB) != 1 {
		t.Fatalf("expected 1 worker for ws-b, got %d", len(wsB))
	}
}

func TestListJobs_WorkspaceIsolation(t *testing.T) {
	s := NewStore()
	ctx := context.Background()

	s.Jobs().UpsertJob(ctx, domain.Job{ID: "j-1", WorkspaceID: "ws-a"})
	s.Jobs().UpsertJob(ctx, domain.Job{ID: "j-2", WorkspaceID: "ws-b"})
	s.Jobs().UpsertJob(ctx, domain.Job{ID: "j-3", WorkspaceID: "ws-a"})

	wsA, err := s.Jobs().ListJobs(ctx, domain.JobFilters{WorkspaceID: "ws-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(wsA) != 2 {
		t.Fatalf("expected 2 jobs for ws-a, got %d", len(wsA))
	}
}
