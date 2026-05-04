// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package redisutil provides shared Redis connection management for adapters.
package redisutil

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// ConnConfig holds common Redis connection parameters used by all adapters.
type ConnConfig struct {
	Addr           string   `yaml:"addr" json:"addr"`
	Password       string   `yaml:"password" json:"password"`
	DB             int      `yaml:"db" json:"db"`
	TLS            bool     `yaml:"tls" json:"tls"`
	SentinelAddrs  []string `yaml:"sentinel_addrs" json:"sentinel_addrs"`
	SentinelMaster string   `yaml:"sentinel_master" json:"sentinel_master"`
	PoolSize       int      `yaml:"pool_size" json:"pool_size"`

	SentinelPassword string `yaml:"sentinel_password" json:"sentinel_password"`

	HealthCheckInterval time.Duration `yaml:"health_check_interval" json:"health_check_interval"`
	MaxRetries          int           `yaml:"max_retries" json:"max_retries"`
	MinRetryBackoff     time.Duration `yaml:"min_retry_backoff" json:"min_retry_backoff"`
	MaxRetryBackoff     time.Duration `yaml:"max_retry_backoff" json:"max_retry_backoff"`
	DialTimeout         time.Duration `yaml:"dial_timeout" json:"dial_timeout"`
	ReadTimeout         time.Duration `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout        time.Duration `yaml:"write_timeout" json:"write_timeout"`
	MinIdleConns        int           `yaml:"min_idle_conns" json:"min_idle_conns"`
}

// Defaults applies default values to the configuration.
func (c *ConnConfig) Defaults() {
	if c.PoolSize <= 0 {
		c.PoolSize = 10
	}
	if c.HealthCheckInterval <= 0 {
		c.HealthCheckInterval = 30 * time.Second
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = 3
	}
	if c.MinRetryBackoff <= 0 {
		c.MinRetryBackoff = 100 * time.Millisecond
	}
	if c.MaxRetryBackoff <= 0 {
		c.MaxRetryBackoff = 3 * time.Second
	}
	if c.DialTimeout <= 0 {
		c.DialTimeout = 5 * time.Second
	}
	if c.ReadTimeout <= 0 {
		c.ReadTimeout = 3 * time.Second
	}
	if c.WriteTimeout <= 0 {
		c.WriteTimeout = 3 * time.Second
	}
	if c.MinIdleConns <= 0 {
		c.MinIdleConns = 2
	}
}

// ConnState represents the current state of a Redis connection.
type ConnState string

const (
	ConnStateConnected    ConnState = "connected"
	ConnStateDisconnected ConnState = "disconnected"
	ConnStateReconnecting ConnState = "reconnecting"
)

// ConnStats tracks connection health statistics.
type ConnStats struct {
	State           ConnState     `json:"state"`
	ConnectedSince  time.Time     `json:"connected_since,omitempty"`
	LastPingAt      time.Time     `json:"last_ping_at,omitempty"`
	LastPingLatency time.Duration `json:"last_ping_latency_ms,omitempty"`
	PingCount       int64         `json:"ping_count"`
	ErrorCount      int64         `json:"error_count"`
	ReconnectCount  int64         `json:"reconnect_count"`
}

// ManagedConn wraps a Redis client with health monitoring and reconnection.
type ManagedConn struct {
	cfg             ConnConfig
	client          redis.UniversalClient
	mu              sync.RWMutex
	state           ConnState
	connectedSince  time.Time
	lastPingAt      time.Time
	lastPingLatency time.Duration
	pingCount       atomic.Int64
	errorCount      atomic.Int64
	reconnectCount  atomic.Int64
	stopCh          chan struct{}
}

// NewManagedConn creates a managed Redis connection with health monitoring.
func NewManagedConn(cfg ConnConfig) (*ManagedConn, error) {
	cfg.Defaults()
	mc := &ManagedConn{
		cfg:    cfg,
		state:  ConnStateDisconnected,
		stopCh: make(chan struct{}),
	}
	if err := mc.connect(); err != nil {
		return nil, fmt.Errorf("redisutil: initial connection failed: %w", err)
	}
	go mc.healthLoop()
	return mc, nil
}

// NewManagedConnFromClient wraps an existing Redis client with health monitoring.
func NewManagedConnFromClient(client redis.UniversalClient, cfg ConnConfig) *ManagedConn {
	cfg.Defaults()
	mc := &ManagedConn{
		cfg:            cfg,
		client:         client,
		state:          ConnStateConnected,
		connectedSince: time.Now().UTC(),
		stopCh:         make(chan struct{}),
	}
	go mc.healthLoop()
	return mc
}

// Client returns the underlying Redis client.
func (mc *ManagedConn) Client() redis.UniversalClient {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	return mc.client
}

// Stats returns current connection statistics.
func (mc *ManagedConn) Stats() ConnStats {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	return ConnStats{
		State:           mc.state,
		ConnectedSince:  mc.connectedSince,
		LastPingAt:      mc.lastPingAt,
		LastPingLatency: mc.lastPingLatency,
		PingCount:       mc.pingCount.Load(),
		ErrorCount:      mc.errorCount.Load(),
		ReconnectCount:  mc.reconnectCount.Load(),
	}
}

// IsConnected returns true if the connection is healthy.
func (mc *ManagedConn) IsConnected() bool {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	return mc.state == ConnStateConnected
}

// Close shuts down the health monitor and closes the connection.
func (mc *ManagedConn) Close() error {
	close(mc.stopCh)
	mc.mu.Lock()
	defer mc.mu.Unlock()
	mc.state = ConnStateDisconnected
	if mc.client != nil {
		return mc.client.Close()
	}
	return nil
}

// RecordError increments the error counter for external callers.
func (mc *ManagedConn) RecordError() {
	mc.errorCount.Add(1)
}

func (mc *ManagedConn) connect() error {
	var tlsCfg *tls.Config
	if mc.cfg.TLS {
		tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}

	var client redis.UniversalClient
	if len(mc.cfg.SentinelAddrs) > 0 && mc.cfg.SentinelMaster != "" {
		client = redis.NewFailoverClient(&redis.FailoverOptions{
			MasterName:       mc.cfg.SentinelMaster,
			SentinelAddrs:    mc.cfg.SentinelAddrs,
			SentinelPassword: mc.cfg.SentinelPassword,
			Password:         mc.cfg.Password,
			DB:               mc.cfg.DB,
			PoolSize:         mc.cfg.PoolSize,
			MinIdleConns:     mc.cfg.MinIdleConns,
			TLSConfig:        tlsCfg,
			MaxRetries:       mc.cfg.MaxRetries,
			MinRetryBackoff:  mc.cfg.MinRetryBackoff,
			MaxRetryBackoff:  mc.cfg.MaxRetryBackoff,
			DialTimeout:      mc.cfg.DialTimeout,
			ReadTimeout:      mc.cfg.ReadTimeout,
			WriteTimeout:     mc.cfg.WriteTimeout,
		})
	} else {
		client = redis.NewClient(&redis.Options{
			Addr:            mc.cfg.Addr,
			Password:        mc.cfg.Password,
			DB:              mc.cfg.DB,
			PoolSize:        mc.cfg.PoolSize,
			MinIdleConns:    mc.cfg.MinIdleConns,
			TLSConfig:       tlsCfg,
			MaxRetries:      mc.cfg.MaxRetries,
			MinRetryBackoff: mc.cfg.MinRetryBackoff,
			MaxRetryBackoff: mc.cfg.MaxRetryBackoff,
			DialTimeout:     mc.cfg.DialTimeout,
			ReadTimeout:     mc.cfg.ReadTimeout,
			WriteTimeout:    mc.cfg.WriteTimeout,
		})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		if closeErr := client.Close(); closeErr != nil {
			slog.Warn("redisutil: error closing client after ping failure", "error", closeErr)
		}
		return fmt.Errorf("ping failed: %w", err)
	}

	mc.mu.Lock()
	if mc.client != nil {
		if closeErr := mc.client.Close(); closeErr != nil {
			slog.Warn("redisutil: error closing previous client", "error", closeErr)
		}
	}
	mc.client = client
	mc.state = ConnStateConnected
	mc.connectedSince = time.Now().UTC()
	mc.mu.Unlock()

	return nil
}

func (mc *ManagedConn) healthLoop() {
	ticker := time.NewTicker(mc.cfg.HealthCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-mc.stopCh:
			return
		case <-ticker.C:
			mc.ping()
		}
	}
}

func (mc *ManagedConn) ping() {
	mc.mu.RLock()
	client := mc.client
	mc.mu.RUnlock()

	if client == nil {
		mc.tryReconnect()
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	start := time.Now()
	err := client.Ping(ctx).Err()
	latency := time.Since(start)

	mc.mu.Lock()
	mc.lastPingAt = time.Now().UTC()
	mc.lastPingLatency = latency
	mc.mu.Unlock()
	mc.pingCount.Add(1)

	if err != nil {
		mc.errorCount.Add(1)
		slog.Warn("redisutil: health check failed", "addr", mc.cfg.Addr, "error", err)
		mc.tryReconnect()
	}
}

func (mc *ManagedConn) tryReconnect() {
	mc.mu.Lock()
	mc.state = ConnStateReconnecting
	mc.mu.Unlock()

	mc.reconnectCount.Add(1)
	slog.Info("redisutil: attempting reconnection", "addr", mc.cfg.Addr)

	if err := mc.connect(); err != nil {
		slog.Error("redisutil: reconnection failed", "addr", mc.cfg.Addr, "error", err)
		mc.mu.Lock()
		mc.state = ConnStateDisconnected
		mc.mu.Unlock()
	} else {
		slog.Info("redisutil: reconnected successfully", "addr", mc.cfg.Addr)
	}
}
