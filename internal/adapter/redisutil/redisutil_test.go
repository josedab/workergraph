// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package redisutil

import (
	"testing"
	"time"
)

// --- ConnConfig.Defaults tests ---

func TestConnConfig_Defaults_SetsExpectedValues(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{}
	cfg.Defaults()

	if cfg.PoolSize != 10 {
		t.Fatalf("expected PoolSize=10, got %d", cfg.PoolSize)
	}
	if cfg.HealthCheckInterval != 30*time.Second {
		t.Fatalf("expected HealthCheckInterval=30s, got %v", cfg.HealthCheckInterval)
	}
	if cfg.MaxRetries != 3 {
		t.Fatalf("expected MaxRetries=3, got %d", cfg.MaxRetries)
	}
	if cfg.MinRetryBackoff != 100*time.Millisecond {
		t.Fatalf("expected MinRetryBackoff=100ms, got %v", cfg.MinRetryBackoff)
	}
	if cfg.MaxRetryBackoff != 3*time.Second {
		t.Fatalf("expected MaxRetryBackoff=3s, got %v", cfg.MaxRetryBackoff)
	}
}

func TestConnConfig_Defaults_PreservesExistingValues(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{
		PoolSize:            20,
		HealthCheckInterval: 1 * time.Minute,
		MaxRetries:          5,
		MinRetryBackoff:     200 * time.Millisecond,
		MaxRetryBackoff:     5 * time.Second,
	}
	cfg.Defaults()

	if cfg.PoolSize != 20 {
		t.Fatalf("expected PoolSize=20 preserved, got %d", cfg.PoolSize)
	}
	if cfg.HealthCheckInterval != 1*time.Minute {
		t.Fatalf("expected HealthCheckInterval=1m preserved, got %v", cfg.HealthCheckInterval)
	}
	if cfg.MaxRetries != 5 {
		t.Fatalf("expected MaxRetries=5 preserved, got %d", cfg.MaxRetries)
	}
}

func TestConnConfig_Defaults_NegativeValues(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{
		PoolSize:            -1,
		HealthCheckInterval: -1,
		MaxRetries:          -1,
		MinRetryBackoff:     -1,
		MaxRetryBackoff:     -1,
	}
	cfg.Defaults()

	if cfg.PoolSize != 10 {
		t.Fatalf("negative PoolSize should default to 10, got %d", cfg.PoolSize)
	}
	if cfg.HealthCheckInterval != 30*time.Second {
		t.Fatalf("negative HealthCheckInterval should default to 30s, got %v", cfg.HealthCheckInterval)
	}
	if cfg.MaxRetries != 3 {
		t.Fatalf("negative MaxRetries should default to 3, got %d", cfg.MaxRetries)
	}
}

// --- NewManagedConn tests (requires Redis, so test failure path) ---

func TestNewManagedConn_ConnectionFailure(t *testing.T) {
	t.Parallel()
	// Attempt to connect to non-existent Redis server
	cfg := ConnConfig{
		Addr:                "127.0.0.1:1", // invalid port
		HealthCheckInterval: 30 * time.Second,
	}

	_, err := NewManagedConn(cfg)
	if err == nil {
		t.Fatal("expected error connecting to invalid address")
	}
}

func TestNewManagedConn_TLSConfig(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{
		Addr:                "127.0.0.1:1",
		TLS:                 true,
		HealthCheckInterval: 30 * time.Second,
	}

	_, err := NewManagedConn(cfg)
	if err == nil {
		t.Fatal("expected error (no server), but TLS should be configured")
	}
}

func TestNewManagedConn_SentinelConfig(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{
		SentinelAddrs:       []string{"127.0.0.1:1"},
		SentinelMaster:      "mymaster",
		HealthCheckInterval: 30 * time.Second,
	}

	_, err := NewManagedConn(cfg)
	if err == nil {
		t.Fatal("expected error (no sentinel server)")
	}
}

// --- ConnState tests ---

func TestConnStates(t *testing.T) {
	t.Parallel()
	if ConnStateConnected != "connected" {
		t.Fatal("unexpected connected state")
	}
	if ConnStateDisconnected != "disconnected" {
		t.Fatal("unexpected disconnected state")
	}
	if ConnStateReconnecting != "reconnecting" {
		t.Fatal("unexpected reconnecting state")
	}
}

// --- RecordError tests ---

func TestManagedConn_RecordError(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:  ConnStateDisconnected,
		stopCh: make(chan struct{}),
	}
	close(mc.stopCh) // prevent health loop from running

	mc.RecordError()
	mc.RecordError()
	mc.RecordError()

	if mc.errorCount.Load() != 3 {
		t.Fatalf("expected 3 errors, got %d", mc.errorCount.Load())
	}
}

// --- Stats tests ---

func TestManagedConn_Stats(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:          ConnStateConnected,
		connectedSince: time.Now().UTC(),
		stopCh:         make(chan struct{}),
	}
	close(mc.stopCh)

	mc.RecordError()
	mc.pingCount.Add(5)

	stats := mc.Stats()
	if stats.State != ConnStateConnected {
		t.Fatalf("expected connected, got %s", stats.State)
	}
	if stats.ErrorCount != 1 {
		t.Fatalf("expected 1 error, got %d", stats.ErrorCount)
	}
	if stats.PingCount != 5 {
		t.Fatalf("expected 5 pings, got %d", stats.PingCount)
	}
	if stats.ConnectedSince.IsZero() {
		t.Fatal("ConnectedSince should be set")
	}
}

// --- IsConnected tests ---

func TestManagedConn_IsConnected(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:  ConnStateConnected,
		stopCh: make(chan struct{}),
	}
	close(mc.stopCh)

	if !mc.IsConnected() {
		t.Fatal("should be connected")
	}

	mc.mu.Lock()
	mc.state = ConnStateDisconnected
	mc.mu.Unlock()

	if mc.IsConnected() {
		t.Fatal("should be disconnected")
	}
}

// --- Close tests ---

func TestManagedConn_Close(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:  ConnStateConnected,
		stopCh: make(chan struct{}),
	}

	err := mc.Close()
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	if mc.state != ConnStateDisconnected {
		t.Fatalf("expected disconnected after close, got %s", mc.state)
	}
}
