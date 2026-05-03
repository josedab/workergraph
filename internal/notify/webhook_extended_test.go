// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestWebhookSubscriber_HTTPTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timeout test in -short mode")
	}
	t.Parallel()

	// Sleep just long enough to exceed the 50ms client timeout.
	// Avoid large sleeps (e.g. 2s) which make tests slow and flaky under CI load.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sub := NewWebhookSubscriber(WebhookConfig{
		URL:     srv.URL,
		Timeout: 50 * time.Millisecond,
	})
	sub.client = &http.Client{
		Timeout:   50 * time.Millisecond,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	sub.skipIPCheck = true

	ch := make(chan domain.Envelope, 1)
	ch <- domain.Envelope{
		EventID: "evt-timeout", EntityType: "incident", EntityID: "inc-1",
		EventType: "incident.created", OccurredAt: time.Now().UTC(),
	}
	close(ch)

	// Run should not return error (it logs errors internally)
	if err := sub.Run(context.Background(), ch); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWebhookSubscriber_NonIncidentEventsSkipped(t *testing.T) {
	t.Parallel()
	callCount := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sub := NewWebhookSubscriber(WebhookConfig{URL: srv.URL})
	sub.client = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	sub.skipIPCheck = true

	ch := make(chan domain.Envelope, 3)
	ch <- domain.Envelope{EventID: "1", EntityType: "queue", EventType: "queue.snapshot"}
	ch <- domain.Envelope{EventID: "2", EntityType: "worker", EventType: "worker.heartbeat"}
	ch <- domain.Envelope{EventID: "3", EntityType: "job", EventType: "job.completed"}
	close(ch)

	_ = sub.Run(context.Background(), ch)
	if callCount != 0 {
		t.Fatalf("expected 0 webhook calls for non-incident events, got %d", callCount)
	}
}

func TestWebhookSubscriber_ServerError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	sub := NewWebhookSubscriber(WebhookConfig{URL: srv.URL})
	sub.client = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	sub.skipIPCheck = true

	ch := make(chan domain.Envelope, 1)
	ch <- domain.Envelope{
		EventID: "evt-err", EntityType: "incident", EntityID: "inc-1",
		EventType: "incident.created", OccurredAt: time.Now().UTC(),
	}
	close(ch)

	// Should not crash; error is logged internally
	_ = sub.Run(context.Background(), ch)
}

func TestWebhookSubscriber_CustomHeaders(t *testing.T) {
	t.Parallel()
	var gotAuthHeader string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader = r.Header.Get("X-Custom-Auth")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sub := NewWebhookSubscriber(WebhookConfig{
		URL: srv.URL,
		Headers: map[string]string{
			"X-Custom-Auth": "Bearer my-token",
		},
	})
	sub.client = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	sub.skipIPCheck = true

	ch := make(chan domain.Envelope, 1)
	ch <- domain.Envelope{
		EventID: "evt-h", EntityType: "incident", EntityID: "inc-1",
		EventType: "incident.created", OccurredAt: time.Now().UTC(),
	}
	close(ch)

	_ = sub.Run(context.Background(), ch)
	if gotAuthHeader != "Bearer my-token" {
		t.Fatalf("expected custom auth header, got %q", gotAuthHeader)
	}
}

func TestWebhookPayload_ValidJSON(t *testing.T) {
	t.Parallel()
	var gotBody []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		gotBody = buf[:n]
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sub := NewWebhookSubscriber(WebhookConfig{URL: srv.URL})
	sub.client = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	sub.skipIPCheck = true

	now := time.Now().UTC()
	ch := make(chan domain.Envelope, 1)
	ch <- domain.Envelope{
		EventID: "evt-json", EntityType: "incident", EntityID: "inc-42",
		EventType: "incident.created", OccurredAt: now, WorkspaceID: "ws-1",
	}
	close(ch)

	_ = sub.Run(context.Background(), ch)

	var payload WebhookPayload
	if err := json.Unmarshal(gotBody, &payload); err != nil {
		t.Fatalf("payload should be valid JSON: %v", err)
	}
	if payload.EventType != "incident.created" {
		t.Fatalf("expected event_type incident.created, got %s", payload.EventType)
	}
	if payload.Incident.ID != "inc-42" {
		t.Fatalf("expected incident ID inc-42, got %s", payload.Incident.ID)
	}
}

func TestWebhookSubscriber_ContextCancellation(t *testing.T) {
	t.Parallel()
	sub := NewWebhookSubscriber(WebhookConfig{URL: "https://example.com"})
	sub.skipIPCheck = true

	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan domain.Envelope)

	done := make(chan error, 1)
	go func() {
		done <- sub.Run(ctx, ch)
	}()

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run should exit on context cancellation")
	}
}

func TestValidateWebhookURLScheme_SSRFURLVariants(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"https allowed", "https://api.example.com/webhook", false},
		{"http rejected", "http://api.example.com/webhook", true},
		{"ftp rejected", "ftp://files.example.com", true},
		{"file rejected", "file:///etc/passwd", true},
		{"gopher rejected", "gopher://evil.com", true},
		{"empty scheme rejected", "example.com/webhook", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateWebhookURLScheme(tt.url)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateWebhookURLScheme(%q) error=%v, wantErr=%v", tt.url, err, tt.wantErr)
			}
		})
	}
}

func TestValidateWebhookDestinationIP_SSRFProtection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		url  string
	}{
		{"loopback 127.0.0.1", "https://127.0.0.1/webhook"},
		{"localhost", "https://localhost/webhook"},
		{"private 10.x", "https://10.0.0.1/webhook"},
		{"private 172.16.x", "https://172.16.0.1/webhook"},
		{"private 192.168.x", "https://192.168.1.1/webhook"},
		{"link-local metadata", "https://169.254.169.254/latest/meta-data"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateWebhookDestinationIP(tt.url)
			if err == nil {
				t.Fatalf("expected SSRF protection to block %s", tt.url)
			}
			if !strings.Contains(err.Error(), "disallowed") && !strings.Contains(err.Error(), "resolution failed") {
				t.Fatalf("error should describe SSRF block, got: %v", err)
			}
		})
	}
}

func TestNewWebhookSubscriber_DefaultTimeout(t *testing.T) {
	t.Parallel()
	sub := NewWebhookSubscriber(WebhookConfig{URL: "https://example.com"})
	if sub.client.Timeout != 10*time.Second {
		t.Fatalf("expected default timeout 10s, got %v", sub.client.Timeout)
	}
}

func TestNewWebhookSubscriber_CustomTimeout(t *testing.T) {
	t.Parallel()
	sub := NewWebhookSubscriber(WebhookConfig{URL: "https://example.com", Timeout: 30 * time.Second})
	if sub.client.Timeout != 30*time.Second {
		t.Fatalf("expected timeout 30s, got %v", sub.client.Timeout)
	}
}
