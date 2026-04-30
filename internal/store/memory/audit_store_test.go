// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestAuditStore_AppendAndList(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()

	entry := domain.AuditEntry{
		ID:          "audit-1",
		WorkspaceID: "ws-1",
		Action:      "test_action",
		Actor:       "tester",
		TargetType:  "queue",
		TargetID:    "q-1",
		CreatedAt:   time.Now().UTC(),
	}

	if err := s.AppendAuditEntry(ctx, entry); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entries, err := s.ListAuditEntries(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].ID != "audit-1" {
		t.Errorf("expected ID audit-1, got %s", entries[0].ID)
	}
}

func TestAuditStore_Ordering(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	for i, id := range []string{"a-old", "a-new"} {
		require.NoError(t, s.AppendAuditEntry(ctx, domain.AuditEntry{
			ID:        id,
			Action:    "test",
			CreatedAt: now.Add(time.Duration(i) * time.Minute),
		}))
	}

	entries, _ := s.ListAuditEntries(ctx)
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	// Most recent first
	if entries[0].ID != "a-new" {
		t.Errorf("expected newest first, got %s", entries[0].ID)
	}
}

func TestAuditStore_CancelledContext(t *testing.T) {
	s := memory.NewStore()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "x"}); err == nil {
		t.Error("expected error for cancelled context")
	}
	if _, err := s.ListAuditEntries(ctx); err == nil {
		t.Error("expected error for cancelled context")
	}
}

func TestListAuditEntriesFiltered_ByTargetType(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a1", TargetType: "queue", TargetID: "q1", CreatedAt: now})
	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a2", TargetType: "worker", TargetID: "w1", CreatedAt: now.Add(time.Second)})
	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a3", TargetType: "queue", TargetID: "q2", CreatedAt: now.Add(2 * time.Second)})

	entries, err := s.ListAuditEntriesFiltered(ctx, "queue", "", 0)
	if err != nil {
		t.Fatalf("ListAuditEntriesFiltered: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 queue entries, got %d", len(entries))
	}
	for _, e := range entries {
		if e.TargetType != "queue" {
			t.Errorf("expected target type queue, got %s", e.TargetType)
		}
	}
}

func TestListAuditEntriesFiltered_ByTargetID(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a1", TargetType: "queue", TargetID: "q1", CreatedAt: now})
	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a2", TargetType: "queue", TargetID: "q2", CreatedAt: now.Add(time.Second)})

	entries, err := s.ListAuditEntriesFiltered(ctx, "", "q1", 0)
	if err != nil {
		t.Fatalf("ListAuditEntriesFiltered: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry for q1, got %d", len(entries))
	}
	if entries[0].TargetID != "q1" {
		t.Errorf("expected target ID q1, got %s", entries[0].TargetID)
	}
}

func TestListAuditEntriesFiltered_CombinedFilters(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a1", TargetType: "queue", TargetID: "q1", CreatedAt: now})
	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a2", TargetType: "worker", TargetID: "q1", CreatedAt: now.Add(time.Second)})
	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a3", TargetType: "queue", TargetID: "q2", CreatedAt: now.Add(2 * time.Second)})

	entries, err := s.ListAuditEntriesFiltered(ctx, "queue", "q1", 0)
	if err != nil {
		t.Fatalf("ListAuditEntriesFiltered: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry (queue+q1), got %d", len(entries))
	}
	if entries[0].ID != "a1" {
		t.Errorf("expected a1, got %s", entries[0].ID)
	}
}

func TestListAuditEntriesFiltered_NoMatch(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()

	s.AppendAuditEntry(ctx, domain.AuditEntry{ID: "a1", TargetType: "queue", TargetID: "q1", CreatedAt: time.Now()})

	entries, err := s.ListAuditEntriesFiltered(ctx, "worker", "", 0)
	if err != nil {
		t.Fatalf("ListAuditEntriesFiltered: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(entries))
	}
}

func TestListAuditEntriesFiltered_WithLimit(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	for i := 0; i < 5; i++ {
		s.AppendAuditEntry(ctx, domain.AuditEntry{
			ID:         domain.AuditEntry{}.ID, // will be set below
			TargetType: "queue",
			CreatedAt:  now.Add(time.Duration(i) * time.Second),
		})
	}
	// Re-add with proper IDs
	s2 := memory.NewStore()
	for i := 0; i < 5; i++ {
		s2.AppendAuditEntry(ctx, domain.AuditEntry{
			ID:         "a" + string(rune('0'+i)),
			TargetType: "queue",
			CreatedAt:  now.Add(time.Duration(i) * time.Second),
		})
	}

	entries, err := s2.ListAuditEntriesFiltered(ctx, "queue", "", 2)
	if err != nil {
		t.Fatalf("ListAuditEntriesFiltered: %v", err)
	}
	if len(entries) != 2 {
		t.Errorf("expected 2 entries with limit, got %d", len(entries))
	}
}

func TestCloneAuditEntry_DeepCopy(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()

	original := domain.AuditEntry{
		ID:         "a1",
		Action:     "test",
		TargetType: "queue",
		TargetID:   "q1",
		Detail:     map[string]interface{}{"key": "value"},
		CreatedAt:  time.Now().UTC(),
	}

	s.AppendAuditEntry(ctx, original)

	entries, _ := s.ListAuditEntries(ctx)
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}

	// Modify the returned entry's detail map
	entries[0].Detail["key"] = "modified"

	// Re-fetch and verify original is not modified
	entries2, _ := s.ListAuditEntries(ctx)
	if entries2[0].Detail["key"] == "modified" {
		t.Error("cloneAuditEntry should deep-copy Detail map")
	}
}
