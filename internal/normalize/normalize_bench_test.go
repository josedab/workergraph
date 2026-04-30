// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package normalize

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func BenchmarkProcess_Queue(b *testing.B) {
	store := memory.NewStore()
	n := New(store, store, store, store)
	env := domain.Envelope{
		EventID:    "bench-1",
		EntityType: "queue",
		EntityID:   "q1",
		EventType:  "queue.snapshot",
		OccurredAt: time.Now().UTC(),
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
		SourceMetadata: map[string]interface{}{
			"name":            "default",
			"backlog_depth":   100,
			"retry_rate":      0.05,
			"drain_eta_seconds": 30,
			"status":          "healthy",
		},
	}
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = n.Process(ctx, env)
	}
}

func BenchmarkProcess_Job(b *testing.B) {
	store := memory.NewStore()
	n := New(store, store, store, store)
	env := domain.Envelope{
		EventID:    "bench-1",
		EntityType: "job",
		EntityID:   "j1",
		EventType:  "job.completed",
		OccurredAt: time.Now().UTC(),
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
		Normalized: domain.NormalizedData{QueueID: "q1", Status: "succeeded"},
		SourceMetadata: map[string]interface{}{
			"job_type": "EmailWorker",
		},
	}
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = n.Process(ctx, env)
	}
}

func BenchmarkProcess_Worker(b *testing.B) {
	store := memory.NewStore()
	n := New(store, store, store, store)
	env := domain.Envelope{
		EventID:    "bench-1",
		EntityType: "worker",
		EntityID:   "w1",
		EventType:  "worker.heartbeat",
		OccurredAt: time.Now().UTC(),
		Source:     domain.SourceInfo{Technology: domain.TechnologySidekiq},
		SourceMetadata: map[string]interface{}{
			"host":      "worker-1",
			"status":    "busy",
			"occupancy": 0.75,
		},
	}
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = n.Process(ctx, env)
	}
}
