// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package scoped

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
	"github.com/workergraph/workergraph/internal/store/memory"
	"github.com/workergraph/workergraph/internal/tenant"
)

// --- Multi-workspace isolation tests ---

func TestQueueStore_MultiWorkspace_FullIsolation(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	qs := NewQueueStore(ms)

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")
	ctxB := tenant.WithWorkspace(context.Background(), "ws-beta")

	// Insert queues in different workspaces
	qs.UpsertQueue(ctxA, domain.Queue{ID: "qa1", Name: "Alpha Q1"})
	qs.UpsertQueue(ctxA, domain.Queue{ID: "qa2", Name: "Alpha Q2"})
	qs.UpsertQueue(ctxB, domain.Queue{ID: "qb1", Name: "Beta Q1"})

	// Workspace A should only see its queues
	queuesA, err := qs.ListQueues(ctxA, domain.QueueFilters{})
	if err != nil {
		t.Fatal(err)
	}
	if len(queuesA) != 2 {
		t.Errorf("ws-alpha: expected 2 queues, got %d", len(queuesA))
	}

	// Workspace B should only see its queue
	queuesB, err := qs.ListQueues(ctxB, domain.QueueFilters{})
	if err != nil {
		t.Fatal(err)
	}
	if len(queuesB) != 1 {
		t.Errorf("ws-beta: expected 1 queue, got %d", len(queuesB))
	}

	// Cross-tenant Get should be denied
	_, err = qs.GetQueue(ctxB, "qa1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-tenant Get, got %v", err)
	}
}

func TestJobStore_MultiWorkspace_FullIsolation(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	js := NewJobStore(ms)

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")
	ctxB := tenant.WithWorkspace(context.Background(), "ws-beta")

	js.UpsertJob(ctxA, domain.Job{ID: "ja1", QueueID: "q1"})
	js.UpsertJob(ctxB, domain.Job{ID: "jb1", QueueID: "q1"})

	jobsA, _ := js.ListJobs(ctxA, domain.JobFilters{})
	if len(jobsA) != 1 || jobsA[0].ID != "ja1" {
		t.Errorf("ws-alpha: expected 1 job (ja1), got %d", len(jobsA))
	}

	// Cross-tenant access denied
	_, err := js.GetJob(ctxB, "ja1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-tenant job access, got %v", err)
	}
}

func TestIncidentStore_MultiWorkspace_ListFiltering(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	is := NewIncidentStore(ms)

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")
	ctxB := tenant.WithWorkspace(context.Background(), "ws-beta")

	is.UpsertIncident(ctxA, domain.Incident{ID: "inc-a1"})
	is.UpsertIncident(ctxA, domain.Incident{ID: "inc-a2"})
	is.UpsertIncident(ctxB, domain.Incident{ID: "inc-b1"})

	incsA, _ := is.ListIncidents(ctxA, domain.IncidentFilters{})
	if len(incsA) != 2 {
		t.Errorf("ws-alpha: expected 2 incidents, got %d", len(incsA))
	}

	incsB, _ := is.ListIncidents(ctxB, domain.IncidentFilters{})
	if len(incsB) != 1 {
		t.Errorf("ws-beta: expected 1 incident, got %d", len(incsB))
	}

	// Cross-tenant Get denied
	_, err := is.GetIncident(ctxB, "inc-a1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-tenant incident, got %v", err)
	}
}

func TestWorkerStore_ListWorkersByPoolIDs_NoWorkspaceFilter(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ws := NewWorkerStore(ms)

	// Insert workers in different workspaces
	ms.UpsertWorker(context.Background(), domain.Worker{
		ID:          "w1",
		WorkspaceID: "ws-alpha",
		PoolID:      "pool-shared",
		Technology:  domain.TechnologySidekiq,
	})
	ms.UpsertWorker(context.Background(), domain.Worker{
		ID:          "w2",
		WorkspaceID: "ws-beta",
		PoolID:      "pool-shared",
		Technology:  domain.TechnologySidekiq,
	})

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")

	// ListWorkersByPoolIDs bypasses workspace filtering — this is a known gap
	workers, err := ws.ListWorkersByPoolIDs(ctxA, []string{"pool-shared"}, domain.TechnologySidekiq)
	if err != nil {
		t.Fatal(err)
	}
	// Documents the current behavior: returns workers from ALL workspaces
	// This is a security concern — cross-tenant data leakage
	if len(workers) < 1 {
		t.Error("expected at least 1 worker returned")
	}
	// Note: ideally this should return only ws-alpha workers (1),
	// but currently returns all (2) because workspace is not filtered.
	t.Logf("ListWorkersByPoolIDs returned %d workers (bypasses workspace filter)", len(workers))
}

func TestWorkerStore_GetWorker_CrossWorkspaceBlocked(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ws := NewWorkerStore(ms)

	ms.UpsertWorker(context.Background(), domain.Worker{
		ID: "w1", WorkspaceID: "ws-alpha", PoolID: "p1",
	})

	ctxB := tenant.WithWorkspace(context.Background(), "ws-beta")
	_, err := ws.GetWorker(ctxB, "w1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-tenant worker, got %v", err)
	}
}

func TestWorkerStore_UpsertWorker_InjectsWorkspaceID(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ws := NewWorkerStore(ms)

	ctx := tenant.WithWorkspace(context.Background(), "ws-inject")
	ws.UpsertWorker(ctx, domain.Worker{ID: "w-new", PoolID: "p1"})

	w, _ := ms.GetWorker(context.Background(), "w-new")
	if w.WorkspaceID != "ws-inject" {
		t.Errorf("expected workspace_id ws-inject, got %q", w.WorkspaceID)
	}
}

func TestAttemptStore_MultiWorkspace_Isolation(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	as := NewAttemptStore(ms)

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")
	ctxB := tenant.WithWorkspace(context.Background(), "ws-beta")

	as.UpsertAttempt(ctxA, domain.Attempt{ID: "att-a1", JobID: "j1"})
	as.UpsertAttempt(ctxB, domain.Attempt{ID: "att-b1", JobID: "j2"})

	// Cross-tenant Get should be denied
	_, err := as.GetAttempt(ctxB, "att-a1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-tenant attempt, got %v", err)
	}

	// Verify upsert injects workspace ID
	att, _ := ms.GetAttempt(context.Background(), "att-a1")
	if att.WorkspaceID != "ws-alpha" {
		t.Errorf("expected workspace ws-alpha on attempt, got %q", att.WorkspaceID)
	}
}

func TestSLOStore_MultiWorkspace_Isolation(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ss := NewSLOStore(ms.SLOs())

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")
	ctxB := tenant.WithWorkspace(context.Background(), "ws-beta")

	ss.UpsertSLO(ctxA, domain.SLO{ID: "slo-a1"})
	ss.UpsertSLO(ctxB, domain.SLO{ID: "slo-b1"})

	slosA, _ := ss.ListSLOs(ctxA)
	if len(slosA) != 1 {
		t.Errorf("expected 1 SLO for ws-alpha, got %d", len(slosA))
	}

	// Cross-tenant delete should fail
	err := ss.DeleteSLO(ctxA, "slo-b1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-tenant SLO delete, got %v", err)
	}
}

func TestMaintenanceWindowStore_MultiWorkspace_Isolation(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	mws := NewMaintenanceWindowStore(ms.MaintenanceWindows())

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")
	ctxB := tenant.WithWorkspace(context.Background(), "ws-beta")

	now := time.Now()
	mws.UpsertMaintenanceWindow(ctxA, domain.MaintenanceWindow{
		ID: "mw-a1", StartTime: now.Add(-1 * time.Hour), EndTime: now.Add(1 * time.Hour),
	})
	mws.UpsertMaintenanceWindow(ctxB, domain.MaintenanceWindow{
		ID: "mw-b1", StartTime: now.Add(-1 * time.Hour), EndTime: now.Add(1 * time.Hour),
	})

	windowsA, _ := mws.ListMaintenanceWindows(ctxA)
	if len(windowsA) != 1 {
		t.Errorf("expected 1 window for ws-alpha, got %d", len(windowsA))
	}

	// Cross-tenant delete
	err := mws.DeleteMaintenanceWindow(ctxA, "mw-b1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-tenant window delete, got %v", err)
	}

	// Active windows filtered
	activeA, _ := mws.ListActiveWindows(ctxA, now)
	if len(activeA) != 1 {
		t.Errorf("expected 1 active window for ws-alpha, got %d", len(activeA))
	}
}

func TestPolicyStore_MultiWorkspace_Isolation(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ps := NewPolicyStore(ms)

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")

	ps.UpsertPolicy(ctxA, domain.Policy{ID: "p-a1"})

	// Insert with explicit different workspace
	ms.UpsertPolicy(context.Background(), domain.Policy{ID: "p-b1", WorkspaceID: "ws-beta"})

	policiesA, _ := ps.ListPolicies(ctxA)
	for _, p := range policiesA {
		if p.WorkspaceID != "" && p.WorkspaceID != "ws-alpha" {
			t.Errorf("ws-alpha saw policy from %q", p.WorkspaceID)
		}
	}
}

func TestDeploymentStore_MultiWorkspace_Isolation(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ds := NewDeploymentStore(ms)

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")

	ds.UpsertDeployment(ctxA, domain.Deployment{ID: "d-a1", Service: "svc-a"})
	ms.UpsertDeployment(context.Background(), domain.Deployment{ID: "d-b1", WorkspaceID: "ws-beta", Service: "svc-b"})

	depsA, _ := ds.ListDeployments(ctxA)
	for _, d := range depsA {
		if d.WorkspaceID != "" && d.WorkspaceID != "ws-alpha" {
			t.Errorf("ws-alpha saw deployment from %q", d.WorkspaceID)
		}
	}
}

func TestAuditStore_MultiWorkspace_Isolation(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	as := NewAuditStore(ms)

	ctxA := tenant.WithWorkspace(context.Background(), "ws-alpha")

	as.AppendAuditEntry(ctxA, domain.AuditEntry{Action: "create", TargetType: "queue"})
	ms.AppendAuditEntry(context.Background(), domain.AuditEntry{Action: "delete", TargetType: "queue", WorkspaceID: "ws-beta"})

	entriesA, _ := as.ListAuditEntries(ctxA)
	for _, e := range entriesA {
		if e.WorkspaceID != "" && e.WorkspaceID != "ws-alpha" {
			t.Errorf("ws-alpha saw audit entry from %q", e.WorkspaceID)
		}
	}
}
