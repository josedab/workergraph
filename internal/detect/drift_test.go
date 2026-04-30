// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestDriftEngine_NoBaseline(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	engine := NewDriftEngine(store.Queues(), store.Workers(), nil)

	_, err := engine.Check(context.Background())
	if err == nil {
		t.Fatal("expected error for nil baseline")
	}
}

func TestDriftEngine_NoDrift(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", Status: domain.QueueStatusHealthy}))

	baseline := &BaselineConfig{
		Version:     "1.0",
		Environment: "production",
		Queues: []BaselineQueue{
			{Name: "orders", AllowedStatuses: []string{"healthy", "degraded"}},
		},
	}

	engine := NewDriftEngine(store.Queues(), store.Workers(), baseline)
	report, err := engine.Check(ctx)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if report.DriftCount != 0 {
		t.Fatalf("expected 0 drifts, got %d", report.DriftCount)
	}
	if report.OverallStatus != DriftStatusOK {
		t.Fatalf("expected OK status, got %s", report.OverallStatus)
	}
}

func TestDriftEngine_MissingQueue(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	baseline := &BaselineConfig{
		Version: "1.0",
		Queues:  []BaselineQueue{{Name: "payments"}},
	}

	engine := NewDriftEngine(store.Queues(), store.Workers(), baseline)
	report, err := engine.Check(ctx)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if report.DriftCount != 1 {
		t.Fatalf("expected 1 drift, got %d", report.DriftCount)
	}
	if report.Results[0].DriftType != DriftStatusMissingQueue {
		t.Fatalf("expected missing_queue, got %s", report.Results[0].DriftType)
	}
}

func TestDriftEngine_ExtraQueue(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders"}))
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "unknown-queue"}))

	baseline := &BaselineConfig{
		Version: "1.0",
		Queues:  []BaselineQueue{{Name: "orders"}},
	}

	engine := NewDriftEngine(store.Queues(), store.Workers(), baseline)
	report, err := engine.Check(ctx)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if report.DriftCount != 1 {
		t.Fatalf("expected 1 drift (extra queue), got %d", report.DriftCount)
	}
	if report.Results[0].DriftType != DriftStatusExtraQueue {
		t.Fatalf("expected extra_queue, got %s", report.Results[0].DriftType)
	}
}

func TestDriftEngine_PolicyViolation(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", RetryRate: 0.50, BacklogDepth: 200}))

	baseline := &BaselineConfig{
		Version: "1.0",
		Queues: []BaselineQueue{
			{Name: "orders", MaxRetryRate: 0.25, MaxBacklogDepth: 100},
		},
	}

	engine := NewDriftEngine(store.Queues(), store.Workers(), baseline)
	report, err := engine.Check(ctx)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if report.DriftCount != 2 {
		t.Fatalf("expected 2 drifts (retry + backlog), got %d", report.DriftCount)
	}
}

func TestDriftEngine_StatusDrift(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", Status: domain.QueueStatusStalled}))

	baseline := &BaselineConfig{
		Version: "1.0",
		Queues: []BaselineQueue{
			{Name: "orders", AllowedStatuses: []string{"healthy", "degraded"}},
		},
	}

	engine := NewDriftEngine(store.Queues(), store.Workers(), baseline)
	report, err := engine.Check(ctx)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if report.DriftCount != 1 {
		t.Fatalf("expected 1 drift, got %d", report.DriftCount)
	}
	if report.Results[0].DriftType != DriftStatusStatusDrift {
		t.Fatalf("expected status_drift, got %s", report.Results[0].DriftType)
	}
}
