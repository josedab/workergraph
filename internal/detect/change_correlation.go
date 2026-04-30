// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// DeployCorrelation represents a correlation between an incident and a deployment.
type DeployCorrelation struct {
	DeploymentID string  `json:"deployment_id"`
	Service      string  `json:"service"`
	SHA          string  `json:"sha"`
	Score        float64 `json:"score"`
	Reason       string  `json:"reason"`
}

// ChangeCorrelator scans deployments within a time window of each incident
// and computes a correlation score based on temporal proximity and service overlap.
type ChangeCorrelator struct {
	deployments store.DeploymentStore
	incidents   store.IncidentStore
	queues      store.QueueStore
	beforeWindow time.Duration
	afterWindow  time.Duration
}

// NewChangeCorrelator creates a correlator with configurable time windows.
func NewChangeCorrelator(
	deployments store.DeploymentStore,
	incidents store.IncidentStore,
	queues store.QueueStore,
) *ChangeCorrelator {
	return &ChangeCorrelator{
		deployments:  deployments,
		incidents:    incidents,
		queues:       queues,
		beforeWindow: 30 * time.Minute,
		afterWindow:  5 * time.Minute,
	}
}

// CorrelateIncident finds deployments correlated with the given incident.
func (cc *ChangeCorrelator) CorrelateIncident(ctx context.Context, incidentID string) ([]DeployCorrelation, error) {
	incident, err := cc.incidents.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, fmt.Errorf("change_correlation: get incident: %w", err)
	}

	deployments, err := cc.deployments.ListDeployments(ctx)
	if err != nil {
		return nil, fmt.Errorf("change_correlation: list deployments: %w", err)
	}

	windowStart := incident.FirstSeenAt.Add(-cc.beforeWindow)
	windowEnd := incident.FirstSeenAt.Add(cc.afterWindow)

	var correlations []DeployCorrelation
	for _, deploy := range deployments {
		if deploy.DeployedAt.Before(windowStart) || deploy.DeployedAt.After(windowEnd) {
			continue
		}

		score := cc.computeScore(incident, deploy)
		if score < 0.1 {
			continue
		}

		correlations = append(correlations, DeployCorrelation{
			DeploymentID: deploy.ID,
			Service:      deploy.Service,
			SHA:          deploy.SHA,
			Score:        score,
			Reason:       cc.correlationReason(score, deploy),
		})
	}

	sort.Slice(correlations, func(i, j int) bool {
		return correlations[i].Score > correlations[j].Score
	})
	return correlations, nil
}

func (cc *ChangeCorrelator) computeScore(incident domain.Incident, deploy domain.Deployment) float64 {
	// Temporal proximity score (0-0.6): closer deploys score higher
	timeDiff := math.Abs(incident.FirstSeenAt.Sub(deploy.DeployedAt).Seconds())
	maxWindow := cc.beforeWindow.Seconds()
	temporalScore := 0.6 * (1.0 - math.Min(timeDiff/maxWindow, 1.0))

	// Service overlap score (0-0.4): if deploy service matches queue owner
	serviceScore := 0.0
	for _, queueID := range incident.QueueIDs {
		if queueID == deploy.Service || deploy.Environment == "production" {
			serviceScore = 0.4
			break
		}
	}

	return math.Min(temporalScore+serviceScore, 1.0)
}

func (cc *ChangeCorrelator) correlationReason(score float64, deploy domain.Deployment) string {
	if score >= 0.8 {
		return fmt.Sprintf("High confidence: deployment %s (%s) deployed shortly before incident", deploy.Service, deploy.SHA[:minLen(len(deploy.SHA), 8)])
	}
	if score >= 0.5 {
		return fmt.Sprintf("Medium confidence: deployment %s within correlation window", deploy.Service)
	}
	return fmt.Sprintf("Low confidence: deployment %s within extended window", deploy.Service)
}

func minLen(a, b int) int {
	if a < b {
		return a
	}
	return b
}
