// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package warroom implements collaborative incident war rooms with annotations and reports.
package warroom

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"
)

// RoomStatus represents the lifecycle state of a war room.
type RoomStatus string

const (
	RoomStatusActive   RoomStatus = "active"
	RoomStatusResolved RoomStatus = "resolved"
	RoomStatusArchived RoomStatus = "archived"
)

// Room represents an incident war room with shared state.
type Room struct {
	ID           string       `json:"id"`
	IncidentID   string       `json:"incident_id"`
	WorkspaceID  string       `json:"workspace_id,omitempty"`
	Title        string       `json:"title"`
	Status       RoomStatus   `json:"status"`
	CreatedBy    string       `json:"created_by"`
	CreatedAt    time.Time    `json:"created_at"`
	ResolvedAt   time.Time    `json:"resolved_at,omitempty"`
	Participants []Participant `json:"participants"`
	Annotations  []Annotation `json:"annotations"`
	Checklist    []ChecklistItem `json:"checklist"`
	SharedNotes  string       `json:"shared_notes"`
}

// Participant represents a user in the war room.
type Participant struct {
	UserID   string    `json:"user_id"`
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
	CursorX  float64   `json:"cursor_x"`
	CursorY  float64   `json:"cursor_y"`
	Active   bool      `json:"active"`
}

// Annotation represents a timestamped note on the incident timeline.
type Annotation struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Text      string    `json:"text"`
	Category  string    `json:"category"`
	Timestamp time.Time `json:"timestamp"`
}

// ChecklistItem represents a runbook checklist entry.
type ChecklistItem struct {
	ID          string    `json:"id"`
	Text        string    `json:"text"`
	Checked     bool      `json:"checked"`
	CheckedBy   string    `json:"checked_by,omitempty"`
	CheckedAt   time.Time `json:"checked_at,omitempty"`
}

// RoomEvent represents a state change broadcast to all participants.
type RoomEvent struct {
	Type    string          `json:"type"`
	RoomID  string          `json:"room_id"`
	UserID  string          `json:"user_id"`
	Payload json.RawMessage `json:"payload"`
	At      time.Time       `json:"at"`
}

// RoomStore manages war room state in memory.
type RoomStore struct {
	mu    sync.RWMutex
	rooms map[string]*Room
	seq   int
}

// NewRoomStore creates a new in-memory war room store.
func NewRoomStore() *RoomStore {
	return &RoomStore{rooms: make(map[string]*Room)}
}

// CreateRoom creates a new war room for an incident.
func (s *RoomStore) CreateRoom(incidentID, title, createdBy string) (*Room, error) {
	if incidentID == "" {
		return nil, fmt.Errorf("warroom: incident ID is required")
	}
	if title == "" {
		title = fmt.Sprintf("War Room: %s", incidentID)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.seq++
	room := &Room{
		ID:           fmt.Sprintf("wr_%d_%d", time.Now().Unix(), s.seq),
		IncidentID:   incidentID,
		Title:        title,
		Status:       RoomStatusActive,
		CreatedBy:    createdBy,
		CreatedAt:    time.Now().UTC(),
		Participants: make([]Participant, 0),
		Annotations:  make([]Annotation, 0),
		Checklist:    make([]ChecklistItem, 0),
	}
	s.rooms[room.ID] = room
	return room, nil
}

// GetRoom returns a war room by ID.
func (s *RoomStore) GetRoom(id string) (*Room, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	room, ok := s.rooms[id]
	if !ok {
		return nil, fmt.Errorf("warroom: room %q not found", id)
	}
	return room, nil
}

// ListRooms returns all war rooms, optionally filtered by status.
func (s *RoomStore) ListRooms(status RoomStatus) []*Room {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*Room, 0)
	for _, r := range s.rooms {
		if status != "" && r.Status != status {
			continue
		}
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

// JoinRoom adds a participant to the war room.
func (s *RoomStore) JoinRoom(roomID, userID, name, role string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return fmt.Errorf("warroom: room %q not found", roomID)
	}
	for _, p := range room.Participants {
		if p.UserID == userID {
			return nil // already joined
		}
	}
	room.Participants = append(room.Participants, Participant{
		UserID:   userID,
		Name:     name,
		Role:     role,
		JoinedAt: time.Now().UTC(),
		Active:   true,
	})
	return nil
}

// LeaveRoom marks a participant as inactive.
func (s *RoomStore) LeaveRoom(roomID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return fmt.Errorf("warroom: room %q not found", roomID)
	}
	for i := range room.Participants {
		if room.Participants[i].UserID == userID {
			room.Participants[i].Active = false
			return nil
		}
	}
	return nil
}

// UpdateCursor updates a participant's cursor position.
func (s *RoomStore) UpdateCursor(roomID, userID string, x, y float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return fmt.Errorf("warroom: room %q not found", roomID)
	}
	for i := range room.Participants {
		if room.Participants[i].UserID == userID {
			room.Participants[i].CursorX = x
			room.Participants[i].CursorY = y
			return nil
		}
	}
	return nil
}

// AddAnnotation adds a timestamped annotation to the timeline.
func (s *RoomStore) AddAnnotation(roomID, userID, text, category string) (*Annotation, error) {
	if text == "" {
		return nil, fmt.Errorf("warroom: annotation text is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return nil, fmt.Errorf("warroom: room %q not found", roomID)
	}

	ann := Annotation{
		ID:        fmt.Sprintf("ann_%d", len(room.Annotations)+1),
		UserID:    userID,
		Text:      text,
		Category:  category,
		Timestamp: time.Now().UTC(),
	}
	room.Annotations = append(room.Annotations, ann)
	return &ann, nil
}

// AddChecklistItem adds a runbook checklist item.
func (s *RoomStore) AddChecklistItem(roomID, text string) (*ChecklistItem, error) {
	if text == "" {
		return nil, fmt.Errorf("warroom: checklist item text is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return nil, fmt.Errorf("warroom: room %q not found", roomID)
	}

	item := ChecklistItem{
		ID:   fmt.Sprintf("cl_%d", len(room.Checklist)+1),
		Text: text,
	}
	room.Checklist = append(room.Checklist, item)
	return &item, nil
}

// ToggleChecklistItem toggles a checklist item's checked state.
func (s *RoomStore) ToggleChecklistItem(roomID, itemID, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return fmt.Errorf("warroom: room %q not found", roomID)
	}
	for i := range room.Checklist {
		if room.Checklist[i].ID == itemID {
			room.Checklist[i].Checked = !room.Checklist[i].Checked
			if room.Checklist[i].Checked {
				room.Checklist[i].CheckedBy = userID
				room.Checklist[i].CheckedAt = time.Now().UTC()
			} else {
				room.Checklist[i].CheckedBy = ""
				room.Checklist[i].CheckedAt = time.Time{}
			}
			return nil
		}
	}
	return fmt.Errorf("warroom: checklist item %q not found", itemID)
}

// UpdateNotes updates the shared notepad.
func (s *RoomStore) UpdateNotes(roomID, notes string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return fmt.Errorf("warroom: room %q not found", roomID)
	}
	room.SharedNotes = notes
	return nil
}

// ResolveRoom marks the war room as resolved.
func (s *RoomStore) ResolveRoom(roomID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return fmt.Errorf("warroom: room %q not found", roomID)
	}
	room.Status = RoomStatusResolved
	room.ResolvedAt = time.Now().UTC()
	return nil
}

// GeneratePostIncidentReport produces a summary of the war room activity.
func (s *RoomStore) GeneratePostIncidentReport(roomID string) (*PostIncidentReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	room, ok := s.rooms[roomID]
	if !ok {
		return nil, fmt.Errorf("warroom: room %q not found", roomID)
	}

	completedItems := 0
	for _, item := range room.Checklist {
		if item.Checked {
			completedItems++
		}
	}

	duration := time.Duration(0)
	if !room.ResolvedAt.IsZero() {
		duration = room.ResolvedAt.Sub(room.CreatedAt)
	}

	return &PostIncidentReport{
		RoomID:         room.ID,
		IncidentID:     room.IncidentID,
		Title:          room.Title,
		Duration:       duration,
		ParticipantCount: len(room.Participants),
		AnnotationCount:  len(room.Annotations),
		ChecklistTotal:   len(room.Checklist),
		ChecklistDone:    completedItems,
		Annotations:     room.Annotations,
		GeneratedAt:     time.Now().UTC(),
	}, nil
}

// PostIncidentReport summarizes a war room session.
type PostIncidentReport struct {
	RoomID           string        `json:"room_id"`
	IncidentID       string        `json:"incident_id"`
	Title            string        `json:"title"`
	Duration         time.Duration `json:"duration"`
	ParticipantCount int           `json:"participant_count"`
	AnnotationCount  int           `json:"annotation_count"`
	ChecklistTotal   int           `json:"checklist_total"`
	ChecklistDone    int           `json:"checklist_done"`
	Annotations      []Annotation  `json:"annotations"`
	GeneratedAt      time.Time     `json:"generated_at"`
}
