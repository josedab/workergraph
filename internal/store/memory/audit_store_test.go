package memory_test

import (
	"context"
	"testing"
	"time"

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
		_ = s.AppendAuditEntry(ctx, domain.AuditEntry{
			ID:        id,
			Action:    "test",
			CreatedAt: now.Add(time.Duration(i) * time.Minute),
		})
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
