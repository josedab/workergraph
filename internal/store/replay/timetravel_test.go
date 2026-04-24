package replay

import (
	"context"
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
