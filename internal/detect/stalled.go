// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"time"

	domain "github.com/workergraph/workergraph/internal/domain"
)

// StalledQueueDetector identifies queues that have stopped processing. A queue
// is considered stalled if it has an explicit "stalled" status or if its backlog
// exceeds the threshold while the drain ETA is unacceptably long.
type StalledQueueDetector struct {
	backlogThreshold int
	drainThreshold   int
}

// NewStalledQueueDetector creates a detector that fires when a queue has an
// explicit "stalled" status, or when its backlog exceeds backlogThreshold and
// drain ETA exceeds drainThreshold seconds. Defaults: 1000 backlog, 3600s drain.
func NewStalledQueueDetector(backlogThreshold, drainThreshold int) *StalledQueueDetector {
	if backlogThreshold <= 0 {
		backlogThreshold = 1000
	}
	if drainThreshold <= 0 {
		drainThreshold = 3600
	}

	return &StalledQueueDetector{
		backlogThreshold: backlogThreshold,
		drainThreshold:   drainThreshold,
	}
}

func (d *StalledQueueDetector) Name() string {
	return string(domain.IncidentTypeStalledQueue)
}

func (d *StalledQueueDetector) Detect(_ context.Context, snapshot *Snapshot) ([]domain.Incident, error) {
	now := time.Now().UTC()
	incidents := make([]domain.Incident, 0)

	for _, queue := range snapshot.Queues {
		explicitlyStalled := queue.Status == domain.QueueStatusStalled
		slowDrain := queue.BacklogDepth >= d.backlogThreshold && queue.DrainETASeconds >= d.drainThreshold
		if !explicitlyStalled && !slowDrain {
			continue
		}

		severity := domain.IncidentSeveritySEV3
		switch {
		case queue.BacklogDepth >= d.backlogThreshold*10 || queue.DrainETASeconds >= d.drainThreshold*4:
			severity = domain.IncidentSeveritySEV1
		case explicitlyStalled || queue.BacklogDepth >= d.backlogThreshold*5 || queue.DrainETASeconds >= d.drainThreshold*2:
			severity = domain.IncidentSeveritySEV2
		}

		summary := fmt.Sprintf("Queue %s is stalled", queueLabel(queue))
		if !explicitlyStalled {
			summary = fmt.Sprintf("Queue %s has backlog %d with drain ETA %ds", queueLabel(queue), queue.BacklogDepth, queue.DrainETASeconds)
		}

		findings := []domain.Finding{{
			Summary:      summary,
			Confidence:   0.87,
			EvidenceRefs: []string{fmt.Sprintf("queue:%s", queue.ID), fmt.Sprintf("metric:backlog_depth:%d", queue.BacklogDepth), fmt.Sprintf("metric:drain_eta_seconds:%d", queue.DrainETASeconds)},
		}}
		incidents = append(incidents, newIncident(domain.IncidentTypeStalledQueue, queue.WorkspaceID, []string{queue.ID}, severity, findings, now))
	}

	return incidents, nil
}
