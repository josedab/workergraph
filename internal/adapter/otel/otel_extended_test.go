// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package oteladapter

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestMapTechnology(t *testing.T) {
	tests := []struct {
		system string
		expect domain.Technology
	}{
		{"kafka", domain.TechnologyKafka},
		{"aws_sqs", domain.TechnologySQS},
		{"sqs", domain.TechnologySQS},
		{"celery", domain.TechnologyCelery},
		{"rabbitmq", domain.TechnologyCelery},
		{"sidekiq", domain.TechnologySidekiq},
		{"redis", domain.TechnologySidekiq},
		{"bullmq", domain.TechnologyBullMQ},
		{"unknown", domain.TechnologyGeneric},
		{"", domain.TechnologyGeneric},
	}
	for _, tt := range tests {
		t.Run(tt.system, func(t *testing.T) {
			t.Parallel()
			got := mapTechnology(tt.system)
			if got != tt.expect {
				t.Fatalf("expected %s, got %s", tt.expect, got)
			}
		})
	}
}

func TestConvertSpans_SingleSpanWithQueueAndJob(t *testing.T) {
	a := New(Config{WorkspaceID: "ws"})
	spans := []OTelSpan{{
		TraceID: "t1", SpanID: "s1", Name: "send", Kind: "PRODUCER", Status: "ok",
		Attributes: map[string]string{
			"messaging.system":           "kafka",
			"messaging.destination.name": "orders",
		},
	}}
	envs := a.convertSpans(spans)
	if len(envs) != 1 {
		t.Fatalf("expected 1 envelope, got %d", len(envs))
	}
	if envs[0].EntityType != "queue" {
		t.Fatalf("expected queue, got %s", envs[0].EntityType)
	}
	if envs[0].Source.Technology != domain.TechnologyKafka {
		t.Fatalf("expected kafka, got %s", envs[0].Source.Technology)
	}
}

func TestConvertSpans_ConsumerSpanCreatesWorker(t *testing.T) {
	a := New(Config{WorkspaceID: "ws"})
	spans := []OTelSpan{{
		TraceID: "t1", SpanID: "s1", Name: "process", Kind: "CONSUMER", Status: "ok",
		Attributes: map[string]string{
			"messaging.system":         "kafka",
			"messaging.destination.name": "orders",
			"messaging.consumer.group": "order-processor",
		},
	}}
	envs := a.convertSpans(spans)
	var hasQueue, hasWorker bool
	for _, e := range envs {
		if e.EntityType == "queue" {
			hasQueue = true
		}
		if e.EntityType == "worker" {
			hasWorker = true
		}
	}
	if !hasQueue || !hasWorker {
		t.Fatalf("expected both queue and worker envelopes, got queue=%v worker=%v", hasQueue, hasWorker)
	}
}

func TestConvertSpans_MissingDestination(t *testing.T) {
	a := New(Config{WorkspaceID: "ws"})
	spans := []OTelSpan{{
		TraceID: "t1", SpanID: "s1",
		Attributes: map[string]string{"messaging.system": "kafka"},
	}}
	envs := a.convertSpans(spans)
	// Should skip queue creation since no destination
	for _, e := range envs {
		if e.EntityType == "queue" {
			t.Fatal("should not create queue without destination")
		}
	}
}

func TestConvertSpans_Empty(t *testing.T) {
	a := New(Config{WorkspaceID: "ws"})
	envs := a.convertSpans(nil)
	if len(envs) != 0 {
		t.Fatalf("expected 0, got %d", len(envs))
	}
}

func TestConvertSpans_FallbackDestination(t *testing.T) {
	a := New(Config{WorkspaceID: "ws"})
	spans := []OTelSpan{{
		TraceID: "t1", SpanID: "s1",
		Attributes: map[string]string{
			"messaging.system":      "sqs",
			"messaging.destination": "my-queue",
		},
	}}
	envs := a.convertSpans(spans)
	if len(envs) == 0 {
		t.Fatal("expected envelope using fallback destination")
	}
}

func TestIngestHandler_ValidJSON(t *testing.T) {
	a := New(Config{WorkspaceID: "ws"})
	handler := a.IngestHandler()

	body := `[{"trace_id":"t1","span_id":"s1","attributes":{"messaging.system":"kafka","messaging.destination.name":"orders"}}]`
	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rec.Code)
	}
	var resp map[string]int
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["accepted"] != 1 {
		t.Fatalf("expected 1 accepted, got %d", resp["accepted"])
	}
}

func TestIngestHandler_InvalidJSON(t *testing.T) {
	a := New(Config{WorkspaceID: "ws"})
	handler := a.IngestHandler()

	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader("{invalid"))
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestHealth_WithSpanCount(t *testing.T) {
	a := New(Config{})
	status, err := a.Health(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Fatal("expected healthy")
	}
	if status.Message == "" {
		t.Fatal("expected message")
	}
}

func TestNew_DefaultWorkspaceID(t *testing.T) {
	a := New(Config{})
	if a.cfg.WorkspaceID != "otel" {
		t.Fatalf("expected otel, got %s", a.cfg.WorkspaceID)
	}
}
