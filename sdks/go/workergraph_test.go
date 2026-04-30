// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package workergraph

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVersion(t *testing.T) {
	if Version == "" {
		t.Error("expected non-empty Version")
	}
}

func TestNewClient_RequiresServerURL(t *testing.T) {
	_, err := NewClient(Config{})
	if err == nil {
		t.Error("expected error for empty ServerURL")
	}
}

func TestNewClient_Defaults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, err := NewClient(Config{ServerURL: server.URL})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()

	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestClient_EmitEvent(t *testing.T) {
	var received int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received++
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, err := NewClient(Config{
		ServerURL:     server.URL,
		WorkspaceID:   "test-ws",
		BatchSize:     10,
		FlushInterval: time.Minute,
	})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	defer client.Close()

	err = client.EmitEvent(context.Background(), Event{
		Type:    "job.enqueued",
		QueueID: "orders",
	})
	if err != nil {
		t.Fatalf("emit event: %v", err)
	}

	if client.BufferLen() != 1 {
		t.Errorf("expected 1 buffered event, got %d", client.BufferLen())
	}

	if err := client.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if client.BufferLen() != 0 {
		t.Errorf("expected 0 buffered events after flush, got %d", client.BufferLen())
	}
	if received != 1 {
		t.Errorf("expected 1 server request, got %d", received)
	}
}

func TestClient_RegisterQueue(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client, _ := NewClient(Config{ServerURL: server.URL, FlushInterval: time.Minute})
	defer client.Close()

	err := client.RegisterQueue(context.Background(), QueueRegistration{
		ID:          "orders",
		Name:        "Orders Queue",
		Technology:  "sidekiq",
		Environment: "production",
	})
	if err != nil {
		t.Fatalf("register queue: %v", err)
	}
	if path != "/v1/sdk/queues" {
		t.Errorf("expected path /v1/sdk/queues, got %s", path)
	}
}

func TestClient_SubscribeRemediation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, _ := NewClient(Config{ServerURL: server.URL, FlushInterval: time.Minute})
	defer client.Close()

	client.SubscribeRemediation("pause_queue", func(action, target string, params map[string]interface{}) error {
		return nil
	})
}

func TestClient_ClosedRejectsEvents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, _ := NewClient(Config{ServerURL: server.URL, FlushInterval: time.Minute})
	client.Close()

	err := client.EmitEvent(context.Background(), Event{Type: "test"})
	if err == nil {
		t.Error("expected error after close")
	}
}

func TestClient_BatchAutoFlush(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, _ := NewClient(Config{
		ServerURL:     server.URL,
		BatchSize:     3,
		FlushInterval: time.Minute,
	})
	defer client.Close()

	for i := 0; i < 3; i++ {
		client.EmitEvent(context.Background(), Event{Type: "job.completed"})
	}

	if requests < 1 {
		t.Error("expected auto-flush at batch size")
	}
}

func TestTypeAliases(t *testing.T) {
	// Verify re-exported types are usable
	_ = Config{}
	_ = Event{}
	_ = QueueRegistration{}
	var _ RemediationCallback = func(string, string, map[string]interface{}) error { return nil }
}
