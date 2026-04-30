// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// DeadLetterSurgeDetector identifies queues with a high number of dead-lettered
// jobs, which typically indicates persistent processing failures. It first
// attempts to count via the JobStore; if unavailable, it falls back to
// source_metadata keys on the queue snapshot.
type DeadLetterSurgeDetector struct {
	jobs      store.JobStore
	threshold int
}

// NewDeadLetterSurgeDetector creates a detector that fires when a queue has
// more than threshold dead-lettered jobs. It queries the JobStore if available,
// otherwise falls back to source_metadata keys. Default threshold is 25.
func NewDeadLetterSurgeDetector(jobs store.JobStore, threshold int) *DeadLetterSurgeDetector {
	if threshold <= 0 {
		threshold = 25
	}
	return &DeadLetterSurgeDetector{jobs: jobs, threshold: threshold}
}

func (d *DeadLetterSurgeDetector) Name() string {
	return string(domain.IncidentTypeDeadLetterSurge)
}

func (d *DeadLetterSurgeDetector) Detect(ctx context.Context, snapshot *Snapshot) ([]domain.Incident, error) {
	counts, err := d.deadLetterCounts(ctx, snapshot)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	incidents := make([]domain.Incident, 0)
	for _, queue := range snapshot.Queues {
		count := counts[queue.ID]
		if count < d.threshold {
			continue
		}
		severity := domain.IncidentSeveritySEV3
		switch {
		case count >= d.threshold*4:
			severity = domain.IncidentSeveritySEV1
		case count >= d.threshold*2:
			severity = domain.IncidentSeveritySEV2
		}
		findings := []domain.Finding{{
			Summary:      fmt.Sprintf("Queue %s has %d dead-lettered jobs", queueLabel(queue), count),
			Confidence:   0.9,
			EvidenceRefs: []string{fmt.Sprintf("queue:%s", queue.ID), fmt.Sprintf("metric:dead_lettered_jobs:%d", count)},
		}}
		incidents = append(incidents, newIncident(domain.IncidentTypeDeadLetterSurge, queue.WorkspaceID, []string{queue.ID}, severity, findings, now))
	}
	return incidents, nil
}

func (d *DeadLetterSurgeDetector) deadLetterCounts(ctx context.Context, snapshot *Snapshot) (map[string]int, error) {
	if d.jobs != nil {
		jobs, err := d.jobs.ListJobs(ctx, domain.JobFilters{Status: domain.JobStatusDeadLettered})
		if err != nil {
			return nil, err
		}
		counts := make(map[string]int)
		for _, job := range jobs {
			if job.QueueID == "" {
				continue
			}
			counts[job.QueueID]++
		}
		return counts, nil
	}

	counts := make(map[string]int)
	for _, queue := range snapshot.Queues {
		for _, key := range []string{"dead_lettered_count", "dead_letter_count", "dead_letter_jobs"} {
			value, ok := queue.SourceMetadata[key]
			if !ok {
				continue
			}
			switch typed := value.(type) {
			case int:
				counts[queue.ID] = typed
			case int32:
				counts[queue.ID] = int(typed)
			case int64:
				counts[queue.ID] = int(typed)
			case float64:
				counts[queue.ID] = int(typed)
			case float32:
				counts[queue.ID] = int(typed)
			}
			break
		}
	}
	return counts, nil
}
