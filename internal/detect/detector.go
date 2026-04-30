// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package detect implements anomaly detection algorithms for queue health analysis.
package detect

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// Detector is the interface that all detection algorithms must implement.
// Each detector inspects a system Snapshot and returns any incidents found.
type Detector interface {
	Name() string
	Detect(ctx context.Context, snapshot *Snapshot) ([]domain.Incident, error)
}

// Snapshot holds a point-in-time view of the system state used by detectors.
type Snapshot struct {
	Queues  []domain.Queue
	Workers []domain.Worker
	Pools   []domain.WorkerPool
}

// Engine orchestrates periodic detection by running all registered Detectors
// against the current system snapshot and persisting new incidents.
type Engine struct {
	detectors []Detector
	queues    store.QueueStore
	workers   store.WorkerStore
	incidents store.IncidentStore
	interval  time.Duration
}

// NewEngine creates a detection engine that polls stores at the given interval.
// If interval is zero or negative, it defaults to one minute.
func NewEngine(queues store.QueueStore, workers store.WorkerStore, incidents store.IncidentStore, interval time.Duration) *Engine {
	if interval <= 0 {
		interval = time.Minute
	}

	return &Engine{queues: queues, workers: workers, incidents: incidents, interval: interval}
}

// Register adds a Detector to the engine's detection pipeline.
func (e *Engine) Register(detector Detector) {
	if detector != nil {
		e.detectors = append(e.detectors, detector)
	}
}

// Run starts the detection loop, executing all detectors at the configured
// interval and persisting new incidents. It blocks until the context is cancelled.
func (e *Engine) Run(ctx context.Context) error {
	if e.incidents == nil {
		return errors.New("detect: incident store is nil")
	}

	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			incidents, err := e.RunOnce(ctx)
			if err != nil {
				return err
			}
			if err := e.persistNewIncidents(ctx, incidents); err != nil {
				return err
			}
		}
	}
}

// RunOnce builds a snapshot from the current store state and runs all
// registered detectors against it, returning the collected incidents.
func (e *Engine) RunOnce(ctx context.Context) ([]domain.Incident, error) {
	if e.queues == nil {
		return nil, errors.New("detect: queue store is nil")
	}
	if e.workers == nil {
		return nil, errors.New("detect: worker store is nil")
	}

	queues, err := e.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("detect: list queues: %w", err)
	}
	workers, err := e.workers.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		return nil, fmt.Errorf("detect: list workers: %w", err)
	}

	snapshot := &Snapshot{Queues: queues, Workers: workers, Pools: []domain.WorkerPool{}}
	collected := make([]domain.Incident, 0)
	for _, detector := range e.detectors {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		items, err := detector.Detect(ctx, snapshot)
		if err != nil {
			return nil, fmt.Errorf("detect: %s: %w", detector.Name(), err)
		}
		collected = append(collected, items...)
	}
	return collected, nil
}

func (e *Engine) persistNewIncidents(ctx context.Context, incidents []domain.Incident) error {
	existing, err := e.incidents.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		return fmt.Errorf("detect: list incidents: %w", err)
	}

	active := make(map[string]struct{}, len(existing))
	for _, incident := range existing {
		if incident.Status == domain.IncidentStatusResolved {
			continue
		}
		active[incidentKey(incident)] = struct{}{}
	}

	for _, incident := range incidents {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if incident.Status == "" {
			incident.Status = domain.IncidentStatusActive
		}
		if incident.FirstSeenAt.IsZero() {
			incident.FirstSeenAt = time.Now().UTC()
		}
		if incident.ID == "" {
			incident.ID = incidentID(incident.IncType, incident.FirstSeenAt)
		}
		key := incidentKey(incident)
		if _, exists := active[key]; exists {
			continue
		}
		if err := e.incidents.UpsertIncident(ctx, incident); err != nil {
			return fmt.Errorf("detect: upsert incident: %w", err)
		}
		active[key] = struct{}{}
	}

	return nil
}

func newIncident(incidentType domain.IncidentType, workspaceID string, queueIDs []string, severity domain.IncidentSeverity, findings []domain.Finding, detectedAt time.Time) domain.Incident {
	if detectedAt.IsZero() {
		detectedAt = time.Now().UTC()
	}
	return domain.Incident{
		ID:          incidentID(incidentType, detectedAt),
		WorkspaceID: workspaceID,
		IncType:     incidentType,
		Severity:    severity,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    uniqueStrings(queueIDs),
		FirstSeenAt: detectedAt.UTC(),
		Findings:    findings,
	}
}

func incidentID(incidentType domain.IncidentType, detectedAt time.Time) string {
	if detectedAt.IsZero() {
		detectedAt = time.Now().UTC()
	}
	return fmt.Sprintf("inc_%s_%d", incidentType, detectedAt.UTC().UnixNano())
}

func incidentKey(incident domain.Incident) string {
	queueIDs := uniqueStrings(incident.QueueIDs)
	summaries := make([]string, 0, len(incident.Findings))
	for _, finding := range incident.Findings {
		if finding.Summary != "" {
			summaries = append(summaries, finding.Summary)
		}
	}
	sort.Strings(summaries)
	return strings.Join([]string{incident.WorkspaceID, string(incident.IncType), strings.Join(queueIDs, ","), strings.Join(summaries, "|")}, "::")
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	if len(result) == 0 {
		return nil
	}
	sort.Strings(result)
	return result
}

func queueLabel(queue domain.Queue) string {
	if queue.Name != "" {
		return queue.Name
	}
	if queue.ID != "" {
		return queue.ID
	}
	return "unknown"
}
