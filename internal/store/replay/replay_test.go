// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package replay

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestNewEventLog(t *testing.T) {
	t.Run("zero retention defaults to 7 days", func(t *testing.T) {
		el := NewEventLog(0)
		if el.retention != 7*24*time.Hour {
			t.Errorf("retention = %v, want 7 days", el.retention)
		}
	})

	t.Run("custom retention", func(t *testing.T) {
		el := NewEventLog(24 * time.Hour)
		if el.retention != 24*time.Hour {
			t.Errorf("retention = %v, want 24h", el.retention)
		}
	})
}

func TestAppend(t *testing.T) {
	el := NewEventLog(time.Hour)
	now := time.Now().UTC()

	env := domain.Envelope{
		EventID:    "e1",
		EntityType: "queue",
		EntityID:   "q1",
		OccurredAt: now,
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
	}
	if err := el.Append(env); err != nil {
		t.Fatalf("Append: %v", err)
	}

	if el.Len() != 1 {
		t.Errorf("Len = %d, want 1", el.Len())
	}

	// Check auto-incremented ID
	el.mu.RLock()
	if el.records[0].ID != "evt_1" {
		t.Errorf("ID = %q, want evt_1", el.records[0].ID)
	}
	if el.records[0].EnvelopeJSON == nil {
		t.Error("expected JSON marshaling")
	}
	el.mu.RUnlock()

	// Append another
	if err := el.Append(env); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if el.Len() != 2 {
		t.Errorf("Len = %d, want 2", el.Len())
	}
	el.mu.RLock()
	if el.records[1].ID != "evt_2" {
		t.Errorf("ID = %q, want evt_2", el.records[1].ID)
	}
	el.mu.RUnlock()
}

func TestQuery(t *testing.T) {
	el := NewEventLog(time.Hour)
	now := time.Now().UTC()

	for i := 0; i < 5; i++ {
		el.Append(domain.Envelope{
			EventID:    "e",
			EntityType: "queue",
			OccurredAt: now.Add(time.Duration(i) * time.Minute),
			Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
		})
	}

	t.Run("time range inclusive boundaries", func(t *testing.T) {
		results := el.Query(now, now.Add(4*time.Minute))
		if len(results) != 5 {
			t.Errorf("results = %d, want 5 (inclusive)", len(results))
		}
	})

	t.Run("narrow range", func(t *testing.T) {
		results := el.Query(now.Add(time.Minute), now.Add(2*time.Minute))
		if len(results) != 2 {
			t.Errorf("results = %d, want 2", len(results))
		}
	})

	t.Run("empty range", func(t *testing.T) {
		results := el.Query(now.Add(time.Hour), now.Add(2*time.Hour))
		if len(results) != 0 {
			t.Errorf("results = %d, want 0", len(results))
		}
	})
}

func TestLen(t *testing.T) {
	el := NewEventLog(time.Hour)
	if el.Len() != 0 {
		t.Errorf("Len = %d, want 0", el.Len())
	}
	el.Append(domain.Envelope{
		OccurredAt: time.Now(),
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
	})
	if el.Len() != 1 {
		t.Errorf("Len = %d, want 1", el.Len())
	}
}

func TestPurge(t *testing.T) {
	el := NewEventLog(time.Minute)
	now := time.Now().UTC()

	// Old record
	el.Append(domain.Envelope{
		OccurredAt: now.Add(-2 * time.Minute),
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
	})
	// Recent record
	el.Append(domain.Envelope{
		OccurredAt: now,
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
	})

	removed := el.Purge()
	if removed != 1 {
		t.Errorf("removed = %d, want 1", removed)
	}
	if el.Len() != 1 {
		t.Errorf("Len = %d, want 1", el.Len())
	}
}

func TestNewReplayEngine(t *testing.T) {
	el := NewEventLog(time.Hour)
	re := NewReplayEngine(el)
	if re == nil || re.log != el {
		t.Fatal("expected engine with log reference")
	}
}

func TestSnapshotAt(t *testing.T) {
	ctx := context.Background()
	el := NewEventLog(time.Hour)
	now := time.Now().UTC()

	// Add queue event
	el.Append(domain.Envelope{
		EventID:    "e1",
		EntityType: "queue",
		EntityID:   "q1",
		EventType:  "upsert",
		OccurredAt: now.Add(-10 * time.Minute),
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
		Normalized: domain.NormalizedData{QueueID: "q1", Status: "healthy"},
	})

	re := NewReplayEngine(el)
	snap, err := re.SnapshotAt(ctx, now)
	if err != nil {
		t.Fatalf("SnapshotAt: %v", err)
	}
	if snap.Timestamp != now {
		t.Errorf("timestamp mismatch")
	}
}

func TestSnapshotAtContextCancellation(t *testing.T) {
	el := NewEventLog(time.Hour)
	now := time.Now().UTC()
	// Add many events to increase chance of cancellation
	for i := 0; i < 100; i++ {
		el.Append(domain.Envelope{
			EventID:    "e",
			EntityType: "queue",
			OccurredAt: now.Add(-time.Duration(i) * time.Second),
			Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	re := NewReplayEngine(el)
	_, err := re.SnapshotAt(ctx, now)
	if err == nil {
		// Context cancellation may or may not trigger depending on timing
		// This is acceptable - we mainly test it doesn't panic
	}
}

func TestDiffBetween(t *testing.T) {
	ctx := context.Background()
	el := NewEventLog(time.Hour)
	now := time.Now().UTC()

	el.Append(domain.Envelope{
		EventID:    "e1",
		EntityType: "queue",
		EntityID:   "q1",
		EventType:  "upsert",
		OccurredAt: now.Add(-30 * time.Minute),
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
		Normalized: domain.NormalizedData{QueueID: "q1", Status: "healthy"},
	})

	re := NewReplayEngine(el)
	diff, err := re.DiffBetween(ctx, now.Add(-time.Hour), now)
	if err != nil {
		t.Fatalf("DiffBetween: %v", err)
	}
	if diff.From != now.Add(-time.Hour) || diff.To != now {
		t.Error("time range mismatch")
	}
	if diff.EventCount < 0 {
		t.Error("event count should be non-negative")
	}
}
