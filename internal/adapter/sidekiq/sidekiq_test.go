// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package sidekiqadapter_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	sidekiqadapter "github.com/workergraph/workergraph/internal/adapter/sidekiq"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestSidekiqAdapterPollHealthAndIdentity(t *testing.T) {
	adapter := sidekiqadapter.New(sidekiqadapter.Config{
		RedisAddr:   "localhost:6379",
		Namespace:   "payments",
		WorkspaceID: "ws-sidekiq",
		DemoMode:    true,
	})

	if got := adapter.Name(); got != "sidekiq" {
		t.Fatalf("unexpected adapter name: %s", got)
	}
	if got := adapter.Kind(); got != string(domain.TechnologySidekiq) {
		t.Fatalf("unexpected adapter kind: %s", got)
	}

	events, err := adapter.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if len(events) != 4 {
		t.Fatalf("expected 4 envelopes, got %d", len(events))
	}

	seen := map[string]bool{}
	for _, event := range events {
		seen[event.EntityType] = true
		if event.WorkspaceID != "ws-sidekiq" {
			t.Fatalf("unexpected workspace id in envelope: %+v", event)
		}
		if event.Source.Technology != domain.TechnologySidekiq {
			t.Fatalf("unexpected technology in envelope: %+v", event)
		}
	}

	for _, entityType := range []string{"queue", "job", "attempt", "worker"} {
		if !seen[entityType] {
			t.Fatalf("expected envelope for %s", entityType)
		}
	}

	health, err := adapter.Health(context.Background())
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if !health.Healthy {
		t.Fatalf("expected healthy status, got %+v", health)
	}
	if health.Message == "" || health.LastCheckAt.IsZero() {
		t.Fatalf("unexpected health payload: %+v", health)
	}
}

func TestDemoPoll_TableDriven(t *testing.T) {
	tests := []struct {
		name        string
		cfg         sidekiqadapter.Config
		wantCount   int
		wantWSID    string
		wantNS      string
	}{
		{
			name:      "default namespace",
			cfg:       sidekiqadapter.Config{DemoMode: true},
			wantCount: 4,
			wantWSID:  "demo-sidekiq",
			wantNS:    "default",
		},
		{
			name:      "custom namespace and workspace",
			cfg:       sidekiqadapter.Config{DemoMode: true, Namespace: "billing", WorkspaceID: "ws-billing"},
			wantCount: 4,
			wantWSID:  "ws-billing",
			wantNS:    "billing",
		},
		{
			name:      "custom poll interval",
			cfg:       sidekiqadapter.Config{DemoMode: true, PollInterval: 1 * time.Second},
			wantCount: 4,
			wantWSID:  "demo-sidekiq",
			wantNS:    "default",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := sidekiqadapter.New(tt.cfg)
			events, err := a.Poll(context.Background(), time.Time{})
			if err != nil {
				t.Fatalf("poll: %v", err)
			}
			if len(events) != tt.wantCount {
				t.Fatalf("expected %d envelopes, got %d", tt.wantCount, len(events))
			}
			for _, e := range events {
				if e.WorkspaceID != tt.wantWSID {
					t.Errorf("expected workspace %q, got %q", tt.wantWSID, e.WorkspaceID)
				}
				if !strings.Contains(e.EntityID, tt.wantNS) {
					t.Errorf("expected namespace %q in entity ID %q", tt.wantNS, e.EntityID)
				}
			}
		})
	}
}

func TestDemoPoll_SequentialCalls(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, WorkspaceID: "ws-seq"})

	// Poll multiple times to verify sequence increments produce unique IDs
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		events, err := a.Poll(context.Background(), time.Time{})
		if err != nil {
			t.Fatalf("poll %d: %v", i, err)
		}
		for _, e := range events {
			if seen[e.EventID] {
				t.Fatalf("duplicate event ID: %s", e.EventID)
			}
			seen[e.EventID] = true
		}
	}
	if len(seen) != 12 {
		t.Fatalf("expected 12 unique events, got %d", len(seen))
	}
}

func TestDemoPoll_StalledStatusEvery4th(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, WorkspaceID: "ws-status"})

	// Polls 1-3 should be degraded, poll 4 should be stalled
	for i := 1; i <= 4; i++ {
		events, err := a.Poll(context.Background(), time.Time{})
		if err != nil {
			t.Fatalf("poll %d: %v", i, err)
		}
		queueEvent := events[0]
		status := queueEvent.Normalized.Status
		if i == 4 {
			if status != string(domain.QueueStatusStalled) {
				t.Fatalf("poll %d: expected stalled, got %s", i, status)
			}
		} else {
			if status != string(domain.QueueStatusDegraded) {
				t.Fatalf("poll %d: expected degraded, got %s", i, status)
			}
		}
	}
}

func TestDemoPoll_EnvelopeFields(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, WorkspaceID: "ws-fields", Namespace: "test-ns"})
	events, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}

	tests := []struct {
		name       string
		event      domain.Envelope
		wantEntity string
		wantType   string
	}{
		{"queue", events[0], "queue", "queue.snapshot"},
		{"worker", events[1], "worker", "worker.heartbeat"},
		{"job", events[2], "job", "job.enqueued"},
		{"attempt", events[3], "attempt", "attempt.started"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.event.EntityType != tt.wantEntity {
				t.Errorf("entity type: want %q, got %q", tt.wantEntity, tt.event.EntityType)
			}
			if tt.event.EventType != tt.wantType {
				t.Errorf("event type: want %q, got %q", tt.wantType, tt.event.EventType)
			}
			if tt.event.Source.Technology != domain.TechnologySidekiq {
				t.Errorf("technology: want sidekiq, got %s", tt.event.Source.Technology)
			}
			if tt.event.Source.AdapterVersion != "demo" {
				t.Errorf("adapter version: want demo, got %s", tt.event.Source.AdapterVersion)
			}
			if tt.event.OccurredAt.IsZero() {
				t.Error("occurred_at should not be zero")
			}
		})
	}
}

func TestStream(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, PollInterval: 50 * time.Millisecond})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	sink := make(chan domain.Envelope, 100)
	done, err := a.Stream(ctx, sink)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	// Wait for the stream goroutine to finish (ensures no concurrent writes to sink)
	<-done

	count := len(sink)
	if count < 4 {
		t.Fatalf("expected at least 4 streamed events, got %d", count)
	}
}

func TestHealth_TableDriven(t *testing.T) {
	tests := []struct {
		name        string
		cfg         sidekiqadapter.Config
		wantHealthy bool
		wantMsgPart string
	}{
		{
			name:        "demo mode healthy",
			cfg:         sidekiqadapter.Config{DemoMode: true, RedisAddr: "localhost:6379"},
			wantHealthy: true,
			wantMsgPart: "demo adapter",
		},
		{
			name:        "demo mode empty addr",
			cfg:         sidekiqadapter.Config{DemoMode: true},
			wantHealthy: true,
			wantMsgPart: "demo adapter",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := sidekiqadapter.New(tt.cfg)
			health, err := a.Health(context.Background())
			if err != nil {
				t.Fatalf("health: %v", err)
			}
			if health.Healthy != tt.wantHealthy {
				t.Errorf("healthy: want %v, got %v", tt.wantHealthy, health.Healthy)
			}
			if !strings.Contains(health.Message, tt.wantMsgPart) {
				t.Errorf("message %q should contain %q", health.Message, tt.wantMsgPart)
			}
			if health.LastCheckAt.IsZero() {
				t.Error("last_check_at should not be zero")
			}
		})
	}
}

func TestHealth_CancelledContext(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := a.Health(ctx)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestNew_Defaults(t *testing.T) {
	// With no RedisAddr and DemoMode false, a redis client is still created.
	// Use DemoMode to test default namespace/workspace assignment.
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true})
	if a.Name() != "sidekiq" {
		t.Fatalf("unexpected name: %s", a.Name())
	}
	if a.Kind() != string(domain.TechnologySidekiq) {
		t.Fatalf("unexpected kind: %s", a.Kind())
	}
	events, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll with defaults: %v", err)
	}
	if len(events) != 4 {
		t.Fatalf("expected 4 events, got %d", len(events))
	}
	// Verify defaults were applied
	if events[0].WorkspaceID != "demo-sidekiq" {
		t.Fatalf("expected default workspace, got %s", events[0].WorkspaceID)
	}
}

func TestNew_ConfigDefaults(t *testing.T) {
	tests := []struct {
		name       string
		cfg        sidekiqadapter.Config
		wantNS     string
		wantWSID   string
	}{
		{
			name:     "empty config gets defaults",
			cfg:      sidekiqadapter.Config{DemoMode: true},
			wantNS:   "default",
			wantWSID: "demo-sidekiq",
		},
		{
			name:     "custom namespace preserved",
			cfg:      sidekiqadapter.Config{DemoMode: true, Namespace: "billing"},
			wantNS:   "billing",
			wantWSID: "demo-sidekiq",
		},
		{
			name:     "custom workspace preserved",
			cfg:      sidekiqadapter.Config{DemoMode: true, WorkspaceID: "ws-custom"},
			wantNS:   "default",
			wantWSID: "ws-custom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := sidekiqadapter.New(tt.cfg)
			events, err := a.Poll(context.Background(), time.Time{})
			if err != nil {
				t.Fatalf("poll: %v", err)
			}
			if events[0].WorkspaceID != tt.wantWSID {
				t.Errorf("workspace: want %q, got %q", tt.wantWSID, events[0].WorkspaceID)
			}
			if !strings.Contains(events[0].EntityID, tt.wantNS) {
				t.Errorf("entity ID %q should contain namespace %q", events[0].EntityID, tt.wantNS)
			}
		})
	}
}

func TestDemoPoll_SourceMetadata(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, WorkspaceID: "ws-meta"})
	events, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}

	// Queue event should have source metadata
	queueMeta := events[0].SourceMetadata
	if queueMeta == nil {
		t.Fatal("queue source metadata is nil")
	}
	if _, ok := queueMeta["backlog_depth"]; !ok {
		t.Error("expected backlog_depth in queue metadata")
	}
	if _, ok := queueMeta["risk_score"]; !ok {
		t.Error("expected risk_score in queue metadata")
	}
	if _, ok := queueMeta["retry_rate"]; !ok {
		t.Error("expected retry_rate in queue metadata")
	}

	// Worker event should have occupancy
	workerMeta := events[1].SourceMetadata
	if workerMeta == nil {
		t.Fatal("worker source metadata is nil")
	}
	if _, ok := workerMeta["occupancy"]; !ok {
		t.Error("expected occupancy in worker metadata")
	}

	// Job event should have job_type
	jobMeta := events[2].SourceMetadata
	if jobMeta == nil {
		t.Fatal("job source metadata is nil")
	}
	if _, ok := jobMeta["job_type"]; !ok {
		t.Error("expected job_type in job metadata")
	}
}

func TestStream_ContextCancel(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, PollInterval: 50 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	sink := make(chan domain.Envelope, 100)

	if _, err := a.Stream(ctx, sink); err != nil {
		t.Fatalf("stream: %v", err)
	}

	// Let it stream a bit, then cancel
	require.Eventually(t, func() bool {
		return len(sink) > 0
	}, 5*time.Second, time.Millisecond)
	cancel()

	// The goroutine should have stopped; no more events after cancel
	preCount := len(sink)
	require.Never(t, func() bool {
		return len(sink) > preCount+4
	}, 100*time.Millisecond, 5*time.Millisecond)
}

func TestHealth_NonDemoNoRedis(t *testing.T) {
	// Create adapter with DemoMode=false but no real Redis
	// Health should still succeed since client.Ping will fail but we handle it
	a := sidekiqadapter.New(sidekiqadapter.Config{
		DemoMode:  false,
		RedisAddr: "localhost:59999", // non-existent port
	})
	health, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("health should not return error: %v", err)
	}
	if health.Healthy {
		t.Error("should report unhealthy when redis is unreachable")
	}
	if !strings.Contains(health.Message, "redis ping failed") {
		t.Errorf("message should mention redis ping failure, got: %s", health.Message)
	}
}

func TestNew_WithTLS(t *testing.T) {
a := sidekiqadapter.New(sidekiqadapter.Config{
RedisAddr: "localhost:6380",
RedisTLS:  true,
DemoMode:  false,
})
if a.Name() != "sidekiq" {
t.Fatalf("unexpected name: %s", a.Name())
}
// Health check should report unhealthy (TLS connection will fail without a real Redis+TLS)
health, err := a.Health(context.Background())
if err != nil {
t.Fatalf("health: %v", err)
}
if health.Healthy {
t.Error("should be unhealthy without real TLS Redis")
}
}

func TestNew_WithRedisDB(t *testing.T) {
a := sidekiqadapter.New(sidekiqadapter.Config{
RedisAddr: "localhost:59999",
RedisDB:   3,
DemoMode:  false,
})
if a.Name() != "sidekiq" {
t.Fatalf("unexpected name: %s", a.Name())
}
}

func TestNew_WithPassword(t *testing.T) {
a := sidekiqadapter.New(sidekiqadapter.Config{
RedisAddr:     "localhost:59999",
RedisPassword: "secret",
DemoMode:      false,
})
if a.Name() != "sidekiq" {
t.Fatalf("unexpected name: %s", a.Name())
}
}

func TestClose_DemoMode(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true})
	if err := a.Close(); err != nil {
		t.Fatalf("close demo: %v", err)
	}
}

func TestClose_WithClient(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{
		RedisAddr: "localhost:59999",
		DemoMode:  false,
	})
	if err := a.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestConnStats_DemoMode(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true})
	stats := a.ConnStats()
	if stats != nil {
		t.Fatal("expected nil ConnStats in demo mode")
	}
}

func TestConnStats_WithClient(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{
		RedisAddr: "localhost:59999",
		DemoMode:  false,
	})
	defer a.Close()
	stats := a.ConnStats()
	if stats == nil {
		t.Fatal("expected non-nil ConnStats with real client")
	}
}

func TestPoll_NonDemoNoRedis(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{
		RedisAddr: "localhost:59999",
		DemoMode:  false,
	})
	defer a.Close()
	_, err := a.Poll(context.Background(), time.Time{})
	if err == nil {
		t.Fatal("expected error polling without redis")
	}
}

func TestNew_SentinelConfig(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{
		SentinelAddrs:  []string{"localhost:26379"},
		SentinelMaster: "mymaster",
		DemoMode:       false,
	})
	if a.Name() != "sidekiq" {
		t.Fatalf("unexpected name: %s", a.Name())
	}
	defer a.Close()
}

func TestDemoPoll_MetadataFields(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, WorkspaceID: "ws-test"})
	events, err := a.Poll(context.Background(), time.Time{})
	require.NoError(t, err)

	// Verify queue metadata has all expected fields
	qMeta := events[0].SourceMetadata
	require.Contains(t, qMeta, "name")
	require.Contains(t, qMeta, "environment")
	require.Contains(t, qMeta, "service")
	require.Contains(t, qMeta, "status")
	require.Contains(t, qMeta, "drain_eta_seconds")
	require.Contains(t, qMeta, "owner_id")
	require.Contains(t, qMeta, "dead_lettered_count")

	// Verify attempt metadata
	aMeta := events[3].SourceMetadata
	require.Contains(t, aMeta, "number")
	require.Contains(t, aMeta, "started_at")
}

func TestStream_DoneChannel(t *testing.T) {
	a := sidekiqadapter.New(sidekiqadapter.Config{DemoMode: true, PollInterval: 50 * time.Millisecond})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	sink := make(chan domain.Envelope, 100)
	done, err := a.Stream(ctx, sink)
	require.NoError(t, err)

	// Wait for done channel to close
	select {
	case <-done:
		// Success - goroutine exited
	case <-time.After(5 * time.Second):
		t.Fatal("done channel not closed after context cancellation")
	}
}
