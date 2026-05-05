// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package warroom

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"
)

// --- OT buffering and causal order ---

func TestSyncHub_ApplyOT_CausalOrder(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")

	sh.Connect("room-1", "user-1")

	// Apply OT operations in causal order
	for i := 0; i < 5; i++ {
		ot := &OperationalTransform{
			Type:     "insert",
			Position: i * 5,
			Text:     fmt.Sprintf("line%d", i),
			UserID:   "user-1",
			Version:  int64(i + 1),
		}
		sh.applyOT("room-1", ot)
	}

	sh.mu.RLock()
	buf := sh.otBuffers["room-1"]
	sh.mu.RUnlock()

	if len(buf) != 5 {
		t.Errorf("expected 5 OT entries, got %d", len(buf))
	}

	// Verify timestamps are non-zero and set by applyOT
	for i, entry := range buf {
		if entry.Timestamp.IsZero() {
			t.Errorf("OT entry %d has zero timestamp", i)
		}
	}
}

func TestSyncHub_ApplyOT_ConflictingConcurrentEdits(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")

	sh.Connect("room-1", "user-A")
	sh.Connect("room-1", "user-B")

	// Simulate concurrent edits from two users
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func(n int) {
			defer wg.Done()
			sh.applyOT("room-1", &OperationalTransform{
				Type:     "insert",
				Position: n,
				Text:     fmt.Sprintf("A-%d", n),
				UserID:   "user-A",
				Version:  int64(n),
			})
		}(i)
		go func(n int) {
			defer wg.Done()
			sh.applyOT("room-1", &OperationalTransform{
				Type:     "insert",
				Position: n,
				Text:     fmt.Sprintf("B-%d", n),
				UserID:   "user-B",
				Version:  int64(n),
			})
		}(i)
	}
	wg.Wait()

	sh.mu.RLock()
	buf := sh.otBuffers["room-1"]
	sh.mu.RUnlock()

	if len(buf) != 40 {
		t.Errorf("expected 40 OT entries from concurrent edits, got %d", len(buf))
	}
}

// --- Presence tests ---

func TestSyncHub_BroadcastPresence_UserList(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")

	sh.Connect("room-1", "user-1")
	sh.Connect("room-1", "user-2")

	users := sh.GetConnectedUsers("room-1")
	if len(users) != 2 {
		t.Errorf("expected 2 connected users, got %d", len(users))
	}

	// Verify user IDs are correct
	userSet := make(map[string]bool)
	for _, u := range users {
		userSet[u] = true
	}
	if !userSet["user-1"] || !userSet["user-2"] {
		t.Errorf("expected user-1 and user-2, got %v", users)
	}
}

func TestSyncHub_GetConnectedUsers_NoRoom(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)

	users := sh.GetConnectedUsers("nonexistent")
	if users != nil {
		t.Errorf("expected nil for nonexistent room, got %v", users)
	}
}

// --- Connect/Disconnect room count ---

func TestSyncHub_ConnectDisconnect_RoomCount(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Room 1", "admin")
	rs.CreateRoom("inc-2", "Room 2", "admin")

	sh.Connect("room-1", "user-1")
	sh.Connect("room-2", "user-2")
	if sh.RoomCount() != 2 {
		t.Errorf("expected 2 rooms, got %d", sh.RoomCount())
	}

	sh.Disconnect("room-1", "user-1")
	if sh.RoomCount() != 1 {
		t.Errorf("expected 1 room after disconnect, got %d", sh.RoomCount())
	}

	sh.Disconnect("room-2", "user-2")
	if sh.RoomCount() != 0 {
		t.Errorf("expected 0 rooms after all disconnect, got %d", sh.RoomCount())
	}
}

// --- Reconnect scenarios ---

func TestSyncHub_Reconnect(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")

	// Connect and disconnect
	client1, _ := sh.Connect("room-1", "user-1")
	if client1 == nil {
		t.Fatal("expected non-nil client")
	}
	sh.Disconnect("room-1", "user-1")

	// Reconnect same user
	client2, err := sh.Connect("room-1", "user-1")
	if err != nil {
		t.Fatalf("unexpected error on reconnect: %v", err)
	}
	if client2 == nil {
		t.Fatal("expected non-nil client after reconnect")
	}

	users := sh.GetConnectedUsers("room-1")
	if len(users) != 1 || users[0] != "user-1" {
		t.Errorf("expected user-1 after reconnect, got %v", users)
	}
}

func TestSyncHub_Disconnect_Nonexistent(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)

	// Should not panic
	sh.Disconnect("nonexistent-room", "user-1")
	sh.Disconnect("room-1", "nonexistent-user")
}

// --- Concurrent Connect+Disconnect+Broadcast race safety ---

func TestSyncHub_ConcurrentConnectDisconnectBroadcast(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "admin")

	var wg sync.WaitGroup

	// Concurrent connects
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			userID := fmt.Sprintf("user-%d", n)
			sh.Connect("room-1", userID)
		}(i)
	}

	// Concurrent disconnects
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			userID := fmt.Sprintf("user-%d", n)
			sh.Disconnect("room-1", userID)
		}(i)
	}

	// Concurrent broadcasts
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			sh.broadcastPresence("room-1")
		}(i)
	}

	wg.Wait()
	// Should not panic or deadlock
}

// --- Malformed/unknown message handling ---

func TestSyncHub_HandleMessage_NilMessage(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)

	err := sh.HandleMessage(context.Background(), nil)
	if err == nil {
		t.Error("expected error for nil message")
	}
}

func TestSyncHub_HandleMessage_EmptyRoomID(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)

	err := sh.HandleMessage(context.Background(), &SyncMessage{
		Type:   SyncJoin,
		RoomID: "",
	})
	if err == nil {
		t.Error("expected error for empty room_id")
	}
}

func TestSyncHub_HandleMessage_UnknownType(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)

	err := sh.HandleMessage(context.Background(), &SyncMessage{
		Type:   "nonexistent_type",
		RoomID: "room-1",
	})
	if err == nil {
		t.Error("expected error for unknown message type")
	}
}

func TestSyncHub_HandleMessage_MalformedAnnotationPayload(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")
	sh.Connect("room-1", "user-1")

	err := sh.HandleMessage(context.Background(), &SyncMessage{
		Type:    SyncAnnotation,
		RoomID:  "room-1",
		UserID:  "user-1",
		Payload: json.RawMessage(`not valid json`),
	})
	if err == nil {
		t.Error("expected error for malformed annotation payload")
	}
}

func TestSyncHub_HandleMessage_MalformedChecklistPayload(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")
	sh.Connect("room-1", "user-1")

	err := sh.HandleMessage(context.Background(), &SyncMessage{
		Type:    SyncChecklist,
		RoomID:  "room-1",
		UserID:  "user-1",
		Payload: json.RawMessage(`{{{`),
	})
	if err == nil {
		t.Error("expected error for malformed checklist payload")
	}
}

func TestSyncHub_HandleMessage_MalformedNotesPayload(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")
	sh.Connect("room-1", "user-1")

	err := sh.HandleMessage(context.Background(), &SyncMessage{
		Type:    SyncNotes,
		RoomID:  "room-1",
		UserID:  "user-1",
		Payload: json.RawMessage(`invalid`),
	})
	if err == nil {
		t.Error("expected error for malformed notes payload")
	}
}

func TestSyncHub_HandleMessage_MalformedStatusPayload(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")
	sh.Connect("room-1", "user-1")

	err := sh.HandleMessage(context.Background(), &SyncMessage{
		Type:    SyncStatusChange,
		RoomID:  "room-1",
		UserID:  "user-1",
		Payload: json.RawMessage(`not json`),
	})
	if err == nil {
		t.Error("expected error for malformed status payload")
	}
}

// --- SendFullState for new clients ---

func TestSyncHub_SendFullState_NewClient(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	room, _ := rs.CreateRoom("inc-1", "Test Room", "admin")
	rs.UpdateNotes(room.ID, "shared notes content")

	client, _ := sh.Connect(room.ID, "user-new")

	err := sh.SendFullState(room.ID, "user-new")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Read the sent message
	select {
	case data := <-client.SendChan:
		var msg SyncMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			t.Fatalf("failed to unmarshal: %v", err)
		}
		if msg.Type != SyncFullState {
			t.Errorf("expected full_state message, got %q", msg.Type)
		}
		if msg.UserID != "system" {
			t.Errorf("expected system user, got %q", msg.UserID)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for full state message")
	}
}

func TestSyncHub_SendFullState_NonexistentRoom(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)

	err := sh.SendFullState("nonexistent", "user-1")
	if err == nil {
		t.Error("expected error for nonexistent room")
	}
}

// --- GenerateEnhancedReport ---

func TestSyncHub_GenerateEnhancedReport_EmptyRoom(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	room, _ := rs.CreateRoom("inc-1", "Empty Room", "admin")

	report, err := sh.GenerateEnhancedReport(room.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report == nil {
		t.Fatal("expected non-nil report")
	}
	if len(report.ActiveParticipants) != 0 {
		t.Errorf("expected 0 active participants, got %d", len(report.ActiveParticipants))
	}
}

func TestSyncHub_GenerateEnhancedReport_WithParticipants(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	room, _ := rs.CreateRoom("inc-1", "Active Room", "admin")
	rs.UpdateNotes(room.ID, "investigation notes")

	sh.Connect(room.ID, "user-1")
	sh.Connect(room.ID, "user-2")

	report, err := sh.GenerateEnhancedReport(room.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(report.ActiveParticipants) != 2 {
		t.Errorf("expected 2 active participants, got %d", len(report.ActiveParticipants))
	}
	if report.SharedNotes != "investigation notes" {
		t.Errorf("expected notes content, got %q", report.SharedNotes)
	}
}

func TestSyncHub_GenerateEnhancedReport_NonexistentRoom(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)

	_, err := sh.GenerateEnhancedReport("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent room")
	}
}

// --- Notes with OT ---

func TestSyncHub_HandleNotes_WithOT(t *testing.T) {
	t.Parallel()
	rs := NewRoomStore()
	sh := NewSyncHub(rs)
	rs.CreateRoom("inc-1", "Test Room", "user-1")
	sh.Connect("room-1", "user-1")
	sh.Connect("room-1", "user-2")

	otPayload, _ := json.Marshal(map[string]interface{}{
		"content": "updated notes",
		"ot": map[string]interface{}{
			"type":     "insert",
			"position": 0,
			"text":     "updated notes",
			"user_id":  "user-1",
			"version":  1,
		},
	})

	err := sh.HandleMessage(context.Background(), &SyncMessage{
		Type:    SyncNotes,
		RoomID:  "room-1",
		UserID:  "user-1",
		Payload: otPayload,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify OT was buffered
	sh.mu.RLock()
	buf := sh.otBuffers["room-1"]
	sh.mu.RUnlock()
	if len(buf) != 1 {
		t.Errorf("expected 1 OT entry, got %d", len(buf))
	}
}
