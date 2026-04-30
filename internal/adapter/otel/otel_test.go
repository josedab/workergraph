// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package oteladapter

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestOTelAdapter_ConvertSpans(t *testing.T) {
	a := New(Config{WorkspaceID: "test"})

	spans := []OTelSpan{
		{
			TraceID: "abc123", SpanID: "span1", Name: "send",
			Kind: "PRODUCER", Status: "ok",
			Attributes: map[string]string{
				"messaging.system":           "kafka",
				"messaging.destination.name": "orders",
			},
		},
		{
			TraceID: "abc123", SpanID: "span2", Name: "process",
			Kind: "CONSUMER", Status: "ok",
			Attributes: map[string]string{
				"messaging.system":           "kafka",
				"messaging.destination.name": "orders",
				"messaging.consumer.group":   "order-processor",
			},
		},
	}

	envelopes := a.convertSpans(spans)
	if len(envelopes) < 3 {
		t.Fatalf("expected at least 3 envelopes (2 queues + 1 worker), got %d", len(envelopes))
	}

	// Verify queue envelope
	var foundQueue, foundWorker bool
	for _, e := range envelopes {
		if e.EntityType == "queue" {
			foundQueue = true
			if e.Source.Technology != domain.TechnologyKafka {
				t.Errorf("expected kafka technology, got %s", e.Source.Technology)
			}
		}
		if e.EntityType == "worker" {
			foundWorker = true
		}
	}
	if !foundQueue {
		t.Error("expected queue envelope")
	}
	if !foundWorker {
		t.Error("expected worker envelope")
	}
}

func TestOTelAdapter_PollDrains(t *testing.T) {
	a := New(Config{WorkspaceID: "test"})
	a.buffer = []domain.Envelope{{EventID: "e1"}}

	envelopes, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envelopes) != 1 {
		t.Errorf("expected 1 envelope, got %d", len(envelopes))
	}

	envelopes, err = a.Poll(context.Background(), time.Time{})
	require.NoError(t, err)
	if len(envelopes) != 0 {
		t.Errorf("expected 0 envelopes after drain, got %d", len(envelopes))
	}
}

func TestOTelAdapter_Health(t *testing.T) {
	a := New(Config{})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Error("expected healthy status")
	}
}
