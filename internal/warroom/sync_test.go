package warroom

import (
	"context"
	"encoding/json"
	"testing"
	"time"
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
	_, _ = hub.Connect(room.ID, "user-2")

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
