// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package celeryadapter

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// --- Poll dispatch tests ---

func TestPoll_DemoModeReturnsEnvelopes(t *testing.T) {
	t.Parallel()
	a := New(Config{DemoMode: true, WorkspaceID: "test-ws"})

	envs, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envs) != 4 {
		t.Errorf("expected 4 demo envelopes, got %d", len(envs))
	}
}

func TestPoll_FallsToDemoWithoutRedis(t *testing.T) {
	t.Parallel()
	// No Redis config and not demo mode, but client will be nil
	a := New(Config{WorkspaceID: "test-ws"})

	envs, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envs) == 0 {
		t.Error("expected demo envelopes when no Redis config")
	}
}

func TestPoll_WithRedisAddr_CreatesClient(t *testing.T) {
	t.Parallel()
	a := New(Config{RedisAddr: "localhost:6379", WorkspaceID: "test-ws"})

	// Should have client set (won't connect until used)
	if a.client == nil {
		t.Error("expected client to be created with RedisAddr")
	}
}

func TestPoll_WithBrokerURL_ParsesAddr(t *testing.T) {
	t.Parallel()
	a := New(Config{BrokerURL: "redis://myhost:6380/0", WorkspaceID: "test-ws"})

	if a.client == nil {
		t.Error("expected client to be created from BrokerURL")
	}
}

// --- parseBrokerAddr tests ---

func TestParseBrokerAddr_FullURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input    string
		expected string
	}{
		{"redis://localhost:6379/0", "localhost:6379"},
		{"redis://host:6380", "host:6380"},
		{"rediss://secure:6381/0", "secure:6381"},
		{"redis://user:pass@host:6379/0", "host:6379"},
		{"redis://host", "host:6379"},
		{"", "localhost:6379"},
	}
	for _, tt := range tests {
		got := parseBrokerAddr(tt.input)
		if got != tt.expected {
			t.Errorf("parseBrokerAddr(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

// --- Stream tests ---

func TestStream_ReturnsChannel(t *testing.T) {
	t.Parallel()
	a := New(Config{PollInterval: 50 * time.Millisecond, DemoMode: true, WorkspaceID: "test-ws"})

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	sink := make(chan domain.Envelope, 100)
	done, err := a.Stream(ctx, sink)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	<-ctx.Done()
	// Wait for done signal
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("done channel not closed")
	}

	if len(sink) == 0 {
		t.Error("expected envelopes from stream")
	}
}

// --- Health tests ---

func TestHealth_DemoMode_ReportsHealthy(t *testing.T) {
	t.Parallel()
	a := New(Config{DemoMode: true, BrokerURL: "redis://localhost:6379"})

	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Error("expected healthy in demo mode")
	}
}

func TestHealth_CancelledContext_ReturnsError(t *testing.T) {
	t.Parallel()
	a := New(Config{DemoMode: true})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := a.Health(ctx)
	if err == nil {
		t.Error("expected error for cancelled context")
	}
}

// --- ConnStats tests ---

func TestConnStats_NilWithoutManagedConn(t *testing.T) {
	t.Parallel()
	a := New(Config{DemoMode: true})

	stats := a.ConnStats()
	if stats != nil {
		t.Error("expected nil stats without managed connection")
	}
}

// --- Close tests ---

func TestClose_DemoMode_NoError(t *testing.T) {
	t.Parallel()
	a := New(Config{DemoMode: true})

	err := a.Close()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestClose_NoClient_NoError(t *testing.T) {
	t.Parallel()
	a := New(Config{})

	err := a.Close()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// --- Config defaults tests ---

func TestNew_DefaultWorkspaceID(t *testing.T) {
	t.Parallel()
	a := New(Config{})
	if a.cfg.WorkspaceID != "demo-celery" {
		t.Errorf("expected default workspace demo-celery, got %q", a.cfg.WorkspaceID)
	}
}

func TestNew_DefaultPollInterval(t *testing.T) {
	t.Parallel()
	a := New(Config{})
	if a.cfg.PollInterval != 20*time.Second {
		t.Errorf("expected default 20s, got %v", a.cfg.PollInterval)
	}
}

func TestNew_DefaultPoolSize(t *testing.T) {
	t.Parallel()
	a := New(Config{})
	if a.cfg.PoolSize != 10 {
		t.Errorf("expected default pool size 10, got %d", a.cfg.PoolSize)
	}
}

func TestNew_CustomValues(t *testing.T) {
	t.Parallel()
	a := New(Config{WorkspaceID: "custom", PollInterval: 5 * time.Second, PoolSize: 20})
	if a.cfg.WorkspaceID != "custom" {
		t.Errorf("expected custom, got %q", a.cfg.WorkspaceID)
	}
	if a.cfg.PollInterval != 5*time.Second {
		t.Errorf("expected 5s, got %v", a.cfg.PollInterval)
	}
	if a.cfg.PoolSize != 20 {
		t.Errorf("expected 20, got %d", a.cfg.PoolSize)
	}
}

// --- Name/Kind tests ---

func TestName(t *testing.T) {
	t.Parallel()
	a := New(Config{})
	if a.Name() != "celery" {
		t.Errorf("expected celery, got %q", a.Name())
	}
}

func TestKind(t *testing.T) {
	t.Parallel()
	a := New(Config{})
	if a.Kind() != "celery" {
		t.Errorf("expected celery, got %q", a.Kind())
	}
}

// --- demoPoll envelope content tests ---

func TestDemoPoll_EnvelopeTypes(t *testing.T) {
	t.Parallel()
	a := New(Config{DemoMode: true, WorkspaceID: "ws"})

	envs, _ := a.Poll(context.Background(), time.Time{})
	entityTypes := make(map[string]int)
	for _, e := range envs {
		entityTypes[e.EntityType]++
	}

	if entityTypes["queue"] != 1 {
		t.Errorf("expected 1 queue envelope, got %d", entityTypes["queue"])
	}
	if entityTypes["worker"] != 1 {
		t.Errorf("expected 1 worker envelope, got %d", entityTypes["worker"])
	}
	if entityTypes["job"] != 1 {
		t.Errorf("expected 1 job envelope, got %d", entityTypes["job"])
	}
	if entityTypes["attempt"] != 1 {
		t.Errorf("expected 1 attempt envelope, got %d", entityTypes["attempt"])
	}
}
