// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	pgstore "github.com/workergraph/workergraph/internal/store/postgres"
)

// These integration tests require a running PostgreSQL instance.
// Set POSTGRES_DSN to run them, e.g.:
//
//	POSTGRES_DSN="postgres://user:pass@localhost:5432/workergraph_test?sslmode=disable" go test ./internal/store/postgres/ -v

func testStore(t *testing.T) *pgstore.Store {
	t.Helper()
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN not set; skipping integration test")
	}
	store, err := pgstore.NewStore(dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// Clean tables for test isolation
	for _, table := range []string{"queues", "jobs", "attempts", "workers", "worker_pools", "incidents", "policies", "remediation_plans", "deployments", "owners", "audit_entries"} {
		if _, err := store.DB().ExecContext(ctx, "DELETE FROM "+table); err != nil {
			t.Fatalf("clean %s: %v", table, err)
		}
	}
	return store
}

func TestQueueUpsertAndGet(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	queue := domain.Queue{
		ID:          "q-integration-1",
		WorkspaceID: "ws-test",
		Name:        "payments",
		Technology:  domain.TechnologySidekiq,
		Environment: "production",
		Status:      domain.QueueStatusHealthy,
		RiskScore:   42.5,
	}
	if err := store.Queues().UpsertQueue(ctx, queue); err != nil {
		t.Fatalf("upsert queue: %v", err)
	}

	got, err := store.Queues().GetQueue(ctx, "q-integration-1")
	if err != nil {
		t.Fatalf("get queue: %v", err)
	}
	if got.Name != "payments" || got.Technology != domain.TechnologySidekiq {
		t.Fatalf("unexpected queue: %+v", got)
	}
}

func TestQueueList(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	for _, q := range []domain.Queue{
		{ID: "q-list-1", Name: "a", Environment: "prod", Status: domain.QueueStatusHealthy},
		{ID: "q-list-2", Name: "b", Environment: "staging", Status: domain.QueueStatusDegraded},
	} {
		if err := store.Queues().UpsertQueue(ctx, q); err != nil {
			t.Fatalf("upsert: %v", err)
		}
	}

	all, err := store.Queues().ListQueues(ctx, domain.QueueFilters{Limit: 100})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) < 2 {
		t.Fatalf("expected at least 2 queues, got %d", len(all))
	}

	filtered, err := store.Queues().ListQueues(ctx, domain.QueueFilters{Environment: "prod", Limit: 100})
	if err != nil {
		t.Fatalf("list filtered: %v", err)
	}
	for _, q := range filtered {
		if q.Environment != "prod" {
			t.Fatalf("expected prod, got %s", q.Environment)
		}
	}
}

func TestIncidentUpsertAndGet(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)
	inc := domain.Incident{
		ID:          "inc-integration-1",
		WorkspaceID: "ws-test",
		IncType:     domain.IncidentTypeRetryStorm,
		Severity:    domain.IncidentSeveritySEV2,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"q-1"},
		FirstSeenAt: now,
	}
	if err := store.Incidents().UpsertIncident(ctx, inc); err != nil {
		t.Fatalf("upsert incident: %v", err)
	}

	got, err := store.Incidents().GetIncident(ctx, "inc-integration-1")
	if err != nil {
		t.Fatalf("get incident: %v", err)
	}
	if got.Severity != domain.IncidentSeveritySEV2 || got.Status != domain.IncidentStatusActive {
		t.Fatalf("unexpected incident: %+v", got)
	}
}

func TestOwnerUpsertAndList(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	owner := domain.Owner{
		ID:           "owner-integration-1",
		WorkspaceID:  "ws-test",
		TeamName:     "Platform",
		SlackChannel: "#platform-ops",
	}
	if err := store.Owners().UpsertOwner(ctx, owner); err != nil {
		t.Fatalf("upsert owner: %v", err)
	}

	owners, err := store.Owners().ListOwners(ctx)
	if err != nil {
		t.Fatalf("list owners: %v", err)
	}
	found := false
	for _, o := range owners {
		if o.ID == "owner-integration-1" {
			found = true
			if o.TeamName != "Platform" {
				t.Fatalf("unexpected team name: %s", o.TeamName)
			}
		}
	}
	if !found {
		t.Fatal("owner not found in list")
	}
}

func TestMigrationIdempotent(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()

	// Running Migrate twice should not fail
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}
