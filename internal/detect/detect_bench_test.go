// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func BenchmarkBacklogDetect(b *testing.B) {
	detector := NewBacklogGrowthDetector(10000)
	queues := make([]domain.Queue, 100)
	for i := range queues {
		queues[i] = domain.Queue{
			ID:           fmt.Sprintf("q-%d", i),
			Name:         fmt.Sprintf("queue-%d", i),
			BacklogDepth: i * 200,
			RiskScore:    float64(i) / 100.0,
		}
	}
	snapshot := &Snapshot{Queues: queues}
	ctx := context.Background()

	b.ResetTimer()
	for range b.N {
		_, _ = detector.Detect(ctx, snapshot)
	}
}

func BenchmarkRetryStormDetect(b *testing.B) {
	detector := NewRetryStormDetector(0.3)
	queues := make([]domain.Queue, 100)
	for i := range queues {
		queues[i] = domain.Queue{
			ID:        fmt.Sprintf("q-%d", i),
			Name:      fmt.Sprintf("queue-%d", i),
			RetryRate: float64(i) / 200.0,
		}
	}
	snapshot := &Snapshot{Queues: queues}
	ctx := context.Background()

	b.ResetTimer()
	for range b.N {
		_, _ = detector.Detect(ctx, snapshot)
	}
}

func BenchmarkStalledDetect(b *testing.B) {
	detector := NewStalledQueueDetector(1000, 3600)
	queues := make([]domain.Queue, 100)
	for i := range queues {
		status := domain.QueueStatusHealthy
		if i%10 == 0 {
			status = domain.QueueStatusStalled
		}
		queues[i] = domain.Queue{
			ID:           fmt.Sprintf("q-%d", i),
			Name:         fmt.Sprintf("queue-%d", i),
			BacklogDepth: i * 50,
			Status:       status,
		}
	}
	snapshot := &Snapshot{Queues: queues}
	ctx := context.Background()

	b.ResetTimer()
	for range b.N {
		_, _ = detector.Detect(ctx, snapshot)
	}
}
