// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestWebhookSubscriber(t *testing.T) {
	var received WebhookPayload
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Error("expected application/json content type")
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("failed to decode webhook payload: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	sub := NewWebhookSubscriber(WebhookConfig{
		URL:     server.URL,
		Timeout: 5 * time.Second,
	})
	// Use the test server's TLS client to trust its self-signed cert
	sub.client = &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	sub.skipIPCheck = true // loopback is expected in tests

	ch := make(chan domain.Envelope, 2)
	ch <- domain.Envelope{
		EventID:    "evt-1",
		EntityType: "incident",
		EntityID:   "inc-1",
		EventType:  "incident.created",
		OccurredAt: time.Now().UTC(),
	}
	// Non-incident event should be skipped
	ch <- domain.Envelope{
		EventID:    "evt-2",
		EntityType: "queue",
		EntityID:   "q-1",
		EventType:  "queue.snapshot",
	}
	close(ch)

	ctx := context.Background()
	if err := sub.Run(ctx, ch); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if received.EventType != "incident.created" {
		t.Fatalf("expected event_type incident.created, got %s", received.EventType)
	}
	if received.Incident.ID != "inc-1" {
		t.Fatalf("expected incident ID inc-1, got %s", received.Incident.ID)
	}
}

func TestWebhookSubscriber_MissingURL(t *testing.T) {
	sub := NewWebhookSubscriber(WebhookConfig{})
	ch := make(chan domain.Envelope)
	close(ch)

	err := sub.Run(context.Background(), ch)
	if err == nil {
		t.Fatal("expected error for missing URL")
	}
}

func TestValidateWebhookURLScheme_HTTPSAllowed(t *testing.T) {
	if err := validateWebhookURLScheme("https://example.com/webhook"); err != nil {
		t.Errorf("HTTPS should be allowed, got error: %v", err)
	}
}

func TestValidateWebhookURLScheme_HTTPRejected(t *testing.T) {
	if err := validateWebhookURLScheme("http://example.com/webhook"); err == nil {
		t.Error("HTTP should be rejected")
	}
}

func TestValidateWebhookURLScheme_FTPRejected(t *testing.T) {
	if err := validateWebhookURLScheme("ftp://example.com/file"); err == nil {
		t.Error("FTP should be rejected")
	}
}

func TestValidateWebhookURLScheme_InvalidURL(t *testing.T) {
	if err := validateWebhookURLScheme("://invalid"); err == nil {
		t.Error("invalid URL should be rejected")
	}
}

func TestValidateWebhookURLScheme_EmptyScheme(t *testing.T) {
	if err := validateWebhookURLScheme("example.com/webhook"); err == nil {
		t.Error("URL without scheme should be rejected")
	}
}

func TestValidateWebhookDestinationIP_LoopbackRejected(t *testing.T) {
	err := validateWebhookDestinationIP("https://127.0.0.1/webhook")
	if err == nil {
		t.Error("loopback IP should be rejected")
	}
}

func TestValidateWebhookDestinationIP_LocalhostRejected(t *testing.T) {
	err := validateWebhookDestinationIP("https://localhost/webhook")
	if err == nil {
		t.Error("localhost should be rejected")
	}
}

func TestValidateWebhookDestinationIP_PrivateRejected(t *testing.T) {
	for _, addr := range []string{"https://10.0.0.1/webhook", "https://192.168.1.1/webhook", "https://172.16.0.1/webhook"} {
		err := validateWebhookDestinationIP(addr)
		if err == nil {
			t.Errorf("private IP %s should be rejected", addr)
		}
	}
}

func TestValidateWebhookDestinationIP_LinkLocalRejected(t *testing.T) {
	err := validateWebhookDestinationIP("https://169.254.169.254/latest/meta-data")
	if err == nil {
		t.Error("link-local IP (AWS metadata) should be rejected")
	}
}

func TestValidateWebhookDestinationIP_UnresolvableRejected(t *testing.T) {
	err := validateWebhookDestinationIP("https://this-does-not-exist-abc123xyz.invalid/webhook")
	if err == nil {
		t.Error("unresolvable host should be rejected")
	}
}

func TestWebhookSubscriber_HTTPSchemeRejected(t *testing.T) {
	sub := NewWebhookSubscriber(WebhookConfig{URL: "http://example.com/webhook"})
	ch := make(chan domain.Envelope)
	close(ch)

	err := sub.Run(context.Background(), ch)
	if err == nil {
		t.Fatal("expected error for HTTP scheme")
	}
}
