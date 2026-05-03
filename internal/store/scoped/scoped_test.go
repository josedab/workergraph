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

func ctxWithWorkspace(wsID string) context.Context {
	return tenant.WithWorkspace(context.Background(), wsID)
}

// --- QueueStore tests ---

func TestQueueStore_ListQueues_FiltersByWorkspace(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	qs := NewQueueStore(ms)

	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", WorkspaceID: "ws-a", Name: "Q1"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q2", WorkspaceID: "ws-b", Name: "Q2"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	queues, err := qs.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(queues) != 1 || queues[0].ID != "q1" {
		t.Errorf("expected only q1 for ws-a, got %d queues", len(queues))
	}
}

func TestQueueStore_UpsertQueue_InjectsWorkspaceID(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	qs := NewQueueStore(ms)

	ctx := ctxWithWorkspace("ws-inject")
	err := qs.UpsertQueue(ctx, domain.Queue{ID: "q-new", Name: "New"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	q, err := ms.GetQueue(context.Background(), "q-new")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.WorkspaceID != "ws-inject" {
		t.Errorf("expected workspace_id ws-inject, got %q", q.WorkspaceID)
	}
}

func TestQueueStore_UpsertQueue_PreservesExistingWorkspaceID(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	qs := NewQueueStore(ms)

	ctx := ctxWithWorkspace("ws-inject")
	err := qs.UpsertQueue(ctx, domain.Queue{ID: "q-pre", WorkspaceID: "ws-existing"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	q, _ := ms.GetQueue(context.Background(), "q-pre")
	if q.WorkspaceID != "ws-existing" {
		t.Errorf("expected preserved workspace_id ws-existing, got %q", q.WorkspaceID)
	}
}

func TestQueueStore_DefaultWorkspace_BypassesFiltering(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	qs := NewQueueStore(ms)

	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("default")
	queues, err := qs.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(queues) != 2 {
		t.Errorf("expected 2 queues for default workspace, got %d", len(queues))
	}
}

func TestQueueStore_GetQueue_CrossWorkspaceAccessDenied(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	qs := NewQueueStore(ms)

	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-b")
	_, err := qs.GetQueue(ctx, "q1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-workspace access, got %v", err)
	}
}

func TestQueueStore_NoWorkspaceContext_PassesThrough(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	qs := NewQueueStore(ms)

	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertQueue(context.Background(), domain.Queue{ID: "q2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}

	queues, err := qs.ListQueues(context.Background(), domain.QueueFilters{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(queues) != 2 {
		t.Errorf("expected 2 queues with no workspace context, got %d", len(queues))
	}
}

// --- JobStore tests ---

func TestJobStore_ListJobs_FiltersByWorkspace(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	js := NewJobStore(ms)

	if err := ms.UpsertJob(context.Background(), domain.Job{ID: "j1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertJob(context.Background(), domain.Job{ID: "j2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	jobs, err := js.ListJobs(ctx, domain.JobFilters{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(jobs) != 1 || jobs[0].ID != "j1" {
		t.Errorf("expected only j1 for ws-a, got %d jobs", len(jobs))
	}
}

func TestJobStore_UpsertJob_InjectsWorkspaceID(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	js := NewJobStore(ms)

	ctx := ctxWithWorkspace("ws-job")
	if err := js.UpsertJob(ctx, domain.Job{ID: "j-new"}); err != nil {
		t.Fatal(err)
	}

	j, _ := ms.GetJob(context.Background(), "j-new")
	if j.WorkspaceID != "ws-job" {
		t.Errorf("expected workspace_id ws-job, got %q", j.WorkspaceID)
	}
}

func TestJobStore_GetJob_CrossWorkspaceAccessDenied(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	js := NewJobStore(ms)

	if err := ms.UpsertJob(context.Background(), domain.Job{ID: "j1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-b")
	_, err := js.GetJob(ctx, "j1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// --- IncidentStore tests ---

func TestIncidentStore_FiltersByWorkspace(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	is := NewIncidentStore(ms)

	if err := ms.UpsertIncident(context.Background(), domain.Incident{ID: "i1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertIncident(context.Background(), domain.Incident{ID: "i2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	incs, err := is.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(incs) != 1 || incs[0].ID != "i1" {
		t.Errorf("expected only i1, got %d incidents", len(incs))
	}
}

func TestIncidentStore_CrossWorkspaceAccessDenied(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	is := NewIncidentStore(ms)

	if err := ms.UpsertIncident(context.Background(), domain.Incident{ID: "i1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-b")
	_, err := is.GetIncident(ctx, "i1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// --- AttemptStore tests ---

func TestAttemptStore_UpsertInjectsWorkspace(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	as := NewAttemptStore(ms)

	ctx := ctxWithWorkspace("ws-attempt")
	if err := as.UpsertAttempt(ctx, domain.Attempt{ID: "a1"}); err != nil {
		t.Fatal(err)
	}

	a, _ := ms.GetAttempt(context.Background(), "a1")
	if a.WorkspaceID != "ws-attempt" {
		t.Errorf("expected workspace_id ws-attempt, got %q", a.WorkspaceID)
	}
}

func TestAttemptStore_CrossWorkspaceAccessDenied(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	as := NewAttemptStore(ms)

	if err := ms.UpsertAttempt(context.Background(), domain.Attempt{ID: "a1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-b")
	_, err := as.GetAttempt(ctx, "a1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// --- WorkerStore tests ---

func TestWorkerStore_FiltersByWorkspace(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ws := NewWorkerStore(ms)

	if err := ms.UpsertWorker(context.Background(), domain.Worker{ID: "w1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertWorker(context.Background(), domain.Worker{ID: "w2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	workers, err := ws.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(workers) != 1 || workers[0].ID != "w1" {
		t.Errorf("expected only w1, got %d workers", len(workers))
	}
}

func TestWorkerStore_ListWorkersByPoolIDs_DelegatesToInner(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ws := NewWorkerStore(ms)

	if err := ms.UpsertWorker(context.Background(), domain.Worker{ID: "w1", PoolID: "pool-1", Technology: domain.TechnologyCelery}); err != nil {
		t.Fatal(err)
	}

	workers, err := ws.ListWorkersByPoolIDs(context.Background(), []string{"pool-1"}, domain.TechnologyCelery)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(workers) != 1 {
		t.Errorf("expected 1 worker, got %d", len(workers))
	}
}

// --- PolicyStore tests ---

func TestPolicyStore_ListPolicies_FiltersNonDefault(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ps := NewPolicyStore(ms)

	if err := ms.UpsertPolicy(context.Background(), domain.Policy{ID: "p1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertPolicy(context.Background(), domain.Policy{ID: "p2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertPolicy(context.Background(), domain.Policy{ID: "p3", WorkspaceID: ""}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	policies, err := ps.ListPolicies(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should include ws-a's policy and the global one (no workspace)
	if len(policies) != 2 {
		t.Errorf("expected 2 policies (ws-a + global), got %d", len(policies))
	}
}

// --- DeploymentStore tests ---

func TestDeploymentStore_ListDeployments_FiltersNonDefault(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ds := NewDeploymentStore(ms)

	if err := ms.UpsertDeployment(context.Background(), domain.Deployment{ID: "d1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.UpsertDeployment(context.Background(), domain.Deployment{ID: "d2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	deps, err := ds.ListDeployments(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(deps) != 1 || deps[0].ID != "d1" {
		t.Errorf("expected only d1 for ws-a, got %d", len(deps))
	}
}

// --- AuditStore tests ---

func TestAuditStore_AppendInjectsWorkspace(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	as := NewAuditStore(ms)

	ctx := ctxWithWorkspace("ws-audit")
	if err := as.AppendAuditEntry(ctx, domain.AuditEntry{ID: "ae1", Action: "test"}); err != nil {
		t.Fatal(err)
	}

	entries, _ := ms.ListAuditEntries(context.Background())
	found := false
	for _, e := range entries {
		if e.ID == "ae1" && e.WorkspaceID == "ws-audit" {
			found = true
		}
	}
	if !found {
		t.Error("expected audit entry with injected workspace_id")
	}
}

func TestAuditStore_ListFiltersNonDefault(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	as := NewAuditStore(ms)

	if err := ms.AppendAuditEntry(context.Background(), domain.AuditEntry{ID: "ae1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.AppendAuditEntry(context.Background(), domain.AuditEntry{ID: "ae2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	entries, err := as.ListAuditEntries(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("expected 1 entry for ws-a, got %d", len(entries))
	}
}

func TestAuditStore_ListAuditEntriesFiltered_DelegatesToInner(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	as := NewAuditStore(ms)

	_, err := as.ListAuditEntriesFiltered(context.Background(), "queue", "q1", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- SLOStore tests ---

func TestSLOStore_UpsertInjectsWorkspace(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ss := NewSLOStore(ms.SLOs())

	ctx := ctxWithWorkspace("ws-slo")
	if err := ss.UpsertSLO(ctx, domain.SLO{ID: "slo1", Name: "Test SLO"}); err != nil {
		t.Fatal(err)
	}

	slo, _ := ms.SLOs().GetSLO(context.Background(), "slo1")
	if slo.WorkspaceID != "ws-slo" {
		t.Errorf("expected workspace_id ws-slo, got %q", slo.WorkspaceID)
	}
}

func TestSLOStore_GetSLO_CrossWorkspaceAccessDenied(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ss := NewSLOStore(ms.SLOs())

	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{ID: "slo1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-b")
	_, err := ss.GetSLO(ctx, "slo1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestSLOStore_DeleteSLO_CrossWorkspaceBlocked(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ss := NewSLOStore(ms.SLOs())

	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{ID: "slo1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-b")
	err := ss.DeleteSLO(ctx, "slo1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound for cross-workspace delete, got %v", err)
	}
}

func TestSLOStore_ListSLOs_FiltersNonDefault(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	ss := NewSLOStore(ms.SLOs())

	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{ID: "s1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}
	if err := ms.SLOs().UpsertSLO(context.Background(), domain.SLO{ID: "s2", WorkspaceID: "ws-b"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	slos, err := ss.ListSLOs(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(slos) != 1 {
		t.Errorf("expected 1 SLO for ws-a, got %d", len(slos))
	}
}

// --- MaintenanceWindowStore tests ---

func TestMaintenanceWindowStore_UpsertInjectsWorkspace(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	mws := NewMaintenanceWindowStore(ms.MaintenanceWindows())

	ctx := ctxWithWorkspace("ws-mw")
	if err := mws.UpsertMaintenanceWindow(ctx, domain.MaintenanceWindow{ID: "mw1", Title: "Test"}); err != nil {
		t.Fatal(err)
	}

	mw, _ := ms.MaintenanceWindows().GetMaintenanceWindow(context.Background(), "mw1")
	if mw.WorkspaceID != "ws-mw" {
		t.Errorf("expected workspace_id ws-mw, got %q", mw.WorkspaceID)
	}
}

func TestMaintenanceWindowStore_CrossWorkspaceAccessDenied(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	mws := NewMaintenanceWindowStore(ms.MaintenanceWindows())

	if err := ms.MaintenanceWindows().UpsertMaintenanceWindow(context.Background(), domain.MaintenanceWindow{ID: "mw1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-b")
	_, err := mws.GetMaintenanceWindow(ctx, "mw1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestMaintenanceWindowStore_DeleteCrossWorkspaceBlocked(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	mws := NewMaintenanceWindowStore(ms.MaintenanceWindows())

	if err := ms.MaintenanceWindows().UpsertMaintenanceWindow(context.Background(), domain.MaintenanceWindow{ID: "mw1", WorkspaceID: "ws-a"}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-b")
	err := mws.DeleteMaintenanceWindow(ctx, "mw1")
	if err != store.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestMaintenanceWindowStore_ListActiveWindows_FiltersNonDefault(t *testing.T) {
	t.Parallel()
	ms := memory.NewStore()
	mws := NewMaintenanceWindowStore(ms.MaintenanceWindows())
	now := time.Now()

	if err := ms.MaintenanceWindows().UpsertMaintenanceWindow(context.Background(), domain.MaintenanceWindow{
		ID: "mw1", WorkspaceID: "ws-a", StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := ms.MaintenanceWindows().UpsertMaintenanceWindow(context.Background(), domain.MaintenanceWindow{
		ID: "mw2", WorkspaceID: "ws-b", StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	ctx := ctxWithWorkspace("ws-a")
	windows, err := mws.ListActiveWindows(ctx, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(windows) != 1 {
		t.Errorf("expected 1 active window for ws-a, got %d", len(windows))
	}
}
