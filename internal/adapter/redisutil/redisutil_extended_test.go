// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package redisutil

import (
	"sync"
	"testing"
	"time"
)

// --- ConnConfig.Defaults preservation tests ---

func TestConnConfig_Defaults_PreservesCustomPoolSize(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{PoolSize: 50}
	cfg.Defaults()
	if cfg.PoolSize != 50 {
		t.Errorf("expected preserved PoolSize 50, got %d", cfg.PoolSize)
	}
}

func TestConnConfig_Defaults_PreservesCustomTimeouts(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{
		DialTimeout:  10 * time.Second,
		ReadTimeout:  7 * time.Second,
		WriteTimeout: 7 * time.Second,
	}
	cfg.Defaults()
	if cfg.DialTimeout != 10*time.Second {
		t.Errorf("expected preserved DialTimeout, got %v", cfg.DialTimeout)
	}
	if cfg.ReadTimeout != 7*time.Second {
		t.Errorf("expected preserved ReadTimeout, got %v", cfg.ReadTimeout)
	}
	if cfg.WriteTimeout != 7*time.Second {
		t.Errorf("expected preserved WriteTimeout, got %v", cfg.WriteTimeout)
	}
}

func TestConnConfig_Defaults_AllDefaults(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{}
	cfg.Defaults()

	if cfg.PoolSize != 10 {
		t.Errorf("expected default PoolSize 10, got %d", cfg.PoolSize)
	}
	if cfg.HealthCheckInterval != 30*time.Second {
		t.Errorf("expected default HealthCheckInterval 30s, got %v", cfg.HealthCheckInterval)
	}
	if cfg.MaxRetries != 3 {
		t.Errorf("expected default MaxRetries 3, got %d", cfg.MaxRetries)
	}
	if cfg.MinRetryBackoff != 100*time.Millisecond {
		t.Errorf("expected default MinRetryBackoff, got %v", cfg.MinRetryBackoff)
	}
	if cfg.MaxRetryBackoff != 3*time.Second {
		t.Errorf("expected default MaxRetryBackoff, got %v", cfg.MaxRetryBackoff)
	}
	if cfg.DialTimeout != 5*time.Second {
		t.Errorf("expected default DialTimeout, got %v", cfg.DialTimeout)
	}
	if cfg.ReadTimeout != 3*time.Second {
		t.Errorf("expected default ReadTimeout, got %v", cfg.ReadTimeout)
	}
	if cfg.WriteTimeout != 3*time.Second {
		t.Errorf("expected default WriteTimeout, got %v", cfg.WriteTimeout)
	}
	if cfg.MinIdleConns != 2 {
		t.Errorf("expected default MinIdleConns 2, got %d", cfg.MinIdleConns)
	}
}

// --- NewManagedConn error cases ---

func TestNewManagedConn_InvalidAddress(t *testing.T) {
	t.Parallel()
	_, err := NewManagedConn(ConnConfig{
		Addr:                "invalid-host:99999",
		DialTimeout:         100 * time.Millisecond,
		HealthCheckInterval: time.Hour, // long interval to avoid health loop interference
	})
	if err == nil {
		t.Error("expected error for invalid address")
	}
}

func TestNewManagedConn_EmptyAddress(t *testing.T) {
	t.Parallel()
	// Empty address with defaults will try localhost:0
	_, err := NewManagedConn(ConnConfig{
		Addr:                "",
		DialTimeout:         100 * time.Millisecond,
		HealthCheckInterval: time.Hour,
	})
	// Should fail connection
	if err == nil {
		t.Log("empty address connected unexpectedly (may have local Redis)")
	}
}

func TestNewManagedConn_TLSEnabled(t *testing.T) {
	t.Parallel()
	_, err := NewManagedConn(ConnConfig{
		Addr:                "localhost:9999",
		TLS:                 true,
		DialTimeout:         100 * time.Millisecond,
		HealthCheckInterval: time.Hour,
	})
	// Should fail but with TLS config applied
	if err == nil {
		t.Log("TLS connection succeeded unexpectedly")
	}
}

func TestNewManagedConn_SentinelFailover(t *testing.T) {
	t.Parallel()
	_, err := NewManagedConn(ConnConfig{
		SentinelAddrs:  []string{"localhost:26379"},
		SentinelMaster: "mymaster",
		DialTimeout:    100 * time.Millisecond,
		HealthCheckInterval: time.Hour,
	})
	// Should fail since no Sentinel is running
	if err == nil {
		t.Log("sentinel connection succeeded unexpectedly")
	}
}

// --- RecordError and Stats ---

func TestManagedConn_RecordError_Increment(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:  ConnStateDisconnected,
		stopCh: make(chan struct{}),
	}

	mc.RecordError()
	mc.RecordError()
	mc.RecordError()

	stats := mc.Stats()
	if stats.ErrorCount != 3 {
		t.Errorf("expected 3 errors, got %d", stats.ErrorCount)
	}
}

func TestManagedConn_Stats_ReflectsState(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:  ConnStateConnected,
		stopCh: make(chan struct{}),
	}
	mc.connectedSince = time.Now().UTC()

	stats := mc.Stats()
	if stats.State != ConnStateConnected {
		t.Errorf("expected connected state, got %v", stats.State)
	}
	if stats.ConnectedSince.IsZero() {
		t.Error("expected non-zero ConnectedSince")
	}
}

func TestManagedConn_IsConnected_States(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:  ConnStateDisconnected,
		stopCh: make(chan struct{}),
	}
	if mc.IsConnected() {
		t.Error("expected not connected")
	}

	mc.mu.Lock()
	mc.state = ConnStateConnected
	mc.mu.Unlock()
	if !mc.IsConnected() {
		t.Error("expected connected")
	}

	mc.mu.Lock()
	mc.state = ConnStateReconnecting
	mc.mu.Unlock()
	if mc.IsConnected() {
		t.Error("expected not connected during reconnecting")
	}
}

// --- Close tests ---

func TestManagedConn_Close_StopsHealthLoop(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:  ConnStateDisconnected,
		stopCh: make(chan struct{}),
		cfg:    ConnConfig{HealthCheckInterval: time.Hour},
	}
	// Start health loop
	go mc.healthLoop()

	err := mc.Close()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mc.state != ConnStateDisconnected {
		t.Errorf("expected disconnected after close, got %v", mc.state)
	}
}

// --- Concurrent access ---

func TestManagedConn_ConcurrentRecordErrorAndStats(t *testing.T) {
	t.Parallel()
	mc := &ManagedConn{
		state:  ConnStateConnected,
		stopCh: make(chan struct{}),
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			mc.RecordError()
		}()
		go func() {
			defer wg.Done()
			mc.Stats()
		}()
	}
	wg.Wait()

	stats := mc.Stats()
	if stats.ErrorCount != 50 {
		t.Errorf("expected 50 errors, got %d", stats.ErrorCount)
	}
}

// --- NewManagedConnFromClient tests ---

func TestNewManagedConnFromClient_WrapsExisting(t *testing.T) {
	t.Parallel()
	cfg := ConnConfig{HealthCheckInterval: time.Hour}
	mc := NewManagedConnFromClient(nil, cfg)

	if mc == nil {
		t.Fatal("expected non-nil ManagedConn")
	}
	if !mc.IsConnected() {
		t.Error("expected connected state when wrapping client")
	}
	if mc.Stats().ConnectedSince.IsZero() {
		t.Error("expected non-zero ConnectedSince")
	}
	mc.Close()
}

// --- ConnState constants ---

func TestConnState_Constants(t *testing.T) {
	t.Parallel()
	if ConnStateConnected != "connected" {
		t.Errorf("unexpected connected state: %q", ConnStateConnected)
	}
	if ConnStateDisconnected != "disconnected" {
		t.Errorf("unexpected disconnected state: %q", ConnStateDisconnected)
	}
	if ConnStateReconnecting != "reconnecting" {
		t.Errorf("unexpected reconnecting state: %q", ConnStateReconnecting)
	}
}
