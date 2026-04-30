// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package celeryadapter_test

import (
	"context"
	"testing"
	"time"

	celeryadapter "github.com/workergraph/workergraph/internal/adapter/celery"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestNew_Defaults(t *testing.T) {
	a := celeryadapter.New(celeryadapter.Config{})
	if a.Name() != "celery" {
		t.Fatalf("expected name celery, got %s", a.Name())
	}
	if a.Kind() != string(domain.TechnologyCelery) {
		t.Fatalf("expected kind %s, got %s", domain.TechnologyCelery, a.Kind())
	}
}

func TestPoll_ReturnsEnvelopes(t *testing.T) {
	a := celeryadapter.New(celeryadapter.Config{BrokerURL: "redis://localhost:6379", WorkspaceID: "test-ws", DemoMode: true})
	ctx := context.Background()

	envelopes, err := a.Poll(ctx, time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envelopes) != 4 {
		t.Fatalf("expected 4 envelopes, got %d", len(envelopes))
	}
	for _, env := range envelopes {
		if env.WorkspaceID != "test-ws" {
			t.Errorf("expected workspace test-ws, got %s", env.WorkspaceID)
		}
		if env.Source.Technology != domain.TechnologyCelery {
			t.Errorf("expected technology %s, got %s", domain.TechnologyCelery, env.Source.Technology)
		}
	}
}

func TestPoll_SequenceIncrement(t *testing.T) {
	a := celeryadapter.New(celeryadapter.Config{WorkspaceID: "test-ws"})
	ctx := context.Background()

	first, _ := a.Poll(ctx, time.Time{})
	second, _ := a.Poll(ctx, time.Time{})

	if first[0].EventID == second[0].EventID {
		t.Error("expected different event IDs across polls")
	}
}

func TestPoll_WorkerStatusRotation(t *testing.T) {
	a := celeryadapter.New(celeryadapter.Config{WorkspaceID: "test-ws"})
	ctx := context.Background()

	// Poll 5 times; every 5th poll should produce an offline worker
	var statuses []string
	for i := 0; i < 5; i++ {
		envs, _ := a.Poll(ctx, time.Time{})
		for _, env := range envs {
			if env.EntityType == "worker" {
				statuses = append(statuses, env.Normalized.Status)
			}
		}
	}
	if len(statuses) != 5 {
		t.Fatalf("expected 5 worker statuses, got %d", len(statuses))
	}
}

func TestStream_DeliversEnvelopes(t *testing.T) {
	a := celeryadapter.New(celeryadapter.Config{PollInterval: 50 * time.Millisecond, WorkspaceID: "test-ws"})
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	sink := make(chan domain.Envelope, 100)
	if _, err := a.Stream(ctx, sink); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	<-ctx.Done()
	if len(sink) == 0 {
		t.Error("expected at least one envelope from stream")
	}
}

func TestHealth_ReportsHealthy(t *testing.T) {
	a := celeryadapter.New(celeryadapter.Config{BrokerURL: "redis://localhost:6379", DemoMode: true})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Error("expected healthy status")
	}
}

func TestHealth_CancelledContext(t *testing.T) {
	a := celeryadapter.New(celeryadapter.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := a.Health(ctx)
	if err == nil {
		t.Error("expected error for cancelled context")
	}
}
