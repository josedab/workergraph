// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package warroom

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSyncHub_ConnectDisconnect(t *testing.T) {
	store := NewRoomStore()
	store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	room := store.ListRooms("")[0]
	client, err := hub.Connect(room.ID, "user-1")
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if client.UserID != "user-1" {
		t.Fatalf("expected user-1, got %s", client.UserID)
	}

	users := hub.GetConnectedUsers(room.ID)
	if len(users) != 1 {
		t.Fatalf("expected 1 connected user, got %d", len(users))
	}

	hub.Disconnect(room.ID, "user-1")
	users = hub.GetConnectedUsers(room.ID)
	if len(users) != 0 {
		t.Fatalf("expected 0 connected users, got %d", len(users))
	}
}

func TestSyncHub_HandleAnnotation(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	hub.Connect(room.ID, "user-1")
	hub.Connect(room.ID, "user-2")

	payload, _ := json.Marshal(map[string]string{
		"text":     "Found the root cause",
		"category": "investigation",
	})

	msg := &SyncMessage{
		Type:      SyncAnnotation,
		RoomID:    room.ID,
		UserID:    "user-1",
		Timestamp: time.Now(),
		Payload:   payload,
	}

	err := hub.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("handle annotation failed: %v", err)
	}

	// Verify annotation was added
	r, _ := store.GetRoom(room.ID)
	if len(r.Annotations) != 1 {
		t.Fatalf("expected 1 annotation, got %d", len(r.Annotations))
	}
}

func TestSyncHub_HandleChecklist(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	item, _ := store.AddChecklistItem(room.ID, "Check database connections")
	hub := NewSyncHub(store)

	hub.Connect(room.ID, "user-1")

	payload, _ := json.Marshal(map[string]string{"item_id": item.ID})
	msg := &SyncMessage{
		Type:    SyncChecklist,
		RoomID:  room.ID,
		UserID:  "user-1",
		Payload: payload,
	}

	err := hub.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("handle checklist failed: %v", err)
	}

	r, _ := store.GetRoom(room.ID)
	if !r.Checklist[0].Checked {
		t.Fatal("expected checklist item to be checked")
	}
}

func TestSyncHub_HandleNotes(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	hub.Connect(room.ID, "user-1")

	payload, _ := json.Marshal(map[string]string{"content": "Investigation notes..."})
	msg := &SyncMessage{
		Type:    SyncNotes,
		RoomID:  room.ID,
		UserID:  "user-1",
		Payload: payload,
	}

	err := hub.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("handle notes failed: %v", err)
	}

	r, _ := store.GetRoom(room.ID)
	if r.SharedNotes != "Investigation notes..." {
		t.Fatalf("expected notes update, got %q", r.SharedNotes)
	}
}

func TestSyncHub_HandleStatusChange(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	hub.Connect(room.ID, "user-1")

	payload, _ := json.Marshal(map[string]string{"status": "resolved"})
	msg := &SyncMessage{
		Type:    SyncStatusChange,
		RoomID:  room.ID,
		UserID:  "user-1",
		Payload: payload,
	}

	err := hub.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("handle status change failed: %v", err)
	}

	r, _ := store.GetRoom(room.ID)
	if r.Status != RoomStatusResolved {
		t.Fatalf("expected resolved, got %s", r.Status)
	}
}

func TestSyncHub_Broadcast(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	client1, _ := hub.Connect(room.ID, "user-1")
	_, err := hub.Connect(room.ID, "user-2")
	require.NoError(t, err)

	msg := &SyncMessage{
		Type:    SyncPresence,
		RoomID:  room.ID,
		UserID:  "user-2",
		Payload: json.RawMessage(`{}`),
	}

	hub.Broadcast(room.ID, "user-2", msg)

	select {
	case data := <-client1.SendChan:
		var received SyncMessage
		json.Unmarshal(data, &received)
		if received.Type != SyncPresence {
			t.Fatalf("expected presence message, got %s", received.Type)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timeout waiting for broadcast")
	}
}

func TestSyncHub_SendFullState(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	client, _ := hub.Connect(room.ID, "user-1")

	err := hub.SendFullState(room.ID, "user-1")
	if err != nil {
		t.Fatalf("send full state failed: %v", err)
	}

	select {
	case data := <-client.SendChan:
		var msg SyncMessage
		json.Unmarshal(data, &msg)
		if msg.Type != SyncFullState {
			t.Fatalf("expected full_state, got %s", msg.Type)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timeout waiting for full state")
	}
}

func TestSyncHub_GenerateEnhancedReport(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	store.AddAnnotation(room.ID, "user-1", "Root cause identified", "investigation")
	store.ResolveRoom(room.ID)
	hub := NewSyncHub(store)

	hub.Connect(room.ID, "user-1")

	report, err := hub.GenerateEnhancedReport(room.ID)
	if err != nil {
		t.Fatalf("generate report failed: %v", err)
	}
	if report.AnnotationCount != 1 {
		t.Fatalf("expected 1 annotation, got %d", report.AnnotationCount)
	}
	if len(report.ActiveParticipants) != 1 {
		t.Fatalf("expected 1 active participant, got %d", len(report.ActiveParticipants))
	}
}

func TestSyncHub_RoomCount(t *testing.T) {
	store := NewRoomStore()
	room1, _ := store.CreateRoom("inc-1", "Room 1", "admin")
	room2, _ := store.CreateRoom("inc-2", "Room 2", "admin")
	hub := NewSyncHub(store)

	hub.Connect(room1.ID, "user-1")
	hub.Connect(room2.ID, "user-2")

	if hub.RoomCount() != 2 {
		t.Fatalf("expected 2 rooms, got %d", hub.RoomCount())
	}
}

func TestSyncHub_InvalidMessage(t *testing.T) {
	store := NewRoomStore()
	hub := NewSyncHub(store)

	err := hub.HandleMessage(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil message")
	}

	err = hub.HandleMessage(context.Background(), &SyncMessage{})
	if err == nil {
		t.Fatal("expected error for empty room ID")
	}
}

func TestSyncHub_HandleCursorMove(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	client1, _ := hub.Connect(room.ID, "user-1")
	hub.Connect(room.ID, "user-2")

	payload, _ := json.Marshal(map[string]float64{"x": 100.5, "y": 200.3})
	msg := &SyncMessage{
		Type:    SyncCursorMove,
		RoomID:  room.ID,
		UserID:  "user-2",
		Payload: payload,
	}

	err := hub.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("handle cursor move failed: %v", err)
	}

	// user-1 should receive the cursor update (not user-2 who sent it)
	select {
	case data := <-client1.SendChan:
		var received SyncMessage
		json.Unmarshal(data, &received)
		if received.Type != SyncCursorMove {
			t.Fatalf("expected cursor_move, got %s", received.Type)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("user-1 did not receive cursor broadcast")
	}
}

func TestSyncHub_HandleUnknownType(t *testing.T) {
	store := NewRoomStore()
	store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	msg := &SyncMessage{
		Type:   SyncMessageType("unknown_type"),
		RoomID: "room-1",
		UserID: "user-1",
	}

	err := hub.HandleMessage(context.Background(), msg)
	if err == nil {
		t.Fatal("expected error for unknown message type")
	}
}

func TestSyncHub_BroadcastPresence_OnJoin(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	client1, _ := hub.Connect(room.ID, "user-1")

	// Join message triggers broadcastPresence
	msg := &SyncMessage{
		Type:   SyncJoin,
		RoomID: room.ID,
		UserID: "user-2",
	}
	hub.Connect(room.ID, "user-2")
	hub.HandleMessage(context.Background(), msg)

	// client1 should receive a presence message
	select {
	case data := <-client1.SendChan:
		var received SyncMessage
		json.Unmarshal(data, &received)
		if received.Type != SyncPresence {
			t.Fatalf("expected presence, got %s", received.Type)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("did not receive presence broadcast")
	}
}

func TestSyncHub_BroadcastPresence_OnLeave(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	client1, _ := hub.Connect(room.ID, "user-1")
	hub.Connect(room.ID, "user-2")

	// Drain any pending messages from connect
	for len(client1.SendChan) > 0 {
		<-client1.SendChan
	}

	msg := &SyncMessage{
		Type:   SyncLeave,
		RoomID: room.ID,
		UserID: "user-2",
	}
	hub.HandleMessage(context.Background(), msg)

	select {
	case data := <-client1.SendChan:
		var received SyncMessage
		json.Unmarshal(data, &received)
		if received.Type != SyncPresence {
			t.Fatalf("expected presence, got %s", received.Type)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("did not receive presence broadcast on leave")
	}
}

func TestSyncHub_ApplyOT(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)
	hub.Connect(room.ID, "user-1")

	ot := &OperationalTransform{
		Type:     "insert",
		Position: 0,
		Text:     "Hello",
		UserID:   "user-1",
		Version:  1,
	}

	payload, _ := json.Marshal(map[string]interface{}{
		"content": "Hello World",
		"ot":      ot,
	})

	msg := &SyncMessage{
		Type:    SyncNotes,
		RoomID:  room.ID,
		UserID:  "user-1",
		Payload: payload,
	}

	err := hub.HandleMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("handle notes with OT failed: %v", err)
	}

	hub.mu.RLock()
	otBuf := hub.otBuffers[room.ID]
	hub.mu.RUnlock()

	if len(otBuf) != 1 {
		t.Fatalf("expected 1 OT in buffer, got %d", len(otBuf))
	}
	if otBuf[0].Type != "insert" {
		t.Errorf("expected insert OT, got %s", otBuf[0].Type)
	}
}

func TestSyncHub_ApplyOT_BufferCapping(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	for i := 0; i < 1005; i++ {
		hub.applyOT(room.ID, &OperationalTransform{
			Type:   "insert",
			UserID: "user-1",
		})
	}

	hub.mu.RLock()
	bufLen := len(hub.otBuffers[room.ID])
	hub.mu.RUnlock()

	if bufLen != 1000 {
		t.Fatalf("expected 1000 (capped), got %d", bufLen)
	}
}

func TestSyncHub_BroadcastAll(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	client1, _ := hub.Connect(room.ID, "user-1")
	client2, _ := hub.Connect(room.ID, "user-2")

	msg := &SyncMessage{
		Type:    SyncPresence,
		RoomID:  room.ID,
		UserID:  "system",
		Payload: json.RawMessage(`{"users":["user-1","user-2"]}`),
	}

	hub.BroadcastAll(room.ID, msg)

	// Both clients should receive
	for _, client := range []*SyncClient{client1, client2} {
		select {
		case <-client.SendChan:
		case <-time.After(200 * time.Millisecond):
			t.Fatalf("client %s did not receive broadcast", client.UserID)
		}
	}
}

func TestSyncHub_BroadcastAll_NoRoom(t *testing.T) {
	store := NewRoomStore()
	hub := NewSyncHub(store)

	msg := &SyncMessage{
		Type:    SyncPresence,
		RoomID:  "nonexistent",
		Payload: json.RawMessage(`{}`),
	}

	// Should not panic
	hub.BroadcastAll("nonexistent", msg)
}

func TestSyncHub_ConcurrentHandleMessage(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	hub.Connect(room.ID, "user-1")
	hub.Connect(room.ID, "user-2")

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			payload, _ := json.Marshal(map[string]float64{
				"x": float64(idx),
				"y": float64(idx * 2),
			})
			msg := &SyncMessage{
				Type:    SyncCursorMove,
				RoomID:  room.ID,
				UserID:  "user-1",
				Payload: payload,
			}
			hub.HandleMessage(context.Background(), msg)
		}(i)
	}
	wg.Wait()
}

func TestSyncHub_DisconnectCleansEmptyRoom(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)

	hub.Connect(room.ID, "user-1")
	if hub.RoomCount() != 1 {
		t.Fatalf("expected 1 room, got %d", hub.RoomCount())
	}

	hub.Disconnect(room.ID, "user-1")
	if hub.RoomCount() != 0 {
		t.Fatalf("expected 0 rooms after last disconnect, got %d", hub.RoomCount())
	}
}

func TestSyncHub_HandleCursorMove_InvalidPayload(t *testing.T) {
	store := NewRoomStore()
	room, _ := store.CreateRoom("inc-1", "Test Room", "admin")
	hub := NewSyncHub(store)
	hub.Connect(room.ID, "user-1")

	msg := &SyncMessage{
		Type:    SyncCursorMove,
		RoomID:  room.ID,
		UserID:  "user-1",
		Payload: json.RawMessage(`invalid`),
	}

	err := hub.HandleMessage(context.Background(), msg)
	if err == nil {
		t.Fatal("expected error for invalid cursor payload")
	}
}
