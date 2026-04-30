// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package replay

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/normalize"
	"github.com/workergraph/workergraph/internal/store/memory"
)

// TimelineStep represents a single step in time-travel debugging.
type TimelineStep struct {
	Index     int            `json:"index"`
	Timestamp time.Time      `json:"timestamp"`
	EventID   string         `json:"event_id"`
	EventType string         `json:"event_type"`
	EntityType string        `json:"entity_type"`
	EntityID  string         `json:"entity_id"`
	Adapter   string         `json:"adapter"`
}

// ReplaySession maintains state for a time-travel debugging session.
type ReplaySession struct {
	mu           sync.RWMutex
	ID           string           `json:"id"`
	WorkspaceID  string           `json:"workspace_id,omitempty"`
	StartTime    time.Time        `json:"start_time"`
	EndTime      time.Time        `json:"end_time"`
	Steps        []TimelineStep   `json:"steps"`
	CurrentIndex int              `json:"current_index"`
	TotalSteps   int              `json:"total_steps"`
	records      []EventRecord
}

// ReplaySessionSnapshot represents the state at the current step of a replay session.
type ReplaySessionSnapshot struct {
	SessionID    string             `json:"session_id"`
	StepIndex    int                `json:"step_index"`
	TotalSteps   int                `json:"total_steps"`
	CurrentEvent *TimelineStep      `json:"current_event,omitempty"`
	Snapshot     *PointInTimeSnapshot `json:"snapshot"`
	CanStepForward  bool            `json:"can_step_forward"`
	CanStepBackward bool            `json:"can_step_backward"`
}

// IncidentReplayResult contains the complete replay of an incident's lifecycle.
type IncidentReplayResult struct {
	IncidentID   string           `json:"incident_id"`
	StartTime    time.Time        `json:"start_time"`
	EndTime      time.Time        `json:"end_time"`
	Duration     time.Duration    `json:"duration"`
	TotalEvents  int              `json:"total_events"`
	Timeline     []TimelineStep   `json:"timeline"`
	Snapshots    []PointInTimeSnapshot `json:"snapshots,omitempty"`
}

// TimeTravelEngine extends ReplayEngine with step-forward/backward navigation.
type TimeTravelEngine struct {
	log      *EventLog
	sessions map[string]*ReplaySession
	mu       sync.RWMutex
}

// NewTimeTravelEngine creates a time-travel engine.
func NewTimeTravelEngine(log *EventLog) *TimeTravelEngine {
	return &TimeTravelEngine{
		log:      log,
		sessions: make(map[string]*ReplaySession),
	}
}

// CreateSession creates a new replay session for the given time range.
func (tt *TimeTravelEngine) CreateSession(ctx context.Context, from, to time.Time) (*ReplaySession, error) {
	if to.Before(from) {
		return nil, fmt.Errorf("replay: end time must be after start time")
	}

	records := tt.log.Query(from, to)
	sort.Slice(records, func(i, j int) bool {
		return records[i].Timestamp.Before(records[j].Timestamp)
	})

	steps := make([]TimelineStep, 0, len(records))
	for i, r := range records {
		var env domain.Envelope
		if err := json.Unmarshal(r.EnvelopeJSON, &env); err != nil {
			slog.Warn("replay: skipping corrupted envelope", "event_id", r.ID, "error", err)
			continue
		}
		steps = append(steps, TimelineStep{
			Index:      i,
			Timestamp:  r.Timestamp,
			EventID:    r.ID,
			EventType:  env.EventType,
			EntityType: r.EntityType,
			EntityID:   env.EntityID,
			Adapter:    r.Adapter,
		})
	}

	session := &ReplaySession{
		ID:           fmt.Sprintf("rs_%d", time.Now().UnixNano()),
		StartTime:    from,
		EndTime:      to,
		Steps:        steps,
		CurrentIndex: -1,
		TotalSteps:   len(steps),
		records:      records,
	}

	tt.mu.Lock()
	tt.sessions[session.ID] = session
	tt.mu.Unlock()

	return session, nil
}

// GetSession returns a replay session by ID.
func (tt *TimeTravelEngine) GetSession(sessionID string) (*ReplaySession, error) {
	tt.mu.RLock()
	defer tt.mu.RUnlock()
	session, ok := tt.sessions[sessionID]
	if !ok {
		return nil, fmt.Errorf("replay: session %q not found", sessionID)
	}
	return session, nil
}

// StepForward advances the replay session by one event.
func (tt *TimeTravelEngine) StepForward(ctx context.Context, sessionID string) (*ReplaySessionSnapshot, error) {
	tt.mu.RLock()
	session, ok := tt.sessions[sessionID]
	tt.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("replay: session %q not found", sessionID)
	}

	session.mu.Lock()
	if session.CurrentIndex >= session.TotalSteps-1 {
		session.mu.Unlock()
		return nil, fmt.Errorf("replay: already at last step")
	}
	session.CurrentIndex++
	idx := session.CurrentIndex
	session.mu.Unlock()

	return tt.snapshotAtStep(ctx, session, idx)
}

// StepBackward moves the replay session back by one event.
func (tt *TimeTravelEngine) StepBackward(ctx context.Context, sessionID string) (*ReplaySessionSnapshot, error) {
	tt.mu.RLock()
	session, ok := tt.sessions[sessionID]
	tt.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("replay: session %q not found", sessionID)
	}

	session.mu.Lock()
	if session.CurrentIndex <= 0 {
		session.mu.Unlock()
		return nil, fmt.Errorf("replay: already at first step")
	}
	session.CurrentIndex--
	idx := session.CurrentIndex
	session.mu.Unlock()

	return tt.snapshotAtStep(ctx, session, idx)
}

// JumpToStep jumps to a specific step in the replay session.
func (tt *TimeTravelEngine) JumpToStep(ctx context.Context, sessionID string, step int) (*ReplaySessionSnapshot, error) {
	tt.mu.RLock()
	session, ok := tt.sessions[sessionID]
	tt.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("replay: session %q not found", sessionID)
	}

	session.mu.Lock()
	if step < 0 || step >= session.TotalSteps {
		session.mu.Unlock()
		return nil, fmt.Errorf("replay: step %d out of range [0, %d)", step, session.TotalSteps)
	}
	session.CurrentIndex = step
	session.mu.Unlock()

	return tt.snapshotAtStep(ctx, session, step)
}

// ReplayIncident creates a complete replay of an incident's lifecycle.
func (tt *TimeTravelEngine) ReplayIncident(ctx context.Context, incidentID string, window time.Duration) (*IncidentReplayResult, error) {
	if incidentID == "" {
		return nil, fmt.Errorf("replay: incident ID is required")
	}
	if window <= 0 {
		window = 1 * time.Hour
	}

	now := time.Now()
	records := tt.log.Query(now.Add(-window), now)
	sort.Slice(records, func(i, j int) bool {
		return records[i].Timestamp.Before(records[j].Timestamp)
	})

	// Filter records related to this incident
	var relevant []EventRecord
	for _, r := range records {
		var env domain.Envelope
		if err := json.Unmarshal(r.EnvelopeJSON, &env); err != nil {
			continue
		}
		if env.EntityID == incidentID || matchesIncident(env, incidentID) {
			relevant = append(relevant, r)
		}
	}

	if len(relevant) == 0 {
		return nil, fmt.Errorf("replay: no events found for incident %q", incidentID)
	}

	timeline := make([]TimelineStep, 0, len(relevant))
	for i, r := range relevant {
		var env domain.Envelope
		if err := json.Unmarshal(r.EnvelopeJSON, &env); err != nil {
			slog.Warn("replay: skipping corrupted envelope in incident replay", "incident_id", incidentID, "event_id", r.ID, "error", err)
			continue
		}
		timeline = append(timeline, TimelineStep{
			Index:      i,
			Timestamp:  r.Timestamp,
			EventID:    r.ID,
			EventType:  env.EventType,
			EntityType: r.EntityType,
			EntityID:   env.EntityID,
			Adapter:    r.Adapter,
		})
	}

	result := &IncidentReplayResult{
		IncidentID:  incidentID,
		StartTime:   relevant[0].Timestamp,
		EndTime:     relevant[len(relevant)-1].Timestamp,
		Duration:    relevant[len(relevant)-1].Timestamp.Sub(relevant[0].Timestamp),
		TotalEvents: len(relevant),
		Timeline:    timeline,
	}

	return result, nil
}

// CloseSession removes a replay session.
func (tt *TimeTravelEngine) CloseSession(sessionID string) {
	tt.mu.Lock()
	defer tt.mu.Unlock()
	delete(tt.sessions, sessionID)
}

// ListSessions returns all active replay sessions.
func (tt *TimeTravelEngine) ListSessions() []ReplaySession {
	tt.mu.RLock()
	defer tt.mu.RUnlock()
	result := make([]ReplaySession, 0, len(tt.sessions))
	for _, s := range tt.sessions {
		s.mu.RLock()
		cp := *s
		cp.records = nil // don't expose raw records
		s.mu.RUnlock()
		result = append(result, cp)
	}
	return result
}

func (tt *TimeTravelEngine) snapshotAtStep(ctx context.Context, session *ReplaySession, step int) (*ReplaySessionSnapshot, error) {
	session.mu.RLock()
	if step >= len(session.records) {
		session.mu.RUnlock()
		return nil, fmt.Errorf("replay: step out of range")
	}
	recordsToReplay := make([]EventRecord, step+1)
	copy(recordsToReplay, session.records[:step+1])
	session.mu.RUnlock()

	tempStore := memory.NewStore()
	norm := normalize.New(tempStore, tempStore, tempStore, tempStore)
	for _, record := range recordsToReplay {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		var env domain.Envelope
		if err := json.Unmarshal(record.EnvelopeJSON, &env); err != nil {
			continue
		}
		norm.Process(ctx, env)
	}

	queues, _ := tempStore.ListQueues(ctx, domain.QueueFilters{})
	workers, _ := tempStore.ListWorkers(ctx, domain.WorkerFilters{})
	jobs, _ := tempStore.ListJobs(ctx, domain.JobFilters{})

	var currentEvent *TimelineStep
	session.mu.RLock()
	if step >= 0 && step < len(session.Steps) {
		e := session.Steps[step]
		currentEvent = &e
	}
	session.mu.RUnlock()

	return &ReplaySessionSnapshot{
		SessionID:       session.ID,
		StepIndex:       step,
		TotalSteps:      session.TotalSteps,
		CurrentEvent:    currentEvent,
		Snapshot: &PointInTimeSnapshot{
			Timestamp: recordsToReplay[len(recordsToReplay)-1].Timestamp,
			Queues:    queues,
			Workers:   workers,
			Jobs:      jobs,
		},
		CanStepForward:  step < session.TotalSteps-1,
		CanStepBackward: step > 0,
	}, nil
}

func matchesIncident(env domain.Envelope, incidentID string) bool {
	if env.EntityType == "incident" {
		return true
	}
	if id, ok := env.SourceMetadata["incident_id"]; ok {
		return fmt.Sprint(id) == incidentID
	}
	return false
}
