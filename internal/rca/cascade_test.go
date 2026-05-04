// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rca

import (
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestCascadeDetector_DetectCascade(t *testing.T) {
	cd := NewCascadeDetector()
	cd.AddDependency("q-upstream", "q-downstream")

	now := time.Now().UTC()

	// Record upstream degradation
	cd.RecordSnapshot(QueueSnapshot{QueueID: "q-upstream", BacklogDepth: 5, Status: "healthy", Timestamp: now.Add(-10 * time.Minute)})
	cd.RecordSnapshot(QueueSnapshot{QueueID: "q-upstream", BacklogDepth: 150, Status: "stalled", Timestamp: now.Add(-5 * time.Minute)})

	// Record downstream degradation (after upstream)
	cd.RecordSnapshot(QueueSnapshot{QueueID: "q-downstream", BacklogDepth: 3, Status: "healthy", Timestamp: now.Add(-10 * time.Minute)})
	cd.RecordSnapshot(QueueSnapshot{QueueID: "q-downstream", BacklogDepth: 80, Status: "degraded", Timestamp: now.Add(-3 * time.Minute)})

	results := cd.DetectCascade([]string{"q-upstream"})
	if len(results) == 0 {
		t.Fatal("expected cascade to be detected")
	}

	r := results[0]
	if r.RootCauseQueue != "q-upstream" {
		t.Errorf("expected root cause q-upstream, got %s", r.RootCauseQueue)
	}
	if len(r.AffectedQueues) != 1 || r.AffectedQueues[0] != "q-downstream" {
		t.Errorf("expected affected queue q-downstream, got %v", r.AffectedQueues)
	}
	if r.Confidence <= 0 {
		t.Errorf("expected positive confidence, got %f", r.Confidence)
	}
}

func TestCascadeDetector_InferDependencies(t *testing.T) {
	cd := NewCascadeDetector()

	queues := []domain.Queue{
		{ID: "q-a", WorkspaceID: "ws"},
		{ID: "q-b", WorkspaceID: "ws"},
	}

	incidents := []domain.Incident{
		{ID: "inc-1", QueueIDs: []string{"q-a", "q-b"}},
		{ID: "inc-2", QueueIDs: []string{"q-a", "q-b"}},
		{ID: "inc-3", QueueIDs: []string{"q-a", "q-b"}},
	}

	edges := cd.InferDependencies(queues, incidents)
	if len(edges) == 0 {
		t.Fatal("expected inferred dependencies")
	}
	if !edges[0].Inferred {
		t.Error("expected edge to be marked as inferred")
	}
}

func TestCorrelateDeployments(t *testing.T) {
	now := time.Now().UTC()
	deployments := []domain.Deployment{
		{ID: "d-1", Service: "api", SHA: "abc123", DeployedAt: now.Add(-10 * time.Minute)},
		{ID: "d-2", Service: "worker", SHA: "def456", DeployedAt: now.Add(-2 * time.Hour)},
	}

	results := CorrelateDeployments(deployments, now, 30*time.Minute)
	if len(results) != 1 {
		t.Fatalf("expected 1 correlated deployment, got %d", len(results))
	}
	if results[0].DeploymentID != "d-1" {
		t.Errorf("expected d-1, got %s", results[0].DeploymentID)
	}
	if results[0].Score <= 0 {
		t.Errorf("expected positive score, got %f", results[0].Score)
	}
}
