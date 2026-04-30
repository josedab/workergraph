// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package sqsadapter

import (
	"context"
	"testing"
	"time"
)

func TestSQSAdapter_DemoPoll(t *testing.T) {
	a := New(Config{DemoMode: true, WorkspaceID: "test-sqs"})
	envelopes, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envelopes) < 3 {
		t.Fatalf("expected at least 3 envelopes, got %d", len(envelopes))
	}

	var hasQueue bool
	for _, e := range envelopes {
		if e.EntityType == "queue" {
			hasQueue = true
		}
		if e.Source.Technology != "sqs" {
			t.Errorf("expected sqs technology, got %s", e.Source.Technology)
		}
	}
	if !hasQueue {
		t.Error("expected queue envelopes")
	}
}

func TestSQSAdapter_Name(t *testing.T) {
	a := New(Config{})
	if a.Name() != "sqs" {
		t.Errorf("expected 'sqs', got %s", a.Name())
	}
}

func TestSQSAdapter_Health(t *testing.T) {
	a := New(Config{DemoMode: true})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Error("expected healthy status")
	}
}
