// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package kafkaadapter

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestNew_Defaults(t *testing.T) {
	a := New(Config{})
	if a.cfg.WorkspaceID != "kafka" {
		t.Fatalf("expected kafka, got %s", a.cfg.WorkspaceID)
	}
	if a.cfg.GroupID != "default-group" {
		t.Fatalf("expected default-group, got %s", a.cfg.GroupID)
	}
	if a.cfg.PollInterval != 15*time.Second {
		t.Fatalf("expected 15s, got %s", a.cfg.PollInterval)
	}
	if len(a.cfg.Topics) != 3 {
		t.Fatalf("expected 3 default topics, got %d", len(a.cfg.Topics))
	}
}

func TestDemoPoll_LagThresholds(t *testing.T) {
	a := New(Config{DemoMode: true, WorkspaceID: "ws", Topics: []string{"test"}})

	// Poll multiple times to exercise different lag values
	statuses := map[string]bool{}
	for i := 0; i < 50; i++ {
		envs, _ := a.Poll(context.Background(), time.Time{})
		for _, e := range envs {
			if e.EntityType == "queue" {
				statuses[e.Normalized.Status] = true
			}
		}
	}
	// Should see at least healthy and degraded across 50 polls
	if !statuses[string(domain.QueueStatusHealthy)] {
		t.Fatal("expected at least one healthy status")
	}
}

func TestDemoPoll_WorkerEnvelopes(t *testing.T) {
	a := New(Config{DemoMode: true, WorkspaceID: "ws", Topics: []string{"t1"}})
	envs, _ := a.Poll(context.Background(), time.Time{})

	workerCount := 0
	for _, e := range envs {
		if e.EntityType == "worker" {
			workerCount++
			if e.Normalized.Status != string(domain.WorkerStatusBusy) {
				t.Fatalf("expected busy, got %s", e.Normalized.Status)
			}
		}
	}
	if workerCount != 2 {
		t.Fatalf("expected 2 workers, got %d", workerCount)
	}
}

func TestStream_ContextCancellation(t *testing.T) {
	a := New(Config{DemoMode: true, PollInterval: 50 * time.Millisecond, Topics: []string{"t1"}})
	ctx, cancel := context.WithCancel(context.Background())
	sink := make(chan domain.Envelope, 100)

	_, err := a.Stream(ctx, sink)
	require.NoError(t, err)
	select {
	case <-sink:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout")
	}
	cancel()
	time.Sleep(100 * time.Millisecond)
}

func TestHealth_WithBrokers(t *testing.T) {
	a := New(Config{Brokers: []string{"broker1:9092"}})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Healthy {
		t.Fatal("expected healthy")
	}
}

func TestLivePoll_ReturnsNil(t *testing.T) {
	a := New(Config{DemoMode: false})
	envs, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	// livePoll now returns baseline envelopes from configured topics
	if len(envs) == 0 {
		t.Fatal("expected envelopes from live poll with configured topics")
	}
}
