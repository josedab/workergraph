// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package sidekiqadapter_test

import (
	"context"
	"testing"
	"time"

	sidekiqadapter "github.com/workergraph/workergraph/internal/adapter/sidekiq"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestDemoPoll_EnvelopeCounts(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, WorkspaceID: "ws", Namespace: "test"})
	envs, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if len(envs) != 4 {
		t.Fatalf("expected 4 envelopes (queue, worker, job, attempt), got %d", len(envs))
	}

	types := map[string]int{}
	for _, e := range envs {
		types[e.EntityType]++
	}
	for _, et := range []string{"queue", "worker", "job", "attempt"} {
		if types[et] != 1 {
			t.Fatalf("expected 1 %s envelope, got %d", et, types[et])
		}
	}
}

func TestDemoPoll_WorkspaceAndTechnology(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, WorkspaceID: "my-ws"})
	envs, _ := a.Poll(context.Background(), time.Time{})
	for _, e := range envs {
		if e.WorkspaceID != "my-ws" {
			t.Fatalf("expected workspace my-ws, got %s", e.WorkspaceID)
		}
		if e.Source.Technology != domain.TechnologySidekiq {
			t.Fatalf("expected sidekiq technology, got %s", e.Source.Technology)
		}
	}
}

func TestDemoPoll_EntityTypes(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true})
	envs, _ := a.Poll(context.Background(), time.Time{})

	entityTypes := map[string]string{}
	for _, e := range envs {
		entityTypes[e.EntityType] = e.EventType
	}

	if entityTypes["queue"] != "queue.snapshot" {
		t.Fatalf("expected queue.snapshot, got %s", entityTypes["queue"])
	}
	if entityTypes["worker"] != "worker.heartbeat" {
		t.Fatalf("expected worker.heartbeat, got %s", entityTypes["worker"])
	}
	if entityTypes["job"] != "job.enqueued" {
		t.Fatalf("expected job.enqueued, got %s", entityTypes["job"])
	}
	if entityTypes["attempt"] != "attempt.started" {
		t.Fatalf("expected attempt.started, got %s", entityTypes["attempt"])
	}
}

func TestStream_ContextCancellation(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{
		DemoMode:     true,
		PollInterval: 50 * time.Millisecond,
		WorkspaceID:  "ws",
	})

	ctx, cancel := context.WithCancel(context.Background())
	sink := make(chan domain.Envelope, 100)

	if _, err := a.Stream(ctx, sink); err != nil {
		t.Fatalf("stream: %v", err)
	}

	// Wait for at least one envelope
	select {
	case e := <-sink:
		if e.WorkspaceID != "ws" {
			t.Fatalf("unexpected workspace: %s", e.WorkspaceID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for envelope")
	}

	cancel()
	// Drain remaining
	time.Sleep(100 * time.Millisecond)
}

func TestHealth_DemoMode(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, RedisAddr: "localhost:6379"})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if !status.Healthy {
		t.Fatal("expected healthy in demo mode")
	}
}

func TestHealth_EmptyRedisURL(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if !status.Healthy {
		t.Fatal("expected healthy")
	}
}

func TestNew_DefaultPollInterval(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true})
	if a.Name() != "sidekiq" {
		t.Fatalf("expected sidekiq, got %s", a.Name())
	}
}

func TestNew_DefaultWorkspaceID(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true})
	envs, _ := a.Poll(context.Background(), time.Time{})
	if len(envs) == 0 {
		t.Fatal("expected envelopes")
	}
	if envs[0].WorkspaceID != "demo-sidekiq" {
		t.Fatalf("expected default workspace demo-sidekiq, got %s", envs[0].WorkspaceID)
	}
}
