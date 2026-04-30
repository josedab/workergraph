// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package warroom

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRoomLifecycle(t *testing.T) {
	store := NewRoomStore()

	room, err := store.CreateRoom("inc-1", "Test Incident", "user-1")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	if room.Status != RoomStatusActive {
		t.Fatalf("expected active, got %s", room.Status)
	}

	if err := store.JoinRoom(room.ID, "user-1", "Alice", "commander"); err != nil {
		t.Fatalf("join room: %v", err)
	}
	if err := store.JoinRoom(room.ID, "user-2", "Bob", "responder"); err != nil {
		t.Fatalf("join room: %v", err)
	}

	// Duplicate join should be idempotent
	if err := store.JoinRoom(room.ID, "user-1", "Alice", "commander"); err != nil {
		t.Fatalf("duplicate join: %v", err)
	}

	got, err := store.GetRoom(room.ID)
	if err != nil {
		t.Fatalf("get room: %v", err)
	}
	if len(got.Participants) != 2 {
		t.Fatalf("expected 2 participants, got %d", len(got.Participants))
	}
}

func TestAnnotations(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test", "user-1")

	ann, err := store.AddAnnotation(room.ID, "user-1", "Started investigation", "action")
	if err != nil {
		t.Fatalf("add annotation: %v", err)
	}
	if ann.Text != "Started investigation" {
		t.Fatal("annotation text mismatch")
	}

	_, err = store.AddAnnotation(room.ID, "user-1", "", "action")
	if err == nil {
		t.Fatal("expected error for empty text")
	}
}

func TestChecklist(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test", "user-1")

	item, err := store.AddChecklistItem(room.ID, "Check logs")
	if err != nil {
		t.Fatalf("add checklist: %v", err)
	}
	if item.Checked {
		t.Fatal("new item should be unchecked")
	}

	if err := store.ToggleChecklistItem(room.ID, item.ID, "user-1"); err != nil {
		t.Fatalf("toggle: %v", err)
	}

	got, err := store.GetRoom(room.ID)
	require.NoError(t, err)
	if !got.Checklist[0].Checked {
		t.Fatal("item should be checked after toggle")
	}

	// Toggle back
	if err := store.ToggleChecklistItem(room.ID, item.ID, "user-1"); err != nil {
		t.Fatalf("toggle back: %v", err)
	}
	got, err = store.GetRoom(room.ID)
	require.NoError(t, err)
	if got.Checklist[0].Checked {
		t.Fatal("item should be unchecked after second toggle")
	}
}

func TestCursorUpdate(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test", "user-1")
	require.NoError(t, store.JoinRoom(room.ID, "user-1", "Alice", "commander"))

	if err := store.UpdateCursor(room.ID, "user-1", 100.5, 200.3); err != nil {
		t.Fatalf("update cursor: %v", err)
	}

	got, err := store.GetRoom(room.ID)
	require.NoError(t, err)
	if got.Participants[0].CursorX != 100.5 || got.Participants[0].CursorY != 200.3 {
		t.Fatal("cursor not updated")
	}
}

func TestResolveAndReport(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test", "user-1")
	// Set CreatedAt to a fixed time in the past to avoid zero-duration race.
	room.CreatedAt = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, store.JoinRoom(room.ID, "user-1", "Alice", "commander"))
	_, err := store.AddAnnotation(room.ID, "user-1", "Found issue", "finding")
	require.NoError(t, err)
	item, _ := store.AddChecklistItem(room.ID, "Verify fix")
	require.NoError(t, store.ToggleChecklistItem(room.ID, item.ID, "user-1"))

	if err := store.ResolveRoom(room.ID); err != nil {
		t.Fatalf("resolve: %v", err)
	}

	report, err := store.GeneratePostIncidentReport(room.ID)
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	if report.ParticipantCount != 1 {
		t.Fatalf("expected 1 participant, got %d", report.ParticipantCount)
	}
	if report.ChecklistDone != 1 {
		t.Fatalf("expected 1 done checklist, got %d", report.ChecklistDone)
	}
	if report.Duration <= 0 {
		t.Fatal("duration should be positive")
	}
}

func TestListRoomsFilter(t *testing.T) {
	store := NewRoomStore()
	store.CreateRoom("inc-1", "Active Room", "user-1")
	r2, _ := store.CreateRoom("inc-2", "Resolved Room", "user-1")
	store.ResolveRoom(r2.ID)

	active := store.ListRooms(RoomStatusActive)
	if len(active) != 1 {
		t.Fatalf("expected 1 active room, got %d", len(active))
	}

	all := store.ListRooms("")
	if len(all) != 2 {
		t.Fatalf("expected 2 total rooms, got %d", len(all))
	}
}

func TestCreateRoomValidation(t *testing.T) {
	store := NewRoomStore()
	_, err := store.CreateRoom("", "Test", "user-1")
	if err == nil {
		t.Fatal("expected error for empty incident ID")
	}
}
