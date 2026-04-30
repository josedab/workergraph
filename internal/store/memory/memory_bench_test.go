// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"fmt"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func BenchmarkUpsertQueue(b *testing.B) {
	s := NewStore()
	ctx := context.Background()
	q := domain.Queue{ID: "q1", Name: "default", Technology: domain.TechnologySidekiq, Status: domain.QueueStatusHealthy}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.UpsertQueue(ctx, q)
	}
}

func BenchmarkGetQueue(b *testing.B) {
	s := NewStore()
	ctx := context.Background()
	_ = s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "default"})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.GetQueue(ctx, "q1")
	}
}

func BenchmarkListQueues(b *testing.B) {
	s := NewStore()
	ctx := context.Background()
	for i := 0; i < 100; i++ {
		_ = s.UpsertQueue(ctx, domain.Queue{ID: fmt.Sprintf("q%d", i), Name: fmt.Sprintf("queue-%d", i), Technology: domain.TechnologySidekiq})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.ListQueues(ctx, domain.QueueFilters{})
	}
}

func BenchmarkUpsertWorker(b *testing.B) {
	s := NewStore()
	ctx := context.Background()
	w := domain.Worker{ID: "w1", Host: "worker-1", Technology: domain.TechnologySidekiq, Status: domain.WorkerStatusBusy}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.UpsertWorker(ctx, w)
	}
}

func BenchmarkUpsertJob(b *testing.B) {
	s := NewStore()
	ctx := context.Background()
	j := domain.Job{ID: "j1", QueueID: "q1", Status: domain.JobStatusRunning}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.UpsertJob(ctx, j)
	}
}

func BenchmarkListIncidents(b *testing.B) {
	s := NewStore()
	ctx := context.Background()
	for i := 0; i < 50; i++ {
		_ = s.UpsertIncident(ctx, domain.Incident{ID: fmt.Sprintf("inc%d", i), Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.ListIncidents(ctx, domain.IncidentFilters{})
	}
}
