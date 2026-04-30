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

// BacklogGrowthDetector identifies queues with dangerously large backlogs that
// also have elevated risk scores. Both conditions must be met to avoid false
// positives from intentionally large but healthy queues.
type BacklogGrowthDetector struct {
	threshold int
}

// NewBacklogGrowthDetector creates a detector that fires when a queue's backlog
// exceeds threshold and its risk score is above 70. Default threshold is 10000.
func NewBacklogGrowthDetector(threshold int) *BacklogGrowthDetector {
	if threshold <= 0 {
		threshold = 10000
	}
	return &BacklogGrowthDetector{threshold: threshold}
}

func (d *BacklogGrowthDetector) Name() string {
	return string(domain.IncidentTypeBacklogGrowth)
}

func (d *BacklogGrowthDetector) Detect(_ context.Context, snapshot *Snapshot) ([]domain.Incident, error) {
	now := time.Now().UTC()
	incidents := make([]domain.Incident, 0)

	for _, queue := range snapshot.Queues {
		if queue.BacklogDepth < d.threshold || queue.RiskScore <= 70 {
			continue
		}

		ratio := float64(queue.BacklogDepth) / float64(d.threshold)
		severity := domain.IncidentSeveritySEV4
		switch {
		case ratio >= 10 || queue.RiskScore >= 95:
			severity = domain.IncidentSeveritySEV1
		case ratio >= 5 || queue.RiskScore >= 90:
			severity = domain.IncidentSeveritySEV2
		case ratio >= 2 || queue.RiskScore >= 80:
			severity = domain.IncidentSeveritySEV3
		}

		// Confidence combines three signals: a base of 0.70, plus up to 0.50 from
		// backlog ratio (capped at 10x threshold, divided by 20), plus up to 0.50
		// from risk score (divided by 200). Capped at 0.99 to avoid certainty claims.
		confidence := math.Min(0.99, 0.7+(math.Min(ratio, 10)/20)+(queue.RiskScore/200))
		findings := []domain.Finding{{
			Summary:      fmt.Sprintf("Queue %s backlog depth is %d with risk score %.0f", queueLabel(queue), queue.BacklogDepth, queue.RiskScore),
			Confidence:   confidence,
			EvidenceRefs: []string{fmt.Sprintf("queue:%s", queue.ID), fmt.Sprintf("metric:backlog_depth:%d", queue.BacklogDepth), fmt.Sprintf("metric:risk_score:%.2f", queue.RiskScore)},
		}}
		incidents = append(incidents, newIncident(domain.IncidentTypeBacklogGrowth, queue.WorkspaceID, []string{queue.ID}, severity, findings, now))
	}

	return incidents, nil
}
