// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package replay

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestTimeTravelEngine_CreateSession(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now()
	for i := 0; i < 5; i++ {
		env := domain.Envelope{
			EventID:    "evt",
			EntityID:   "q-1",
			EntityType: "queue",
			EventType:  "queue.updated",
			OccurredAt: now.Add(time.Duration(i) * time.Minute),
			Source:     domain.SourceInfo{Technology: "sidekiq"},
		}
		log.Append(env)
	}

	tt := NewTimeTravelEngine(log)
	session, err := tt.CreateSession(context.Background(), now.Add(-1*time.Hour), now.Add(1*time.Hour))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.TotalSteps != 5 {
		t.Fatalf("expected 5 steps, got %d", session.TotalSteps)
	}
}

func TestTimeTravelEngine_StepForwardBackward(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now()
	for i := 0; i < 3; i++ {
		env := domain.Envelope{
			EventID:    "evt",
			EntityID:   "q-1",
			EntityType: "queue",
			EventType:  "queue.updated",
			OccurredAt: now.Add(time.Duration(i) * time.Minute),
			Source:     domain.SourceInfo{Technology: "sidekiq"},
			Normalized: domain.NormalizedData{QueueID: "q-1"},
		}
		log.Append(env)
	}

	tt := NewTimeTravelEngine(log)
	session, _ := tt.CreateSession(context.Background(), now.Add(-1*time.Hour), now.Add(1*time.Hour))
	ctx := context.Background()

	// Step forward
	snap, err := tt.StepForward(ctx, session.ID)
	if err != nil {
		t.Fatalf("step forward failed: %v", err)
	}
	if snap.StepIndex != 0 {
		t.Fatalf("expected step 0, got %d", snap.StepIndex)
	}
	if !snap.CanStepForward {
		t.Fatal("expected CanStepForward=true")
	}

	// Step forward again
	snap, err = tt.StepForward(ctx, session.ID)
	if err != nil {
		t.Fatalf("step forward 2 failed: %v", err)
	}
	if snap.StepIndex != 1 {
		t.Fatalf("expected step 1, got %d", snap.StepIndex)
	}

	// Step backward
	snap, err = tt.StepBackward(ctx, session.ID)
	if err != nil {
		t.Fatalf("step backward failed: %v", err)
	}
	if snap.StepIndex != 0 {
		t.Fatalf("expected step 0, got %d", snap.StepIndex)
	}
	if !snap.CanStepForward {
		t.Fatal("expected CanStepForward=true")
	}
	if snap.CanStepBackward {
		t.Fatal("expected CanStepBackward=false at step 0")
	}
}

func TestTimeTravelEngine_JumpToStep(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now()
	for i := 0; i < 5; i++ {
		env := domain.Envelope{
			EventID:    "evt",
			EntityID:   "q-1",
			EntityType: "queue",
			EventType:  "queue.updated",
			OccurredAt: now.Add(time.Duration(i) * time.Minute),
			Source:     domain.SourceInfo{Technology: "sidekiq"},
		}
		log.Append(env)
	}

	tt := NewTimeTravelEngine(log)
	session, _ := tt.CreateSession(context.Background(), now.Add(-1*time.Hour), now.Add(1*time.Hour))
	ctx := context.Background()

	snap, err := tt.JumpToStep(ctx, session.ID, 3)
	if err != nil {
		t.Fatalf("jump failed: %v", err)
	}
	if snap.StepIndex != 3 {
		t.Fatalf("expected step 3, got %d", snap.StepIndex)
	}

	// Out of range
	_, err = tt.JumpToStep(ctx, session.ID, 99)
	if err == nil {
		t.Fatal("expected error for out-of-range step")
	}
}

func TestTimeTravelEngine_InvalidTimeRange(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	tt := NewTimeTravelEngine(log)
	_, err := tt.CreateSession(context.Background(), time.Now(), time.Now().Add(-1*time.Hour))
	if err == nil {
		t.Fatal("expected error for invalid time range")
	}
}

func TestTimeTravelEngine_SessionNotFound(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	tt := NewTimeTravelEngine(log)
	ctx := context.Background()

	_, err := tt.StepForward(ctx, "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent session")
	}
}

func TestTimeTravelEngine_GetSession(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now()
	for i := 0; i < 3; i++ {
		log.Append(domain.Envelope{
			EventID: "evt", EntityType: "queue", EntityID: "q-1",
			EventType: "queue.updated", OccurredAt: now.Add(time.Duration(i) * time.Minute),
			Source: domain.SourceInfo{Technology: "sidekiq"},
		})
	}
	tt := NewTimeTravelEngine(log)
	session, _ := tt.CreateSession(context.Background(), now.Add(-time.Hour), now.Add(time.Hour))

	t.Run("valid ID", func(t *testing.T) {
		got, err := tt.GetSession(session.ID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.ID != session.ID {
			t.Fatalf("ID = %q, want %q", got.ID, session.ID)
		}
	})

	t.Run("unknown ID", func(t *testing.T) {
		_, err := tt.GetSession("nonexistent")
		if err == nil {
			t.Fatal("expected error for unknown session")
		}
	})
}

func TestTimeTravelEngine_ReplayIncident(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now().UTC()

	for i := 0; i < 4; i++ {
		meta := map[string]interface{}{"name": "q-1"}
		if i%2 == 0 {
			meta["incident_id"] = "inc-42"
		}
		log.Append(domain.Envelope{
			EventID: "evt", EntityType: "queue", EntityID: "q-1",
			EventType: "queue.snapshot", OccurredAt: now.Add(-time.Duration(10-i) * time.Minute),
			Source: domain.SourceInfo{Technology: "sidekiq"}, SourceMetadata: meta,
		})
	}
	log.Append(domain.Envelope{
		EventID: "evt-inc", EntityType: "incident", EntityID: "inc-42",
		EventType: "incident.created", OccurredAt: now.Add(-2 * time.Minute),
		Source: domain.SourceInfo{Technology: "sidekiq"},
	})

	tt := NewTimeTravelEngine(log)
	ctx := context.Background()

	t.Run("relevant events filtered", func(t *testing.T) {
		result, err := tt.ReplayIncident(ctx, "inc-42", 2*time.Hour)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.TotalEvents < 3 {
			t.Fatalf("expected >= 3 events, got %d", result.TotalEvents)
		}
		if result.IncidentID != "inc-42" {
			t.Fatalf("IncidentID = %q", result.IncidentID)
		}
	})

	t.Run("empty incident ID", func(t *testing.T) {
		_, err := tt.ReplayIncident(ctx, "", time.Hour)
		if err == nil {
			t.Fatal("expected error for empty incident ID")
		}
	})

	t.Run("no matching events", func(t *testing.T) {
		emptyLog := NewEventLog(24 * time.Hour)
		emptyLog.Append(domain.Envelope{
			EventID: "evt", EntityType: "queue", EntityID: "q-1",
			EventType: "queue.snapshot", OccurredAt: now.Add(-5 * time.Minute),
			Source: domain.SourceInfo{Technology: "sidekiq"},
			SourceMetadata: map[string]interface{}{"name": "q-1"},
		})
		noMatchTT := NewTimeTravelEngine(emptyLog)
		_, err := noMatchTT.ReplayIncident(ctx, "inc-nonexistent", 2*time.Hour)
		if err == nil {
			t.Fatal("expected error for no matching events")
		}
	})

	t.Run("empty event log", func(t *testing.T) {
		emptyTT := NewTimeTravelEngine(NewEventLog(24 * time.Hour))
		_, err := emptyTT.ReplayIncident(ctx, "inc-42", 2*time.Hour)
		if err == nil {
			t.Fatal("expected error for empty log")
		}
	})
}

func TestTimeTravelEngine_CloseSession(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now()
	log.Append(domain.Envelope{
		EventID: "evt", EntityType: "queue", EntityID: "q-1",
		EventType: "queue.updated", OccurredAt: now,
		Source: domain.SourceInfo{Technology: "sidekiq"},
	})
	tt := NewTimeTravelEngine(log)
	session, _ := tt.CreateSession(context.Background(), now.Add(-time.Hour), now.Add(time.Hour))

	tt.CloseSession(session.ID)
	_, err := tt.GetSession(session.ID)
	if err == nil {
		t.Fatal("expected error after close")
	}

	// Double close should not panic
	tt.CloseSession(session.ID)
	tt.CloseSession("nonexistent")
}

func TestTimeTravelEngine_ListSessions(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now()
	log.Append(domain.Envelope{
		EventID: "evt", EntityType: "queue", EntityID: "q-1",
		EventType: "queue.updated", OccurredAt: now,
		Source: domain.SourceInfo{Technology: "sidekiq"},
	})
	tt := NewTimeTravelEngine(log)

	if sessions := tt.ListSessions(); len(sessions) != 0 {
		t.Fatalf("expected 0 sessions, got %d", len(sessions))
	}

	s1, _ := tt.CreateSession(context.Background(), now.Add(-time.Hour), now.Add(time.Hour))
	tt.CreateSession(context.Background(), now.Add(-2*time.Hour), now.Add(2*time.Hour))

	sessions := tt.ListSessions()
	if len(sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(sessions))
	}
	for _, s := range sessions {
		if s.records != nil {
			t.Fatal("records should be nil in listed sessions (privacy)")
		}
	}

	tt.CloseSession(s1.ID)
	if sessions := tt.ListSessions(); len(sessions) != 1 {
		t.Fatalf("expected 1 session after close, got %d", len(sessions))
	}
}

func TestMatchesIncident(t *testing.T) {
	tests := []struct {
		name       string
		env        domain.Envelope
		incidentID string
		want       bool
	}{
		{"entity type incident", domain.Envelope{EntityType: "incident"}, "inc-1", true},
		{"metadata match", domain.Envelope{EntityType: "queue", SourceMetadata: map[string]interface{}{"incident_id": "inc-1"}}, "inc-1", true},
		{"metadata mismatch", domain.Envelope{EntityType: "queue", SourceMetadata: map[string]interface{}{"incident_id": "inc-2"}}, "inc-1", false},
		{"no metadata", domain.Envelope{EntityType: "queue"}, "inc-1", false},
		{"no incident_id key", domain.Envelope{EntityType: "queue", SourceMetadata: map[string]interface{}{"other": "val"}}, "inc-1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := matchesIncident(tt.env, tt.incidentID)
			if got != tt.want {
				t.Fatalf("matchesIncident() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTimeTravelEngine_StepBackwardAtZero(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now()
	log.Append(domain.Envelope{
		EventID: "evt", EntityType: "queue", EntityID: "q-1",
		EventType: "queue.updated", OccurredAt: now,
		Source: domain.SourceInfo{Technology: "sidekiq"},
		Normalized: domain.NormalizedData{QueueID: "q-1"},
	})
	tt := NewTimeTravelEngine(log)
	ctx := context.Background()
	session, _ := tt.CreateSession(ctx, now.Add(-time.Hour), now.Add(time.Hour))

	// Step forward to step 0
	tt.StepForward(ctx, session.ID)

	// Backward at step 0 should fail
	_, err := tt.StepBackward(ctx, session.ID)
	if err == nil {
		t.Fatal("expected error at step 0")
	}
}

func TestTimeTravelEngine_ConcurrentGetAndClose(t *testing.T) {
	log := NewEventLog(24 * time.Hour)
	now := time.Now()
	log.Append(domain.Envelope{
		EventID: "evt", EntityType: "queue", EntityID: "q-1",
		EventType: "queue.updated", OccurredAt: now,
		Source: domain.SourceInfo{Technology: "sidekiq"},
	})
	tt := NewTimeTravelEngine(log)
	session, _ := tt.CreateSession(context.Background(), now.Add(-time.Hour), now.Add(time.Hour))

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			tt.GetSession(session.ID)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			tt.CloseSession(session.ID)
		}
	}()
	wg.Wait()
}
