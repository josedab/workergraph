// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package replay implements time-travel replay and snapshot diffing for event streams.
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

// EventRecord is a single entry in the append-only event log.
type EventRecord struct {
	ID           string          `json:"id"`
	Timestamp    time.Time       `json:"timestamp"`
	EnvelopeJSON json.RawMessage `json:"envelope_json"`
	Adapter      string          `json:"adapter"`
	EntityType   string          `json:"entity_type"`
}

// EventLog is an append-only in-memory event log with configurable retention.
type EventLog struct {
	mu        sync.RWMutex
	records   []EventRecord
	retention time.Duration
	nextID    int64
}

// NewEventLog creates an event log with the given retention period.
func NewEventLog(retention time.Duration) *EventLog {
	if retention <= 0 {
		retention = 7 * 24 * time.Hour
	}
	return &EventLog{
		records:   make([]EventRecord, 0, 1024),
		retention: retention,
	}
}

// Append adds an envelope to the event log.
func (el *EventLog) Append(envelope domain.Envelope) error {
	data, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("replay: marshal envelope: %w", err)
	}

	el.mu.Lock()
	defer el.mu.Unlock()

	el.nextID++
	el.records = append(el.records, EventRecord{
		ID:           fmt.Sprintf("evt_%d", el.nextID),
		Timestamp:    envelope.OccurredAt,
		EnvelopeJSON: data,
		Adapter:      string(envelope.Source.Technology),
		EntityType:   envelope.EntityType,
	})

	return nil
}

// Query returns events within the given time range.
func (el *EventLog) Query(from, to time.Time) []EventRecord {
	el.mu.RLock()
	defer el.mu.RUnlock()

	var result []EventRecord
	for _, r := range el.records {
		if (r.Timestamp.Equal(from) || r.Timestamp.After(from)) &&
			(r.Timestamp.Equal(to) || r.Timestamp.Before(to)) {
			result = append(result, r)
		}
	}
	return result
}

// Len returns the number of records in the log.
func (el *EventLog) Len() int {
	el.mu.RLock()
	defer el.mu.RUnlock()
	return len(el.records)
}

// Purge removes records older than retention period.
func (el *EventLog) Purge() int {
	el.mu.Lock()
	defer el.mu.Unlock()

	cutoff := time.Now().Add(-el.retention)
	kept := make([]EventRecord, 0, len(el.records))
	removed := 0
	for _, r := range el.records {
		if r.Timestamp.After(cutoff) {
			kept = append(kept, r)
		} else {
			removed++
		}
	}
	el.records = kept
	return removed
}

// PointInTimeSnapshot represents the system state at a specific moment.
type PointInTimeSnapshot struct {
	Timestamp time.Time      `json:"timestamp"`
	Queues    []domain.Queue  `json:"queues"`
	Workers   []domain.Worker `json:"workers"`
	Jobs      []domain.Job    `json:"jobs"`
}

// StateDiff represents changes between two snapshots.
type StateDiff struct {
	From          time.Time `json:"from"`
	To            time.Time `json:"to"`
	QueuesAdded   int       `json:"queues_added"`
	QueuesChanged int       `json:"queues_changed"`
	JobsAdded     int       `json:"jobs_added"`
	JobsChanged   int       `json:"jobs_changed"`
	WorkersAdded  int       `json:"workers_added"`
	WorkersChanged int      `json:"workers_changed"`
	EventCount    int       `json:"event_count"`
}

// ReplayEngine reconstructs point-in-time state by replaying events.
type ReplayEngine struct {
	log *EventLog
}

// NewReplayEngine creates a replay engine backed by the given event log.
func NewReplayEngine(log *EventLog) *ReplayEngine {
	return &ReplayEngine{log: log}
}

// SnapshotAt reconstructs system state at the given timestamp by replaying
// all events from the log up to that point.
func (re *ReplayEngine) SnapshotAt(ctx context.Context, at time.Time) (*PointInTimeSnapshot, error) {
	epoch := at.Add(-24 * time.Hour)
	records := re.log.Query(epoch, at)

	sort.Slice(records, func(i, j int) bool {
		return records[i].Timestamp.Before(records[j].Timestamp)
	})

	tempStore := memory.NewStore()
	norm := normalize.New(tempStore, tempStore, tempStore, tempStore)

	for _, record := range records {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		var envelope domain.Envelope
		if err := json.Unmarshal(record.EnvelopeJSON, &envelope); err != nil {
			continue
		}
		if err := norm.Process(ctx, envelope); err != nil {
			slog.Error("replay: failed to process envelope", "error", err)
		}
	}

	queues, _ := tempStore.ListQueues(ctx, domain.QueueFilters{})
	workers, _ := tempStore.ListWorkers(ctx, domain.WorkerFilters{})
	jobs, _ := tempStore.ListJobs(ctx, domain.JobFilters{})

	return &PointInTimeSnapshot{
		Timestamp: at,
		Queues:    queues,
		Workers:   workers,
		Jobs:      jobs,
	}, nil
}

// DiffBetween computes the changes between two timestamps.
func (re *ReplayEngine) DiffBetween(ctx context.Context, from, to time.Time) (*StateDiff, error) {
	snapFrom, err := re.SnapshotAt(ctx, from)
	if err != nil {
		return nil, fmt.Errorf("replay: snapshot from: %w", err)
	}
	snapTo, err := re.SnapshotAt(ctx, to)
	if err != nil {
		return nil, fmt.Errorf("replay: snapshot to: %w", err)
	}

	events := re.log.Query(from, to)

	fromQueues := make(map[string]domain.Queue)
	for _, q := range snapFrom.Queues {
		fromQueues[q.ID] = q
	}
	fromWorkers := make(map[string]domain.Worker)
	for _, w := range snapFrom.Workers {
		fromWorkers[w.ID] = w
	}
	fromJobs := make(map[string]domain.Job)
	for _, j := range snapFrom.Jobs {
		fromJobs[j.ID] = j
	}

	diff := &StateDiff{From: from, To: to, EventCount: len(events)}

	for _, q := range snapTo.Queues {
		if _, exists := fromQueues[q.ID]; !exists {
			diff.QueuesAdded++
		} else {
			diff.QueuesChanged++
		}
	}
	for _, w := range snapTo.Workers {
		if _, exists := fromWorkers[w.ID]; !exists {
			diff.WorkersAdded++
		} else {
			diff.WorkersChanged++
		}
	}
	for _, j := range snapTo.Jobs {
		if _, exists := fromJobs[j.ID]; !exists {
			diff.JobsAdded++
		} else {
			diff.JobsChanged++
		}
	}

	return diff, nil
}
