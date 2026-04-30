// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestMaintenanceSuppressor_NoWindows(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ms := NewMaintenanceSuppressor(store.MaintenanceWindows(), store.Queues())

	incident := domain.Incident{ID: "inc-1", QueueIDs: []string{"q1"}}
	if ms.ShouldSuppress(context.Background(), incident) {
		t.Fatal("should not suppress when no windows exist")
	}
}

func TestMaintenanceSuppressor_ActiveWindow(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", Environment: "production"}))
	mwStore := store.MaintenanceWindows()
	require.NoError(t, mwStore.UpsertMaintenanceWindow(ctx, domain.MaintenanceWindow{
		ID:             "mw-1",
		StartTime:      time.Now().Add(-1 * time.Hour),
		EndTime:        time.Now().Add(1 * time.Hour),
		QueueIDs:       []string{"q1"},
		SuppressAlerts: true,
	}))

	ms := NewMaintenanceSuppressor(mwStore, store.Queues())
	incident := domain.Incident{ID: "inc-1", QueueIDs: []string{"q1"}}
	if !ms.ShouldSuppress(ctx, incident) {
		t.Fatal("should suppress during active window")
	}
}

func TestMaintenanceSuppressor_InactiveWindow(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	mwStore := store.MaintenanceWindows()
	require.NoError(t, mwStore.UpsertMaintenanceWindow(ctx, domain.MaintenanceWindow{
		ID:             "mw-1",
		StartTime:      time.Now().Add(-2 * time.Hour),
		EndTime:        time.Now().Add(-1 * time.Hour),
		QueueIDs:       []string{"q1"},
		SuppressAlerts: true,
	}))

	ms := NewMaintenanceSuppressor(mwStore, store.Queues())
	incident := domain.Incident{ID: "inc-1", QueueIDs: []string{"q1"}}
	if ms.ShouldSuppress(ctx, incident) {
		t.Fatal("should not suppress when window has expired")
	}
}

func TestMaintenanceSuppressor_FilterIncidents(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders"}))
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "payments"}))

	mwStore := store.MaintenanceWindows()
	require.NoError(t, mwStore.UpsertMaintenanceWindow(ctx, domain.MaintenanceWindow{
		ID:             "mw-1",
		StartTime:      time.Now().Add(-1 * time.Hour),
		EndTime:        time.Now().Add(1 * time.Hour),
		QueueIDs:       []string{"q1"},
		SuppressAlerts: true,
	}))

	ms := NewMaintenanceSuppressor(mwStore, store.Queues())
	incidents := []domain.Incident{
		{ID: "inc-1", QueueIDs: []string{"q1"}},
		{ID: "inc-2", QueueIDs: []string{"q2"}},
	}

	filtered := ms.FilterIncidents(ctx, incidents)
	if len(filtered) != 1 {
		t.Fatalf("expected 1 filtered incident, got %d", len(filtered))
	}
	if filtered[0].ID != "inc-2" {
		t.Fatal("wrong incident filtered")
	}
}

func TestMaintenanceWindow_IsActive(t *testing.T) {
	t.Parallel()
	now := time.Now()
	mw := domain.MaintenanceWindow{
		StartTime: now.Add(-1 * time.Hour),
		EndTime:   now.Add(1 * time.Hour),
	}
	if !mw.IsActive(now) {
		t.Fatal("window should be active")
	}
	if mw.IsActive(now.Add(2 * time.Hour)) {
		t.Fatal("window should not be active after end")
	}
}

func TestMaintenanceWindow_CoversQueue(t *testing.T) {
	t.Parallel()
	mw := domain.MaintenanceWindow{
		QueueIDs:     []string{"q1", "q2"},
		Environments: []string{"production"},
	}

	if !mw.CoversQueue("q1", "production") {
		t.Fatal("should cover q1 in production")
	}
	if mw.CoversQueue("q3", "production") {
		t.Fatal("should not cover q3")
	}
	if mw.CoversQueue("q1", "staging") {
		t.Fatal("should not cover staging")
	}
}

func TestPostWindowHealthCheck(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", Status: domain.QueueStatusHealthy}))

	ms := NewMaintenanceSuppressor(store.MaintenanceWindows(), store.Queues())
	window := domain.MaintenanceWindow{
		ID:       "mw-1",
		Title:    "Deploy",
		QueueIDs: []string{"q1"},
		EndTime:  time.Now().Add(-5 * time.Minute),
	}

	report, err := ms.PostWindowHealthCheck(ctx, window)
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	if !report.AllHealthy {
		t.Fatal("expected all healthy")
	}
	if len(report.Queues) != 1 {
		t.Fatalf("expected 1 queue check, got %d", len(report.Queues))
	}
}
