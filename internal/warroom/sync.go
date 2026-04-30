// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package warroom

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// SyncMessageType identifies the type of WebSocket synchronization message.
type SyncMessageType string

const (
	SyncJoin            SyncMessageType = "join"
	SyncLeave           SyncMessageType = "leave"
	SyncCursorMove      SyncMessageType = "cursor_move"
	SyncAnnotation      SyncMessageType = "annotation"
	SyncChecklist       SyncMessageType = "checklist_toggle"
	SyncNotes           SyncMessageType = "notes_update"
	SyncStatusChange    SyncMessageType = "status_change"
	SyncPresence        SyncMessageType = "presence"
	SyncFullState       SyncMessageType = "full_state"
)

// SyncMessage represents a WebSocket message for war room state synchronization.
type SyncMessage struct {
	Type      SyncMessageType `json:"type"`
	RoomID    string          `json:"room_id"`
	UserID    string          `json:"user_id"`
	Timestamp time.Time       `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
	Version   int64           `json:"version"`
}

// OperationalTransform represents a transformation operation for concurrent edits.
type OperationalTransform struct {
	Type      string `json:"type"`     // "insert", "delete", "retain"
	Position  int    `json:"position"`
	Text      string `json:"text,omitempty"`
	Length    int    `json:"length,omitempty"`
	UserID    string `json:"user_id"`
	Version   int64  `json:"version"`
	Timestamp time.Time `json:"timestamp"`
}

// SyncClient represents a connected WebSocket client.
type SyncClient struct {
	UserID   string
	RoomID   string
	SendChan chan []byte
}

// SyncHub manages WebSocket connections and state synchronization for war rooms.
type SyncHub struct {
	mu          sync.RWMutex
	rooms       map[string]map[string]*SyncClient // roomID -> userID -> client
	store       *RoomStore
	versions    map[string]int64 // roomID -> version counter
	otBuffers   map[string][]OperationalTransform // roomID -> pending OTs
}

// NewSyncHub creates a new WebSocket synchronization hub.
func NewSyncHub(store *RoomStore) *SyncHub {
	return &SyncHub{
		rooms:    make(map[string]map[string]*SyncClient),
		store:    store,
		versions: make(map[string]int64),
		otBuffers: make(map[string][]OperationalTransform),
	}
}

// Connect adds a client to a war room.
func (sh *SyncHub) Connect(roomID, userID string) (*SyncClient, error) {
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if _, ok := sh.rooms[roomID]; !ok {
		sh.rooms[roomID] = make(map[string]*SyncClient)
	}

	// Create client with buffered channel
	client := &SyncClient{
		UserID:   userID,
		RoomID:   roomID,
		SendChan: make(chan []byte, 64),
	}
	sh.rooms[roomID][userID] = client

	// Initialize version counter
	if _, ok := sh.versions[roomID]; !ok {
		sh.versions[roomID] = 0
	}

	return client, nil
}

// Disconnect removes a client from a war room.
func (sh *SyncHub) Disconnect(roomID, userID string) {
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if clients, ok := sh.rooms[roomID]; ok {
		if client, ok := clients[userID]; ok {
			close(client.SendChan)
			delete(clients, userID)
		}
		if len(clients) == 0 {
			delete(sh.rooms, roomID)
		}
	}
}

// Broadcast sends a message to all clients in a room except the sender.
func (sh *SyncHub) Broadcast(roomID, senderID string, msg *SyncMessage) {
	sh.mu.RLock()
	defer sh.mu.RUnlock()

	clients, ok := sh.rooms[roomID]
	if !ok {
		return
	}

	sh.mu.RUnlock()
	sh.mu.Lock()
	sh.versions[roomID]++
	msg.Version = sh.versions[roomID]
	sh.mu.Unlock()
	sh.mu.RLock()

	data, err := json.Marshal(msg)
	if err != nil {
		slog.Error("warroom: marshal sync message", "error", err)
		return
	}

	for uid, client := range clients {
		if uid == senderID {
			continue
		}
		select {
		case client.SendChan <- data:
		default:
			slog.Warn("warroom: client buffer full, dropping message",
				"room_id", roomID, "user_id", uid)
		}
	}
}

// BroadcastAll sends a message to all clients in a room including the sender.
func (sh *SyncHub) BroadcastAll(roomID string, msg *SyncMessage) {
	sh.mu.RLock()
	defer sh.mu.RUnlock()

	clients, ok := sh.rooms[roomID]
	if !ok {
		return
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	for _, client := range clients {
		select {
		case client.SendChan <- data:
		default:
		}
	}
}

// HandleMessage processes an incoming sync message and applies state changes.
func (sh *SyncHub) HandleMessage(ctx context.Context, msg *SyncMessage) error {
	if msg == nil || msg.RoomID == "" {
		return fmt.Errorf("warroom: invalid sync message")
	}

	switch msg.Type {
	case SyncJoin:
		if err := sh.store.JoinRoom(msg.RoomID, msg.UserID, "", "responder"); err != nil {
			return err
		}
		sh.broadcastPresence(msg.RoomID)

	case SyncLeave:
		if err := sh.store.LeaveRoom(msg.RoomID, msg.UserID); err != nil {
			return err
		}
		sh.broadcastPresence(msg.RoomID)

	case SyncCursorMove:
		var pos struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
		}
		if err := json.Unmarshal(msg.Payload, &pos); err != nil {
			return fmt.Errorf("warroom: invalid cursor payload: %w", err)
		}
		sh.store.UpdateCursor(msg.RoomID, msg.UserID, pos.X, pos.Y)
		sh.Broadcast(msg.RoomID, msg.UserID, msg)

	case SyncAnnotation:
		var ann struct {
			Text     string `json:"text"`
			Category string `json:"category"`
		}
		if err := json.Unmarshal(msg.Payload, &ann); err != nil {
			return fmt.Errorf("warroom: invalid annotation payload: %w", err)
		}
		if _, err := sh.store.AddAnnotation(msg.RoomID, msg.UserID, ann.Text, ann.Category); err != nil {
			return err
		}
		sh.Broadcast(msg.RoomID, msg.UserID, msg)

	case SyncChecklist:
		var toggle struct {
			ItemID string `json:"item_id"`
		}
		if err := json.Unmarshal(msg.Payload, &toggle); err != nil {
			return fmt.Errorf("warroom: invalid checklist payload: %w", err)
		}
		if err := sh.store.ToggleChecklistItem(msg.RoomID, toggle.ItemID, msg.UserID); err != nil {
			return err
		}
		sh.Broadcast(msg.RoomID, msg.UserID, msg)

	case SyncNotes:
		var notes struct {
			Content string                 `json:"content"`
			OT      *OperationalTransform  `json:"ot,omitempty"`
		}
		if err := json.Unmarshal(msg.Payload, &notes); err != nil {
			return fmt.Errorf("warroom: invalid notes payload: %w", err)
		}
		// Apply OT if present
		if notes.OT != nil {
			sh.applyOT(msg.RoomID, notes.OT)
		}
		if notes.Content != "" {
			sh.store.UpdateNotes(msg.RoomID, notes.Content)
		}
		sh.Broadcast(msg.RoomID, msg.UserID, msg)

	case SyncStatusChange:
		var status struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(msg.Payload, &status); err != nil {
			return fmt.Errorf("warroom: invalid status payload: %w", err)
		}
		if status.Status == "resolved" {
			sh.store.ResolveRoom(msg.RoomID)
		}
		sh.BroadcastAll(msg.RoomID, msg)

	default:
		return fmt.Errorf("warroom: unknown sync message type %q", msg.Type)
	}

	return nil
}

// SendFullState sends the complete room state to a specific client.
func (sh *SyncHub) SendFullState(roomID, userID string) error {
	room, err := sh.store.GetRoom(roomID)
	if err != nil {
		return err
	}

	payload, err := json.Marshal(room)
	if err != nil {
		return fmt.Errorf("warroom: marshal room state: %w", err)
	}

	msg := &SyncMessage{
		Type:      SyncFullState,
		RoomID:    roomID,
		UserID:    "system",
		Timestamp: time.Now().UTC(),
		Payload:   payload,
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	sh.mu.RLock()
	defer sh.mu.RUnlock()

	if clients, ok := sh.rooms[roomID]; ok {
		if client, ok := clients[userID]; ok {
			select {
			case client.SendChan <- data:
			default:
			}
		}
	}

	return nil
}

// GetConnectedUsers returns the list of connected users in a room.
func (sh *SyncHub) GetConnectedUsers(roomID string) []string {
	sh.mu.RLock()
	defer sh.mu.RUnlock()

	clients, ok := sh.rooms[roomID]
	if !ok {
		return nil
	}

	users := make([]string, 0, len(clients))
	for uid := range clients {
		users = append(users, uid)
	}
	return users
}

// RoomCount returns the number of active rooms with connections.
func (sh *SyncHub) RoomCount() int {
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	return len(sh.rooms)
}

func (sh *SyncHub) broadcastPresence(roomID string) {
	sh.mu.RLock()
	clients, ok := sh.rooms[roomID]
	if !ok {
		sh.mu.RUnlock()
		return
	}

	users := make([]string, 0, len(clients))
	for uid := range clients {
		users = append(users, uid)
	}
	sh.mu.RUnlock()

	payload, err := json.Marshal(map[string]interface{}{
		"users": users,
		"count": len(users),
	})
	if err != nil {
		slog.Error("warroom: failed to marshal presence payload", "room", roomID, "error", err)
		return
	}

	msg := &SyncMessage{
		Type:      SyncPresence,
		RoomID:    roomID,
		UserID:    "system",
		Timestamp: time.Now().UTC(),
		Payload:   payload,
	}

	sh.BroadcastAll(roomID, msg)
}

func (sh *SyncHub) applyOT(roomID string, ot *OperationalTransform) {
	sh.mu.Lock()
	defer sh.mu.Unlock()

	ot.Timestamp = time.Now().UTC()
	sh.otBuffers[roomID] = append(sh.otBuffers[roomID], *ot)

	// Keep last 1000 OT operations per room
	if len(sh.otBuffers[roomID]) > 1000 {
		sh.otBuffers[roomID] = sh.otBuffers[roomID][len(sh.otBuffers[roomID])-1000:]
	}
}

// GenerateEnhancedReport generates a post-incident report with compliance linkage.
func (sh *SyncHub) GenerateEnhancedReport(roomID string) (*EnhancedPostIncidentReport, error) {
	room, err := sh.store.GetRoom(roomID)
	if err != nil {
		return nil, err
	}

	baseReport, err := sh.store.GeneratePostIncidentReport(roomID)
	if err != nil {
		return nil, err
	}

	connectedUsers := sh.GetConnectedUsers(roomID)

	return &EnhancedPostIncidentReport{
		PostIncidentReport: *baseReport,
		SharedNotes:        room.SharedNotes,
		ActiveParticipants: connectedUsers,
		Checklist:          room.Checklist,
	}, nil
}

// EnhancedPostIncidentReport extends PostIncidentReport with collaboration data.
type EnhancedPostIncidentReport struct {
	PostIncidentReport
	SharedNotes        string          `json:"shared_notes"`
	ActiveParticipants []string        `json:"active_participants"`
	Checklist          []ChecklistItem `json:"checklist"`
}
