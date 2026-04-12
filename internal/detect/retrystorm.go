package detect

import (
	"context"
	"fmt"
	"math"
	"time"

	domain "github.com/workergraph/workergraph/internal/domain"
)

type RetryStormDetector struct {
	threshold float64
}

func NewRetryStormDetector(threshold float64) *RetryStormDetector {
	if threshold <= 0 {
		threshold = 0.3
	}
	return &RetryStormDetector{threshold: threshold}
}

func (d *RetryStormDetector) Name() string {
	return string(domain.IncidentTypeRetryStorm)
}

func (d *RetryStormDetector) Detect(_ context.Context, snapshot *Snapshot) ([]domain.Incident, error) {
	now := time.Now().UTC()
	incidents := make([]domain.Incident, 0)

	for _, queue := range snapshot.Queues {
		if queue.RetryRate < d.threshold {
			continue
		}

		severity := domain.IncidentSeveritySEV4
		switch {
		case queue.RetryRate >= 0.75:
			severity = domain.IncidentSeveritySEV1
		case queue.RetryRate >= 0.5:
			severity = domain.IncidentSeveritySEV2
		case queue.RetryRate >= 0.4:
			severity = domain.IncidentSeveritySEV3
		}

		confidence := math.Min(0.99, 0.65+(queue.RetryRate/2))
		findings := []domain.Finding{{
			Summary:      fmt.Sprintf("Queue %s retry rate is %.0f%%", queueLabel(queue), queue.RetryRate*100),
			Confidence:   confidence,
			EvidenceRefs: []string{fmt.Sprintf("queue:%s", queue.ID), fmt.Sprintf("metric:retry_rate:%.4f", queue.RetryRate), fmt.Sprintf("metric:backlog_depth:%d", queue.BacklogDepth)},
		}}
		incidents = append(incidents, newIncident(domain.IncidentTypeRetryStorm, queue.WorkspaceID, []string{queue.ID}, severity, findings, now))
	}

	return incidents, nil
}
