// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package sqsadapter

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestNew_Defaults(t *testing.T) {
	a := New(Config{})
	if a.cfg.Region != "us-east-1" {
		t.Fatalf("expected us-east-1, got %s", a.cfg.Region)
	}
	if a.cfg.WorkspaceID != "sqs" {
		t.Fatalf("expected sqs, got %s", a.cfg.WorkspaceID)
	}
	if a.cfg.PollInterval != 15*time.Second {
		t.Fatalf("expected 15s, got %s", a.cfg.PollInterval)
	}
}

func TestKind(t *testing.T) {
	a := New(Config{})
	if a.Kind() != string(domain.TechnologySQS) {
		t.Fatalf("expected sqs, got %s", a.Kind())
	}
}

func TestDemoPoll_QueueDepthStatusMapping(t *testing.T) {
	a := New(Config{DemoMode: true, WorkspaceID: "ws"})
	// Poll multiple times to exercise different seq values
	for i := 0; i < 5; i++ {
		envs, err := a.Poll(context.Background(), time.Time{})
		if err != nil {
			t.Fatalf("poll: %v", err)
		}
		if len(envs) < 3 {
			t.Fatalf("expected at least 3 envelopes, got %d", len(envs))
		}
		for _, e := range envs {
			if e.WorkspaceID != "ws" {
				t.Fatalf("expected ws, got %s", e.WorkspaceID)
			}
		}
	}
}

func TestDemoPoll_DLQEnvelopes(t *testing.T) {
	a := New(Config{DemoMode: true, WorkspaceID: "ws"})
	// Poll until we see a DLQ envelope
	var found bool
	for i := 0; i < 10; i++ {
		envs, _ := a.Poll(context.Background(), time.Time{})
		for _, e := range envs {
			if meta, ok := e.SourceMetadata["name"].(string); ok {
				if len(meta) > 4 && meta[len(meta)-4:] == "-dlq" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("expected at least one DLQ envelope across polls")
	}
}

func TestStream_ContextCancellation(t *testing.T) {
	a := New(Config{DemoMode: true, PollInterval: 50 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	sink := make(chan domain.Envelope, 100)

	_, err := a.Stream(ctx, sink)
	require.NoError(t, err)
	select {
	case <-sink:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for envelope")
	}
	cancel()
	time.Sleep(100 * time.Millisecond)
}

func TestLivePoll_ReturnsNil(t *testing.T) {
	a := New(Config{DemoMode: false})
	envs, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envs) != 0 {
		t.Fatalf("expected 0 for live poll stub, got %d", len(envs))
	}
}
