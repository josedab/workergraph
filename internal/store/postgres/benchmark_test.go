// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func BenchmarkMemoryStore_UpsertQueue(b *testing.B) {
	if os.Getenv("BENCHMARK") == "" {
		b.Skip("set BENCHMARK=1 to run benchmarks")
	}
	store := memory.NewStore()
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.UpsertQueue(ctx, domain.Queue{
			ID:          fmt.Sprintf("q-%d", i),
			WorkspaceID: "ws-bench",
			Name:        fmt.Sprintf("queue-%d", i),
			Technology:  domain.TechnologySidekiq,
			Status:      domain.QueueStatusHealthy,
		})
	}
}

func BenchmarkMemoryStore_ListQueues(b *testing.B) {
	if os.Getenv("BENCHMARK") == "" {
		b.Skip("set BENCHMARK=1 to run benchmarks")
	}
	store := memory.NewStore()
	ctx := context.Background()

	for i := 0; i < 1000; i++ {
		store.UpsertQueue(ctx, domain.Queue{
			ID:          fmt.Sprintf("q-%d", i),
			WorkspaceID: "ws-bench",
			Name:        fmt.Sprintf("queue-%d", i),
			Technology:  domain.TechnologySidekiq,
			Status:      domain.QueueStatusHealthy,
		})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.ListQueues(ctx, domain.QueueFilters{})
	}
}

func BenchmarkMemoryStore_UpsertWorker(b *testing.B) {
	if os.Getenv("BENCHMARK") == "" {
		b.Skip("set BENCHMARK=1 to run benchmarks")
	}
	store := memory.NewStore()
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.UpsertWorker(ctx, domain.Worker{
			ID:              fmt.Sprintf("w-%d", i),
			WorkspaceID:     "ws-bench",
			PoolID:          "pool-1",
			Technology:      domain.TechnologySidekiq,
			Status:          domain.WorkerStatusBusy,
			Occupancy:       0.75,
			LastHeartbeatAt: time.Now(),
		})
	}
}

func BenchmarkMemoryStore_UpsertIncident(b *testing.B) {
	if os.Getenv("BENCHMARK") == "" {
		b.Skip("set BENCHMARK=1 to run benchmarks")
	}
	store := memory.NewStore()
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.UpsertIncident(ctx, domain.Incident{
			ID:          fmt.Sprintf("inc-%d", i),
			WorkspaceID: "ws-bench",
			IncType:     domain.IncidentType("backlog_spike"),
			Severity:    domain.IncidentSeverity("sev2"),
			Status:      domain.IncidentStatus("active"),
			QueueIDs:    []string{"q-1"},
			FirstSeenAt: time.Now(),
		})
	}
}

func BenchmarkMemoryStore_AppendAuditEntry(b *testing.B) {
	if os.Getenv("BENCHMARK") == "" {
		b.Skip("set BENCHMARK=1 to run benchmarks")
	}
	store := memory.NewStore()
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.AppendAuditEntry(ctx, domain.AuditEntry{
			ID:          fmt.Sprintf("audit-%d", i),
			WorkspaceID: "ws-bench",
			Action:      "test",
			Actor:       "bench",
			TargetType:  "queue",
			TargetID:    "q-1",
			CreatedAt:   time.Now(),
		})
	}
}

func BenchmarkMemoryStore_GetQueue(b *testing.B) {
	if os.Getenv("BENCHMARK") == "" {
		b.Skip("set BENCHMARK=1 to run benchmarks")
	}
	store := memory.NewStore()
	ctx := context.Background()
	store.UpsertQueue(ctx, domain.Queue{
		ID:          "q-bench",
		WorkspaceID: "ws-bench",
		Name:        "bench",
		Technology:  domain.TechnologySidekiq,
		Status:      domain.QueueStatusHealthy,
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.GetQueue(ctx, "q-bench")
	}
}

func BenchmarkMemoryStore_UpsertJob(b *testing.B) {
	if os.Getenv("BENCHMARK") == "" {
		b.Skip("set BENCHMARK=1 to run benchmarks")
	}
	store := memory.NewStore()
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.UpsertJob(ctx, domain.Job{
			ID:          fmt.Sprintf("j-%d", i),
			WorkspaceID: "ws-bench",
			QueueID:     "q-1",
			JobType:     "test",
			Status:      domain.JobStatusRunning,
		})
	}
}

func BenchmarkMemoryStore_ListIncidents(b *testing.B) {
	if os.Getenv("BENCHMARK") == "" {
		b.Skip("set BENCHMARK=1 to run benchmarks")
	}
	store := memory.NewStore()
	ctx := context.Background()

	for i := 0; i < 500; i++ {
		store.UpsertIncident(ctx, domain.Incident{
			ID:          fmt.Sprintf("inc-%d", i),
			WorkspaceID: "ws-bench",
			IncType:     domain.IncidentType("backlog_spike"),
			Severity:    domain.IncidentSeverity("sev2"),
			Status:      domain.IncidentStatus("active"),
			QueueIDs:    []string{"q-1"},
			FirstSeenAt: time.Now(),
		})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store.ListIncidents(ctx, domain.IncidentFilters{})
	}
}
