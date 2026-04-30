// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"math"
	"time"

	domain "github.com/workergraph/workergraph/internal/domain"
)

// HeartbeatGapDetector identifies workers that have not sent a heartbeat within
// the configured threshold. Missing heartbeats may indicate crashed or stuck
// worker processes.
type HeartbeatGapDetector struct {
	threshold time.Duration
}

// NewHeartbeatGapDetector creates a detector that fires when a worker's last
// heartbeat exceeds the threshold duration. Default threshold is 5 minutes.
func NewHeartbeatGapDetector(threshold time.Duration) *HeartbeatGapDetector {
	if threshold <= 0 {
		threshold = 5 * time.Minute
	}
	return &HeartbeatGapDetector{threshold: threshold}
}

func (d *HeartbeatGapDetector) Name() string {
	return string(domain.IncidentTypeHeartbeatGap)
}

func (d *HeartbeatGapDetector) Detect(_ context.Context, snapshot *Snapshot) ([]domain.Incident, error) {
	now := time.Now().UTC()
	incidents := make([]domain.Incident, 0)

	for _, worker := range snapshot.Workers {
		gap := now.Sub(worker.LastHeartbeatAt)
		if worker.LastHeartbeatAt.IsZero() {
			gap = d.threshold + time.Second
		}
		if gap <= d.threshold {
			continue
		}

		severity := domain.IncidentSeveritySEV3
		switch {
		case gap >= d.threshold*6:
			severity = domain.IncidentSeveritySEV1
		case gap >= d.threshold*3:
			severity = domain.IncidentSeveritySEV2
		}

		// Confidence starts at 0.75 and increases proportionally to how far the
		// gap exceeds the threshold, scaling by 1/(10×threshold). Long gaps
		// converge toward 0.99 without reaching certainty.
		confidence := math.Min(0.99, 0.75+float64(gap)/(float64(d.threshold)*10))
		findings := []domain.Finding{{
			Summary:      fmt.Sprintf("Worker %s heartbeat gap is %s", worker.ID, gap.Truncate(time.Second)),
			Confidence:   confidence,
			EvidenceRefs: []string{fmt.Sprintf("worker:%s", worker.ID), fmt.Sprintf("metric:last_heartbeat_at:%s", worker.LastHeartbeatAt.UTC().Format(time.RFC3339))},
		}}
		incidents = append(incidents, newIncident(domain.IncidentTypeHeartbeatGap, worker.WorkspaceID, nil, severity, findings, now))
	}

	return incidents, nil
}
