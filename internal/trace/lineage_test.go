// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package trace_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
	"github.com/workergraph/workergraph/internal/trace"
)

func newLineageTracker(s *memory.Store) *trace.LineageTracker {
	return trace.NewLineageTracker(s, s, s)
}

// --- NewLineageTracker ---

func TestNewLineageTracker_Initialization(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	lt := newLineageTracker(s)
	assert.NotNil(t, lt)
	assert.Empty(t, lt.ListSLOs())
}

// --- SLO CRUD ---

func TestSLO_AddRemoveList(t *testing.T) {
	t.Parallel()
	lt := newLineageTracker(memory.NewStore())

	lt.AddSLO(trace.TransactionSLO{ID: "slo-1", Name: "Order Flow", MaxLatency: 5 * time.Second})
	lt.AddSLO(trace.TransactionSLO{ID: "slo-2", Name: "Payment Flow", MaxLatency: 3 * time.Second})

	slos := lt.ListSLOs()
	assert.Len(t, slos, 2)

	lt.RemoveSLO("slo-1")
	assert.Len(t, lt.ListSLOs(), 1)

	lt.RemoveSLO("slo-2")
	assert.Empty(t, lt.ListSLOs())
}

func TestSLO_AddSetsCreatedAt(t *testing.T) {
	t.Parallel()
	lt := newLineageTracker(memory.NewStore())

	lt.AddSLO(trace.TransactionSLO{ID: "slo-ts", Name: "Test"})
	slos := lt.ListSLOs()
	require.Len(t, slos, 1)
	assert.False(t, slos[0].CreatedAt.IsZero())
}

func TestSLO_RemoveNonexistent(t *testing.T) {
	t.Parallel()
	lt := newLineageTracker(memory.NewStore())
	lt.RemoveSLO("nonexistent") // should not panic
}

// --- BuildFlow ---

func TestBuildFlow_EmptyCorrelation(t *testing.T) {
	t.Parallel()
	lt := newLineageTracker(memory.NewStore())

	_, err := lt.BuildFlow(context.Background(), "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "correlation ID is required")
}

func TestBuildFlow_NoJobsFound(t *testing.T) {
	t.Parallel()
	lt := newLineageTracker(memory.NewStore())

	_, err := lt.BuildFlow(context.Background(), "missing-corr-id")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no jobs found")
}

func TestBuildFlow_SingleJob(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	lt := newLineageTracker(s)
	ctx := context.Background()

	now := time.Now().UTC()
	s.UpsertJob(ctx, domain.Job{
		ID:            "j-1",
		QueueID:       "q-1",
		CorrelationID: "corr-1",
		JobType:       "process_order",
		Status:        domain.JobStatusSucceeded,
		CreatedAt:     now,
		UpdatedAt:     now.Add(100 * time.Millisecond),
	})
	s.UpsertQueue(ctx, domain.Queue{ID: "q-1", Name: "orders", Technology: domain.TechnologySidekiq})

	flow, err := lt.BuildFlow(ctx, "corr-1")
	require.NoError(t, err)
	assert.Equal(t, "corr-1", flow.CorrelationID)
	assert.Len(t, flow.Hops, 1)
	assert.Equal(t, "completed", flow.Status)
	assert.Equal(t, "q-1", flow.Hops[0].QueueID)
	assert.Equal(t, "orders", flow.Hops[0].QueueName)
}

func TestBuildFlow_MultipleJobs(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	lt := newLineageTracker(s)
	ctx := context.Background()

	base := time.Now().UTC()
	s.UpsertJob(ctx, domain.Job{
		ID: "j-1", QueueID: "q-1", CorrelationID: "corr-multi",
		Status: domain.JobStatusSucceeded, CreatedAt: base, UpdatedAt: base.Add(50 * time.Millisecond),
	})
	s.UpsertJob(ctx, domain.Job{
		ID: "j-2", QueueID: "q-2", CorrelationID: "corr-multi",
		Status: domain.JobStatusSucceeded, CreatedAt: base.Add(100 * time.Millisecond), UpdatedAt: base.Add(250 * time.Millisecond),
	})
	s.UpsertQueue(ctx, domain.Queue{ID: "q-1", Name: "ingest", Technology: domain.TechnologySidekiq})
	s.UpsertQueue(ctx, domain.Queue{ID: "q-2", Name: "process", Technology: domain.TechnologyCelery})

	flow, err := lt.BuildFlow(ctx, "corr-multi")
	require.NoError(t, err)
	assert.Len(t, flow.Hops, 2)
	assert.Equal(t, 1, flow.Hops[0].Order)
	assert.Equal(t, 2, flow.Hops[1].Order)
	assert.Len(t, flow.TechStack, 2)
}

func TestBuildFlow_WithSLOEvaluation(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	lt := newLineageTracker(s)
	ctx := context.Background()

	lt.AddSLO(trace.TransactionSLO{
		ID: "slo-fast", Name: "Fast SLO", MaxLatency: 500 * time.Millisecond,
	})
	lt.AddSLO(trace.TransactionSLO{
		ID: "slo-slow", Name: "Slow SLO", MaxLatency: 10 * time.Second,
	})

	base := time.Now().UTC()
	s.UpsertJob(ctx, domain.Job{
		ID: "j-slo", QueueID: "q-1", CorrelationID: "corr-slo",
		Status: domain.JobStatusSucceeded, CreatedAt: base, UpdatedAt: base.Add(200 * time.Millisecond),
	})

	flow, err := lt.BuildFlow(ctx, "corr-slo")
	require.NoError(t, err)
	assert.Len(t, flow.SLOResults, 2)
}

func TestBuildFlow_FailedJob(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	lt := newLineageTracker(s)
	ctx := context.Background()

	s.UpsertJob(ctx, domain.Job{
		ID: "j-fail", QueueID: "q-1", CorrelationID: "corr-fail",
		Status: domain.JobStatusFailed, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})

	flow, err := lt.BuildFlow(ctx, "corr-fail")
	require.NoError(t, err)
	assert.Equal(t, "failed", flow.Status)
}

func TestBuildFlow_InProgressJob(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	lt := newLineageTracker(s)
	ctx := context.Background()

	s.UpsertJob(ctx, domain.Job{
		ID: "j-run", QueueID: "q-1", CorrelationID: "corr-running",
		Status: domain.JobStatusRunning, CreatedAt: time.Now(),
	})

	flow, err := lt.BuildFlow(ctx, "corr-running")
	require.NoError(t, err)
	assert.Equal(t, "in_progress", flow.Status)
}
