// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package trace

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func setupTraceTest(t *testing.T) (*Assembler, context.Context) {
	t.Helper()
	store := memory.NewStore()
	ctx := context.Background()

	// Create queues
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q-orders", Name: "OrderQueue"}))
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q-payments", Name: "PaymentQueue"}))
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q-fulfill", Name: "FulfillmentQueue"}))

	// Create a cross-queue transaction
	now := time.Now()
	require.NoError(t, store.UpsertJob(ctx, domain.Job{
		ID: "j1", QueueID: "q-orders", CorrelationID: "txn-100",
		Status: domain.JobStatusSucceeded, JobType: "CreateOrder",
		CreatedAt: now.Add(-3 * time.Second), UpdatedAt: now.Add(-2 * time.Second),
	}))
	require.NoError(t, store.UpsertJob(ctx, domain.Job{
		ID: "j2", QueueID: "q-payments", CorrelationID: "txn-100",
		Status: domain.JobStatusSucceeded, JobType: "ChargePayment",
		CreatedAt: now.Add(-2 * time.Second), UpdatedAt: now.Add(-1 * time.Second),
	}))
	require.NoError(t, store.UpsertJob(ctx, domain.Job{
		ID: "j3", QueueID: "q-fulfill", CorrelationID: "txn-100",
		Status: domain.JobStatusSucceeded, JobType: "ShipOrder",
		CreatedAt: now.Add(-1 * time.Second), UpdatedAt: now,
	}))

	// Single-queue job (should not appear in cross-queue traces)
	require.NoError(t, store.UpsertJob(ctx, domain.Job{
		ID: "j4", QueueID: "q-orders", CorrelationID: "txn-200",
		Status: domain.JobStatusSucceeded,
		CreatedAt: now, UpdatedAt: now,
	}))

	return NewAssembler(store.Jobs(), store.Queues(), store.Attempts()), ctx
}

func TestAssembleTrace(t *testing.T) {
	assembler, ctx := setupTraceTest(t)

	txn, err := assembler.AssembleTrace(ctx, "txn-100")
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if txn.CorrelationID != "txn-100" {
		t.Fatal("correlation ID mismatch")
	}
	if len(txn.Spans) != 3 {
		t.Fatalf("expected 3 spans, got %d", len(txn.Spans))
	}
	if txn.QueueCount != 3 {
		t.Fatalf("expected 3 queues, got %d", txn.QueueCount)
	}
	if txn.Status != "completed" {
		t.Fatalf("expected completed, got %s", txn.Status)
	}
	if txn.TotalDuration <= 0 {
		t.Fatal("expected positive total duration")
	}

	// First span should be orders (earliest)
	if txn.Spans[0].QueueName != "OrderQueue" {
		t.Fatalf("expected OrderQueue first, got %s", txn.Spans[0].QueueName)
	}
}

func TestAssembleTrace_Bottleneck(t *testing.T) {
	assembler, ctx := setupTraceTest(t)

	txn, _ := assembler.AssembleTrace(ctx, "txn-100")
	if txn.Bottleneck == nil {
		t.Fatal("expected bottleneck to be identified")
	}
	if txn.Bottleneck.Duration <= 0 {
		t.Fatal("bottleneck duration should be positive")
	}
}

func TestAssembleTrace_StageBreakdown(t *testing.T) {
	assembler, ctx := setupTraceTest(t)

	txn, _ := assembler.AssembleTrace(ctx, "txn-100")
	if len(txn.StageBreakdown) != 3 {
		t.Fatalf("expected 3 stages, got %d", len(txn.StageBreakdown))
	}

	hasCritical := false
	for _, s := range txn.StageBreakdown {
		if s.IsCriticalPath {
			hasCritical = true
		}
	}
	if !hasCritical {
		t.Fatal("expected one stage marked as critical path")
	}
}

func TestAssembleTrace_EmptyCorrelation(t *testing.T) {
	assembler, _ := setupTraceTest(t)
	_, err := assembler.AssembleTrace(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty correlation ID")
	}
}

func TestAssembleTrace_NotFound(t *testing.T) {
	assembler, ctx := setupTraceTest(t)
	_, err := assembler.AssembleTrace(ctx, "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent correlation")
	}
}

func TestListTraces(t *testing.T) {
	assembler, ctx := setupTraceTest(t)

	traces, err := assembler.ListTraces(ctx, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	// txn-100 spans 3 queues, txn-200 is single-queue
	if len(traces) != 1 {
		t.Fatalf("expected 1 cross-queue trace, got %d", len(traces))
	}
	if traces[0] != "txn-100" {
		t.Fatalf("expected txn-100, got %s", traces[0])
	}
}

func TestAssembleTrace_Caching(t *testing.T) {
	assembler, ctx := setupTraceTest(t)

	txn1, _ := assembler.AssembleTrace(ctx, "txn-100")
	txn2, _ := assembler.AssembleTrace(ctx, "txn-100")

	if txn1 != txn2 {
		t.Fatal("expected cached result to be same pointer")
	}

	assembler.ClearCache()
	txn3, _ := assembler.AssembleTrace(ctx, "txn-100")
	if txn3 == txn1 {
		t.Fatal("expected new result after cache clear")
	}
}

func TestTransactionStatus_Failed(t *testing.T) {
	spans := []TraceSpan{
		{Status: string(domain.JobStatusSucceeded)},
		{Status: string(domain.JobStatusFailed)},
	}
	if computeTransactionStatus(spans) != "failed" {
		t.Fatal("expected failed status")
	}
}

func TestTransactionStatus_InProgress(t *testing.T) {
	spans := []TraceSpan{
		{Status: string(domain.JobStatusSucceeded)},
		{Status: string(domain.JobStatusRunning)},
	}
	if computeTransactionStatus(spans) != "in_progress" {
		t.Fatal("expected in_progress status")
	}
}
