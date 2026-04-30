// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
	memory "github.com/workergraph/workergraph/internal/store/memory"
)

func TestQueueStoreCRUD(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	q := domain.Queue{
		ID:          "q-1",
		WorkspaceID: "ws-1",
		Name:        "payments",
		Technology:  domain.TechnologySidekiq,
		Environment: "production",
		Status:      domain.QueueStatusHealthy,
		OwnerID:     "team-pay",
		RiskScore:   0.5,
	}
	if err := store.UpsertQueue(ctx, q); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	got, err := store.GetQueue(ctx, "q-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "payments" || got.WorkspaceID != "ws-1" {
		t.Fatalf("unexpected queue: %+v", got)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatal("expected timestamps to be set")
	}
}

func TestQueueStoreGetNonexistent(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	_, err := store.GetQueue(ctx, "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestQueueStoreEmptyID(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertQueue(ctx, domain.Queue{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestQueueStoreListFilters(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	queues := []domain.Queue{
		{ID: "q-1", WorkspaceID: "ws-1", Status: domain.QueueStatusHealthy, Technology: domain.TechnologySidekiq, Environment: "prod", OwnerID: "team-a", RiskScore: 0.95},
		{ID: "q-2", WorkspaceID: "ws-1", Status: domain.QueueStatusDegraded, Technology: domain.TechnologyCelery, Environment: "staging", OwnerID: "team-b", RiskScore: 0.3},
		{ID: "q-3", WorkspaceID: "ws-2", Status: domain.QueueStatusHealthy, Technology: domain.TechnologySidekiq, Environment: "prod", OwnerID: "team-a", RiskScore: 0.75},
		{ID: "q-4", WorkspaceID: "ws-1", Status: domain.QueueStatusStalled, Technology: domain.TechnologyBullMQ, Environment: "prod", OwnerID: "team-c", RiskScore: 0.1},
	}
	for _, q := range queues {
		store.UpsertQueue(ctx, q)
	}

	tests := []struct {
		name    string
		filters domain.QueueFilters
		want    int
	}{
		{"by status", domain.QueueFilters{Status: domain.QueueStatusHealthy}, 2},
		{"by technology", domain.QueueFilters{Technology: domain.TechnologySidekiq}, 2},
		{"by environment", domain.QueueFilters{Environment: "prod"}, 3},
		{"by workspace", domain.QueueFilters{WorkspaceID: "ws-1"}, 3},
		{"by owner", domain.QueueFilters{OwnerID: "team-a"}, 2},
		{"by risk level critical", domain.QueueFilters{RiskLevel: domain.RiskLevelCritical}, 1},
		{"combined filters", domain.QueueFilters{WorkspaceID: "ws-1", Status: domain.QueueStatusHealthy}, 1},
		{"no filters", domain.QueueFilters{}, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := store.ListQueues(ctx, tt.filters)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			if len(result) != tt.want {
				t.Fatalf("expected %d queues, got %d", tt.want, len(result))
			}
		})
	}
}

func TestQueueStoreListPagination(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	for i := 0; i < 10; i++ {
		store.UpsertQueue(ctx, domain.Queue{ID: string(rune('a' + i))})
	}

	t.Run("limit", func(t *testing.T) {
		result, err := store.ListQueues(ctx, domain.QueueFilters{Limit: 3})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(result) != 3 {
			t.Fatalf("expected 3, got %d", len(result))
		}
	})

	t.Run("offset", func(t *testing.T) {
		result, err := store.ListQueues(ctx, domain.QueueFilters{Offset: 8})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(result) != 2 {
			t.Fatalf("expected 2, got %d", len(result))
		}
	})

	t.Run("limit and offset", func(t *testing.T) {
		result, err := store.ListQueues(ctx, domain.QueueFilters{Limit: 2, Offset: 5})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(result) != 2 {
			t.Fatalf("expected 2, got %d", len(result))
		}
	})
}

func TestQueueStoreConcurrentUpsertList(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		id := string(rune('A' + i%26))
		go func() {
			defer wg.Done()
			store.UpsertQueue(ctx, domain.Queue{ID: id, Status: domain.QueueStatusHealthy})
		}()
		go func() {
			defer wg.Done()
			store.ListQueues(ctx, domain.QueueFilters{})
		}()
	}
	wg.Wait()
}

func TestQueueStoreUpsertPreservesCreatedAt(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	store.UpsertQueue(ctx, domain.Queue{ID: "q-1", Name: "v1"})
	first, _ := store.GetQueue(ctx, "q-1")

	store.UpsertQueue(ctx, domain.Queue{ID: "q-1", Name: "v2"})
	second, _ := store.GetQueue(ctx, "q-1")

	if second.Name != "v2" {
		t.Fatalf("expected updated name v2, got %s", second.Name)
	}
	if !second.CreatedAt.Equal(first.CreatedAt) {
		t.Fatal("CreatedAt should be preserved on update")
	}
}

func TestQueueStoreSorted(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	store.UpsertQueue(ctx, domain.Queue{ID: "q-c"})
	store.UpsertQueue(ctx, domain.Queue{ID: "q-a"})
	store.UpsertQueue(ctx, domain.Queue{ID: "q-b"})

	result, _ := store.ListQueues(ctx, domain.QueueFilters{})
	if result[0].ID != "q-a" || result[1].ID != "q-b" || result[2].ID != "q-c" {
		t.Fatalf("expected sorted order, got %v", []string{result[0].ID, result[1].ID, result[2].ID})
	}
}

func TestQueueStoreCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := memory.NewStore()

	if err := store.UpsertQueue(ctx, domain.Queue{ID: "q"}); err == nil {
		t.Fatal("expected context error")
	}
	if _, err := store.GetQueue(ctx, "q"); err == nil {
		t.Fatal("expected context error")
	}
	if _, err := store.ListQueues(ctx, domain.QueueFilters{}); err == nil {
		t.Fatal("expected context error")
	}
}
