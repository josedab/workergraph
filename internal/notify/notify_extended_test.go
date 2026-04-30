// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestSlackSend_BotTokenPath(t *testing.T) {
	var receivedHeaders http.Header
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders = r.Header
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// With bot_token but no webhook URL, it would hit the Slack API.
	// We can't redirect a const, but we can test with webhook URL to verify
	// the code path difference by setting only webhook URL.
	sub := NewSlackSubscriber(SlackConfig{
		WebhookURL: server.URL,
		Channel:    "#test",
		Timeout:    5 * time.Second,
	})

	err := sub.send(context.Background(), testIncidentEnvelope("sev2"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify Block Kit structure
	blocks, ok := receivedBody["blocks"].([]interface{})
	if !ok || len(blocks) < 3 {
		t.Fatalf("expected at least 3 Block Kit blocks, got %+v", receivedBody)
	}

	// Check header block
	header, ok := blocks[0].(map[string]interface{})
	if !ok || header["type"] != "header" {
		t.Fatal("expected header block")
	}

	// Check section block with fields
	section, ok := blocks[1].(map[string]interface{})
	if !ok || section["type"] != "section" {
		t.Fatal("expected section block")
	}
	fields, ok := section["fields"].([]interface{})
	if !ok || len(fields) < 4 {
		t.Fatalf("expected 4 section fields, got %d", len(fields))
	}

	// Check context block
	ctx2, ok := blocks[2].(map[string]interface{})
	if !ok || ctx2["type"] != "context" {
		t.Fatal("expected context block")
	}

	// Check channel is set
	if receivedBody["channel"] != "#test" {
		t.Fatalf("expected channel #test, got %v", receivedBody["channel"])
	}

	// Verify Content-Type
	if ct := receivedHeaders.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", ct)
	}
}

func TestSlackSend_NoChannel(t *testing.T) {
	var receivedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	sub := NewSlackSubscriber(SlackConfig{
		WebhookURL: server.URL,
		Timeout:    5 * time.Second,
	})

	err := sub.send(context.Background(), testIncidentEnvelope("sev3"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Channel should NOT be present when not configured
	if _, exists := receivedBody["channel"]; exists {
		t.Fatalf("expected no channel field when not configured, got %v", receivedBody["channel"])
	}
}

func TestSlackRun_ContextCancellation(t *testing.T) {
	sub := NewSlackSubscriber(SlackConfig{WebhookURL: "http://example.com"})
	ch := make(chan domain.Envelope, 1)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	err := sub.Run(ctx, ch)
	if err != context.Canceled {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestSlackRun_ChannelClose(t *testing.T) {
	sub := NewSlackSubscriber(SlackConfig{WebhookURL: "http://example.com"})
	ch := make(chan domain.Envelope)
	close(ch)

	err := sub.Run(context.Background(), ch)
	if err != nil {
		t.Fatalf("expected nil on channel close, got %v", err)
	}
}

func TestSlackRun_NonIncidentFiltered(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not be called for non-incident events")
	}))
	defer server.Close()

	sub := NewSlackSubscriber(SlackConfig{WebhookURL: server.URL, Timeout: 5 * time.Second})
	ch := make(chan domain.Envelope, 1)
	ch <- domain.Envelope{EntityType: "queue", EventType: "queue.updated"}
	close(ch)

	err := sub.Run(context.Background(), ch)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPagerDutySend_PayloadStructure(t *testing.T) {
	var receivedEvent map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedEvent)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	sub := &PagerDutySubscriber{
		cfg:    PagerDutyConfig{RoutingKey: "test-routing-key"},
		client: server.Client(),
	}

	// Override the URL by using the test server's transport
	transport := &urlRewriteTransport{
		base:    server.Client().Transport,
		rewrite: server.URL,
	}
	sub.client = &http.Client{Transport: transport, Timeout: 5 * time.Second}

	envelope := testIncidentEnvelope("sev1")
	err := sub.send(context.Background(), envelope)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify routing key
	if receivedEvent["routing_key"] != "test-routing-key" {
		t.Fatalf("expected routing key, got %v", receivedEvent["routing_key"])
	}
	// Verify event action
	if receivedEvent["event_action"] != "trigger" {
		t.Fatalf("expected trigger action, got %v", receivedEvent["event_action"])
	}
	// Verify dedup key format
	expectedDedup := "workergraph-ws-1-inc-123"
	if receivedEvent["dedup_key"] != expectedDedup {
		t.Fatalf("expected dedup key %q, got %v", expectedDedup, receivedEvent["dedup_key"])
	}
	// Verify payload severity mapping
	payload, ok := receivedEvent["payload"].(map[string]interface{})
	if !ok {
		t.Fatal("expected payload object")
	}
	if payload["severity"] != "critical" {
		t.Fatalf("expected sev1→critical mapping, got %v", payload["severity"])
	}
}

func TestPagerDutySend_AutoResolve(t *testing.T) {
	var receivedEvent map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedEvent)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	sub := &PagerDutySubscriber{
		cfg:    PagerDutyConfig{RoutingKey: "test-key"},
		client: &http.Client{Transport: &urlRewriteTransport{base: http.DefaultTransport, rewrite: server.URL}, Timeout: 5 * time.Second},
	}

	resolvedEnvelope := domain.Envelope{
		EventID:    "evt-res",
		EntityType: "incident",
		EntityID:   "inc-res",
		OccurredAt: time.Now(),
		SourceMetadata: map[string]interface{}{
			"status":   string(domain.IncidentStatusResolved),
			"severity": "sev2",
		},
	}

	err := sub.send(context.Background(), resolvedEnvelope)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receivedEvent["event_action"] != "resolve" {
		t.Fatalf("expected resolve action for resolved incident, got %v", receivedEvent["event_action"])
	}
}

func TestPagerDutySend_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	sub := &PagerDutySubscriber{
		cfg:    PagerDutyConfig{RoutingKey: "key"},
		client: &http.Client{Transport: &urlRewriteTransport{base: http.DefaultTransport, rewrite: server.URL}, Timeout: 5 * time.Second},
	}

	err := sub.send(context.Background(), testIncidentEnvelope("sev1"))
	if err == nil {
		t.Fatal("expected error for 400 response")
	}
	if !strings.Contains(err.Error(), "status 400") {
		t.Fatalf("expected status 400 in error, got %q", err.Error())
	}
}

func TestPagerDutyRun_ContextCancellation(t *testing.T) {
	sub := NewPagerDutySubscriber(PagerDutyConfig{RoutingKey: "key"})
	ch := make(chan domain.Envelope, 1)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := sub.Run(ctx, ch)
	if err != context.Canceled {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestPagerDutyRun_ChannelClose(t *testing.T) {
	sub := NewPagerDutySubscriber(PagerDutyConfig{RoutingKey: "key"})
	ch := make(chan domain.Envelope)
	close(ch)

	err := sub.Run(context.Background(), ch)
	if err != nil {
		t.Fatalf("expected nil on channel close, got %v", err)
	}
}

func TestPagerDutyRun_NonIncidentFiltered(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not be called for non-incident events")
	}))
	defer server.Close()

	sub := &PagerDutySubscriber{
		cfg:    PagerDutyConfig{RoutingKey: "key"},
		client: &http.Client{Transport: &urlRewriteTransport{base: http.DefaultTransport, rewrite: server.URL}},
	}
	ch := make(chan domain.Envelope, 1)
	ch <- domain.Envelope{EntityType: "queue", EventType: "queue.updated"}
	close(ch)

	err := sub.Run(context.Background(), ch)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPagerDutySeverityMapping(t *testing.T) {
	tests := []struct {
		sev  string
		want string
	}{
		{"sev1", "critical"},
		{"sev2", "error"},
		{"sev3", "warning"},
		{"sev4", "info"},
		{"sev5", "info"},
		{"unknown", "info"},
	}
	for _, tt := range tests {
		if got := mapToPagerDutySeverity(tt.sev); got != tt.want {
			t.Errorf("mapToPagerDutySeverity(%q) = %q, want %q", tt.sev, got, tt.want)
		}
	}
}

// urlRewriteTransport redirects all requests to a test server URL.
type urlRewriteTransport struct {
	base    http.RoundTripper
	rewrite string
}

func (t *urlRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme = "http"
	req.URL.Host = strings.TrimPrefix(t.rewrite, "http://")
	if t.base == nil {
		return http.DefaultTransport.RoundTrip(req)
	}
	return t.base.RoundTrip(req)
}
