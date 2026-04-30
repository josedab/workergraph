// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"log/slog"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// MaintenanceSuppressor filters incidents based on active maintenance windows.
type MaintenanceSuppressor struct {
	windowStore store.MaintenanceWindowStore
	queueStore  store.QueueStore
}

// NewMaintenanceSuppressor creates a suppressor that checks maintenance windows.
func NewMaintenanceSuppressor(windowStore store.MaintenanceWindowStore, queueStore store.QueueStore) *MaintenanceSuppressor {
	return &MaintenanceSuppressor{
		windowStore: windowStore,
		queueStore:  queueStore,
	}
}

// ShouldSuppress returns true if all of the incident's queues are covered by
// active maintenance windows.
func (ms *MaintenanceSuppressor) ShouldSuppress(ctx context.Context, incident domain.Incident) bool {
	if ms.windowStore == nil {
		return false
	}

	now := time.Now().UTC()
	windows, err := ms.windowStore.ListActiveWindows(ctx, now)
	if err != nil {
		slog.Error("maintenance: failed to list active windows", "error", err)
		return false
	}
	if len(windows) == 0 {
		return false
	}

	// Get queue details for environment matching
	queueEnvs := make(map[string]string)
	for _, qid := range incident.QueueIDs {
		if ms.queueStore != nil {
			q, err := ms.queueStore.GetQueue(ctx, qid)
			if err == nil {
				queueEnvs[qid] = q.Environment
			}
		}
	}

	// Check if ALL queues are covered by at least one active window
	for _, qid := range incident.QueueIDs {
		covered := false
		env := queueEnvs[qid]
		for _, w := range windows {
			if w.SuppressAlerts && w.CoversQueue(qid, env) {
				covered = true
				break
			}
		}
		if !covered {
			return false
		}
	}

	slog.Debug("maintenance: suppressing incident", "incident_id", incident.ID, "queue_ids", incident.QueueIDs)
	return true
}

// FilterIncidents removes incidents that should be suppressed during maintenance.
func (ms *MaintenanceSuppressor) FilterIncidents(ctx context.Context, incidents []domain.Incident) []domain.Incident {
	if ms.windowStore == nil {
		return incidents
	}

	filtered := make([]domain.Incident, 0, len(incidents))
	for _, inc := range incidents {
		if !ms.ShouldSuppress(ctx, inc) {
			filtered = append(filtered, inc)
		}
	}
	return filtered
}

// PostWindowHealthCheck validates system health after a maintenance window ends.
func (ms *MaintenanceSuppressor) PostWindowHealthCheck(ctx context.Context, window domain.MaintenanceWindow) (*PostWindowReport, error) {
	if ms.queueStore == nil {
		return nil, nil
	}

	report := &PostWindowReport{
		WindowID:  window.ID,
		Title:     window.Title,
		EndedAt:   window.EndTime,
		CheckedAt: time.Now().UTC(),
		Queues:    make([]QueueHealthCheck, 0),
	}

	allHealthy := true
	for _, qid := range window.QueueIDs {
		q, err := ms.queueStore.GetQueue(ctx, qid)
		if err != nil {
			report.Queues = append(report.Queues, QueueHealthCheck{
				QueueID: qid, Status: "unknown", Healthy: false,
			})
			allHealthy = false
			continue
		}
		healthy := q.Status == domain.QueueStatusHealthy
		if !healthy {
			allHealthy = false
		}
		report.Queues = append(report.Queues, QueueHealthCheck{
			QueueID:      q.ID,
			QueueName:    q.Name,
			Status:       string(q.Status),
			Healthy:      healthy,
			BacklogDepth: q.BacklogDepth,
			RetryRate:    q.RetryRate,
		})
	}
	report.AllHealthy = allHealthy
	return report, nil
}

// PostWindowReport summarizes health after a maintenance window.
type PostWindowReport struct {
	WindowID   string             `json:"window_id"`
	Title      string             `json:"title"`
	EndedAt    time.Time          `json:"ended_at"`
	CheckedAt  time.Time          `json:"checked_at"`
	AllHealthy bool               `json:"all_healthy"`
	Queues     []QueueHealthCheck `json:"queues"`
}

// QueueHealthCheck represents a single queue health check result.
type QueueHealthCheck struct {
	QueueID      string  `json:"queue_id"`
	QueueName    string  `json:"queue_name"`
	Status       string  `json:"status"`
	Healthy      bool    `json:"healthy"`
	BacklogDepth int     `json:"backlog_depth"`
	RetryRate    float64 `json:"retry_rate"`
}
