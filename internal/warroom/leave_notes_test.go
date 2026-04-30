// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package warroom

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLeaveRoom(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test", "user-1")
	require.NoError(t, store.JoinRoom(room.ID, "user-1", "Alice", "commander"))
	require.NoError(t, store.JoinRoom(room.ID, "user-2", "Bob", "responder"))

	t.Run("valid user leaves", func(t *testing.T) {
		if err := store.LeaveRoom(room.ID, "user-1"); err != nil {
			t.Fatalf("leave: %v", err)
		}
		got, _ := store.GetRoom(room.ID)
		if got.Participants[0].Active {
			t.Error("expected user-1 to be inactive")
		}
		if !got.Participants[1].Active {
			t.Error("user-2 should still be active")
		}
	})

	t.Run("unknown room returns error", func(t *testing.T) {
		if err := store.LeaveRoom("nonexistent", "user-1"); err == nil {
			t.Fatal("expected error for unknown room")
		}
	})

	t.Run("user not in room is no-op", func(t *testing.T) {
		if err := store.LeaveRoom(room.ID, "user-999"); err != nil {
			t.Fatalf("expected no error for missing user, got %v", err)
		}
	})

	t.Run("last participant leaves", func(t *testing.T) {
		r2, _ := store.CreateRoom("inc-2", "Solo", "user-1")
		require.NoError(t, store.JoinRoom(r2.ID, "user-1", "Alice", "commander"))
		if err := store.LeaveRoom(r2.ID, "user-1"); err != nil {
			t.Fatalf("leave: %v", err)
		}
		got, _ := store.GetRoom(r2.ID)
		if got.Participants[0].Active {
			t.Error("expected last participant to be inactive")
		}
	})
}

func TestUpdateNotes(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test", "user-1")

	t.Run("valid update", func(t *testing.T) {
		if err := store.UpdateNotes(room.ID, "Investigation notes here"); err != nil {
			t.Fatalf("update notes: %v", err)
		}
		got, _ := store.GetRoom(room.ID)
		if got.SharedNotes != "Investigation notes here" {
			t.Errorf("notes = %q", got.SharedNotes)
		}
	})

	t.Run("unknown room returns error", func(t *testing.T) {
		if err := store.UpdateNotes("nonexistent", "notes"); err == nil {
			t.Fatal("expected error for unknown room")
		}
	})

	t.Run("empty notes accepted", func(t *testing.T) {
		if err := store.UpdateNotes(room.ID, ""); err != nil {
			t.Fatalf("update with empty: %v", err)
		}
		got, _ := store.GetRoom(room.ID)
		if got.SharedNotes != "" {
			t.Errorf("expected empty notes, got %q", got.SharedNotes)
		}
	})

	t.Run("concurrent updates", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				store.UpdateNotes(room.ID, "concurrent note")
			}(i)
		}
		wg.Wait()
		// No panic = success; verify final state is valid
		got, err := store.GetRoom(room.ID)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.SharedNotes != "concurrent note" {
			t.Errorf("notes = %q", got.SharedNotes)
		}
	})
}
