// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
	memory "github.com/workergraph/workergraph/internal/store/memory"
)

// --- Worker Store ---

func TestWorkerStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Now().UTC()

	w := domain.Worker{ID: "w-1", WorkspaceID: "ws-1", PoolID: "pool-a", Technology: domain.TechnologySidekiq, Host: "h1", Region: "us-east-1", Status: domain.WorkerStatusBusy, Occupancy: 0.8, LastHeartbeatAt: now}
	if err := store.UpsertWorker(ctx, w); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := store.GetWorker(ctx, "w-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Host != "h1" || got.Region != "us-east-1" {
		t.Fatalf("unexpected worker: %+v", got)
	}

	_, err = store.GetWorker(ctx, "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestWorkerStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertWorker(ctx, domain.Worker{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestWorkerStorePoolIDFiltering(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	require.NoError(t, store.UpsertWorker(ctx, domain.Worker{ID: "w-1", PoolID: "pool-a", Technology: domain.TechnologySidekiq, Status: domain.WorkerStatusBusy}))
	require.NoError(t, store.UpsertWorker(ctx, domain.Worker{ID: "w-2", PoolID: "pool-b", Technology: domain.TechnologySidekiq, Status: domain.WorkerStatusIdle}))
	require.NoError(t, store.UpsertWorker(ctx, domain.Worker{ID: "w-3", PoolID: "pool-a", Technology: domain.TechnologyCelery, Status: domain.WorkerStatusBusy}))

	workers, err := store.ListWorkers(ctx, domain.WorkerFilters{PoolID: "pool-a"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(workers) != 2 {
		t.Fatalf("expected 2 workers in pool-a, got %d", len(workers))
	}

	byPool, err := store.ListWorkersByPoolIDs(ctx, []string{"pool-a"}, domain.TechnologySidekiq)
	if err != nil {
		t.Fatalf("list by pool: %v", err)
	}
	if len(byPool) != 1 || byPool[0].ID != "w-1" {
		t.Fatalf("expected 1 sidekiq worker in pool-a, got %+v", byPool)
	}
}

// --- Attempt Store ---

func TestAttemptStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Now().UTC()

	// Need a job for attempt filtering
	require.NoError(t, store.UpsertJob(ctx, domain.Job{ID: "job-1", WorkspaceID: "ws-1", QueueID: "q-1", JobType: "process", Status: domain.JobStatusRunning}))
	require.NoError(t, store.UpsertJob(ctx, domain.Job{ID: "job-2", WorkspaceID: "ws-1", QueueID: "q-2", JobType: "sync", Status: domain.JobStatusFailed}))

	a1 := domain.Attempt{ID: "att-1", WorkspaceID: "ws-1", JobID: "job-1", WorkerID: "w-1", Number: 1, Status: domain.AttemptStatusRunning, StartedAt: now}
	a2 := domain.Attempt{ID: "att-2", WorkspaceID: "ws-1", JobID: "job-2", WorkerID: "w-2", Number: 1, Status: domain.AttemptStatusFailed, StartedAt: now, FailureReason: "timeout"}

	if err := store.UpsertAttempt(ctx, a1); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := store.UpsertAttempt(ctx, a2); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	got, err := store.GetAttempt(ctx, "att-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.JobID != "job-1" {
		t.Fatalf("unexpected attempt: %+v", got)
	}

	_, err = store.GetAttempt(ctx, "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestAttemptStoreJobIDFiltering(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	require.NoError(t, store.UpsertJob(ctx, domain.Job{ID: "job-1", QueueID: "q-1", Status: domain.JobStatusRunning}))
	require.NoError(t, store.UpsertAttempt(ctx, domain.Attempt{ID: "att-1", JobID: "job-1", Number: 1, Status: domain.AttemptStatusRunning}))
	require.NoError(t, store.UpsertAttempt(ctx, domain.Attempt{ID: "att-2", JobID: "job-1", Number: 2, Status: domain.AttemptStatusFailed}))
	require.NoError(t, store.UpsertAttempt(ctx, domain.Attempt{ID: "att-3", JobID: "job-2", Number: 1, Status: domain.AttemptStatusRunning}))

	filtered, err := store.ListAttempts(ctx, domain.JobFilters{JobID: "job-1"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(filtered) != 2 {
		t.Fatalf("expected 2 attempts for job-1, got %d", len(filtered))
	}
}

func TestAttemptStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertAttempt(ctx, domain.Attempt{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

// --- Incident Store ---

func TestIncidentStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Now().UTC()

	inc := domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1", "q-2"}, FirstSeenAt: now,
		Findings: []domain.Finding{{Summary: "test", Confidence: 0.9, EvidenceRefs: []string{"queue:q-1"}}},
	}
	if err := store.UpsertIncident(ctx, inc); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	got, err := store.GetIncident(ctx, "inc-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Severity != domain.IncidentSeveritySEV1 {
		t.Fatalf("unexpected severity: %v", got.Severity)
	}
	if len(got.QueueIDs) != 2 || len(got.Findings) != 1 {
		t.Fatalf("unexpected cloning: queueIDs=%d findings=%d", len(got.QueueIDs), len(got.Findings))
	}

	_, err = store.GetIncident(ctx, "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestIncidentStoreSeverityFiltering(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Now().UTC()

	require.NoError(t, store.UpsertIncident(ctx, domain.Incident{ID: "inc-1", Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive, FirstSeenAt: now}))
	require.NoError(t, store.UpsertIncident(ctx, domain.Incident{ID: "inc-2", Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive, FirstSeenAt: now}))
	require.NoError(t, store.UpsertIncident(ctx, domain.Incident{ID: "inc-3", Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusResolved, FirstSeenAt: now}))

	sev1Active, err := store.ListIncidents(ctx, domain.IncidentFilters{Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(sev1Active) != 1 || sev1Active[0].ID != "inc-1" {
		t.Fatalf("expected 1 active SEV1, got %+v", sev1Active)
	}
}

func TestIncidentStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertIncident(ctx, domain.Incident{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

// --- Policy Store ---

func TestPolicyStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	p := domain.Policy{
		ID: "pol-1", WorkspaceID: "ws-1", ActionType: "scale_up", Scope: "queue:payments",
		Conditions: map[string]interface{}{"min_backlog": 1000},
	}
	if err := store.UpsertPolicy(ctx, p); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	policies, err := store.ListPolicies(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(policies) != 1 || policies[0].ID != "pol-1" {
		t.Fatalf("unexpected policies: %+v", policies)
	}
	if policies[0].Conditions["min_backlog"] != 1000 {
		t.Fatalf("conditions not cloned properly")
	}
}

func TestPolicyStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertPolicy(ctx, domain.Policy{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestPolicyStoreSorted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	require.NoError(t, store.UpsertPolicy(ctx, domain.Policy{ID: "pol-c"}))
	require.NoError(t, store.UpsertPolicy(ctx, domain.Policy{ID: "pol-a"}))
	require.NoError(t, store.UpsertPolicy(ctx, domain.Policy{ID: "pol-b"}))

	policies, _ := store.ListPolicies(ctx)
	if policies[0].ID != "pol-a" || policies[1].ID != "pol-b" || policies[2].ID != "pol-c" {
		t.Fatalf("policies not sorted: %v", []string{policies[0].ID, policies[1].ID, policies[2].ID})
	}
}

// --- Owner Store ---

func TestOwnerStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	o := domain.Owner{ID: "team-payments", WorkspaceID: "ws-1", TeamName: "Payments", SlackChannel: "#payments-alerts"}
	if err := store.UpsertOwner(ctx, o); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	got, err := store.GetOwner(ctx, "team-payments")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.TeamName != "Payments" {
		t.Fatalf("unexpected owner: %+v", got)
	}

	owners, err := store.ListOwners(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(owners) != 1 {
		t.Fatalf("expected 1 owner, got %d", len(owners))
	}

	_, err = store.GetOwner(ctx, "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestOwnerStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertOwner(ctx, domain.Owner{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

// --- SLO Store ---

func TestSLOStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	sloStore := store.SLOs()

	slo := domain.SLO{ID: "slo-1", WorkspaceID: "ws-1", QueueID: "q-1", Name: "Latency P99", Metric: "latency_p99", Target: 500.0, Window: "7d"}
	if err := sloStore.UpsertSLO(ctx, slo); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	got, err := sloStore.GetSLO(ctx, "slo-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "Latency P99" || got.Target != 500.0 {
		t.Fatalf("unexpected slo: %+v", got)
	}

	slos, err := sloStore.ListSLOs(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(slos) != 1 {
		t.Fatalf("expected 1 SLO, got %d", len(slos))
	}

	// Delete
	if err := sloStore.DeleteSLO(ctx, "slo-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, err = sloStore.GetSLO(ctx, "slo-1")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	// Delete nonexistent
	err = sloStore.DeleteSLO(ctx, "nonexistent")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for delete of nonexistent, got %v", err)
	}
}

func TestSLOStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.SLOs().UpsertSLO(ctx, domain.SLO{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

// --- Remediation Store ---

func TestRemediationStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Now().UTC()

	plan := domain.RemediationPlan{
		ID: "rem-1", WorkspaceID: "ws-1", IncidentID: "inc-1",
		Status: "pending", Summary: "Scale up workers",
		RequiredApprovals: []string{"admin"},
		Steps: []domain.RemediationStep{{Step: 1, Action: "scale_up", Target: "pool-a", Parameters: map[string]interface{}{"count": 5}}},
		Rollback: []string{"scale_down"}, Evidence: []string{"metric:backlog"},
		CreatedAt: now,
	}
	if err := store.UpsertRemediationPlan(ctx, plan); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	plans, err := store.ListRemediationPlans(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(plans) != 1 || plans[0].ID != "rem-1" {
		t.Fatalf("unexpected plans: %+v", plans)
	}
	if len(plans[0].Steps) != 1 || plans[0].Steps[0].Parameters["count"] != 5 {
		t.Fatalf("steps not cloned correctly")
	}
}

func TestRemediationStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertRemediationPlan(ctx, domain.RemediationPlan{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

// --- Deployment Store ---

func TestDeploymentStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Now().UTC()

	dep := domain.Deployment{ID: "dep-1", WorkspaceID: "ws-1", Service: "payments", SHA: "abc123", Environment: "prod", DeployedAt: now}
	if err := store.UpsertDeployment(ctx, dep); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	deployments, err := store.ListDeployments(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(deployments) != 1 || deployments[0].SHA != "abc123" {
		t.Fatalf("unexpected deployments: %+v", deployments)
	}
}

func TestDeploymentStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertDeployment(ctx, domain.Deployment{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

// --- Maintenance Window Store ---

func TestMaintenanceWindowStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	mwStore := store.MaintenanceWindows()
	now := time.Now().UTC()

	mw := domain.MaintenanceWindow{
		ID: "mw-1", WorkspaceID: "ws-1", Title: "Deploy window",
		StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour),
		QueueIDs: []string{"q-1"}, SuppressAlerts: true,
	}
	if err := mwStore.UpsertMaintenanceWindow(ctx, mw); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	got, err := mwStore.GetMaintenanceWindow(ctx, "mw-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title != "Deploy window" {
		t.Fatalf("unexpected mw: %+v", got)
	}

	windows, err := mwStore.ListMaintenanceWindows(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(windows) != 1 {
		t.Fatalf("expected 1 window, got %d", len(windows))
	}

	active, err := mwStore.ListActiveWindows(ctx, now)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if len(active) != 1 {
		t.Fatalf("expected 1 active window, got %d", len(active))
	}

	// Delete
	if err := mwStore.DeleteMaintenanceWindow(ctx, "mw-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, err = mwStore.GetMaintenanceWindow(ctx, "mw-1")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	err = mwStore.DeleteMaintenanceWindow(ctx, "nonexistent")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for nonexistent, got %v", err)
	}
}

func TestMaintenanceWindowStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.MaintenanceWindows().UpsertMaintenanceWindow(ctx, domain.MaintenanceWindow{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

// --- Worker Pool Store ---

func TestWorkerPoolStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	pool := domain.WorkerPool{ID: "pool-a", WorkspaceID: "ws-1", Service: "payments", Technology: domain.TechnologySidekiq, Environment: "prod", Region: "us-east-1", DesiredCapacity: 10, ActualCapacity: 8}
	if err := store.UpsertWorkerPool(ctx, pool); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	got, err := store.GetWorkerPool(ctx, "pool-a")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Service != "payments" || got.DesiredCapacity != 10 {
		t.Fatalf("unexpected pool: %+v", got)
	}

	pools, err := store.ListWorkerPools(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(pools) != 1 {
		t.Fatalf("expected 1 pool, got %d", len(pools))
	}

	_, err = store.GetWorkerPool(ctx, "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestWorkerPoolStoreEmptyID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertWorkerPool(ctx, domain.WorkerPool{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

// --- Context Cancellation ---

func TestStoresCancelledContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := memory.NewStore()

	tests := []struct {
		name string
		fn   func() error
	}{
		{name: "UpsertWorker", fn: func() error { return store.UpsertWorker(ctx, domain.Worker{ID: "w"}) }},
		{name: "ListWorkers", fn: func() error { _, err := store.ListWorkers(ctx, domain.WorkerFilters{}); return err }},
		{name: "GetWorker", fn: func() error { _, err := store.GetWorker(ctx, "w"); return err }},
		{name: "UpsertAttempt", fn: func() error { return store.UpsertAttempt(ctx, domain.Attempt{ID: "a"}) }},
		{name: "UpsertIncident", fn: func() error { return store.UpsertIncident(ctx, domain.Incident{ID: "i"}) }},
		{name: "UpsertPolicy", fn: func() error { return store.UpsertPolicy(ctx, domain.Policy{ID: "p"}) }},
		{name: "UpsertOwner", fn: func() error { return store.UpsertOwner(ctx, domain.Owner{ID: "o"}) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.fn(); err == nil {
				t.Fatal("expected context error")
			}
		})
	}
}
