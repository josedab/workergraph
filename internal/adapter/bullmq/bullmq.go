// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package bullmqadapter implements the WorkerGraph adapter for BullMQ queues.
package bullmqadapter

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/adapter/redisutil"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config holds the connection and polling settings for the BullMQ adapter.
type Config struct {
	RedisAddr        string
	RedisPassword    string
	RedisDB          int
	RedisTLS         bool
	SentinelAddrs    []string
	SentinelMaster   string
	SentinelPassword string
	PoolSize         int
	QueuePrefix      string
	QueueNames       []string
	PollInterval     time.Duration
	WorkspaceID      string
	DemoMode         bool
	MaxRetries       int
	DialTimeout      time.Duration
	ReadTimeout      time.Duration
	WriteTimeout     time.Duration
	MinIdleConns     int
}

// BullMQAdapter polls BullMQ queues via Redis and emits normalized envelopes.
type BullMQAdapter struct {
	cfg     Config
	seq     uint64
	client  redis.UniversalClient
	managed *redisutil.ManagedConn
}

// New creates a new BullMQAdapter with the given configuration.
func New(cfg Config) *BullMQAdapter {
	if cfg.QueuePrefix == "" {
		cfg.QueuePrefix = "bull"
	}
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "demo-bullmq"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 25 * time.Second
	}
	if cfg.PoolSize <= 0 {
		cfg.PoolSize = 10
	}

	a := &BullMQAdapter{cfg: cfg}
	if !cfg.DemoMode {
		connCfg := redisutil.ConnConfig{
			Addr:             cfg.RedisAddr,
			Password:         cfg.RedisPassword,
			DB:               cfg.RedisDB,
			TLS:              cfg.RedisTLS,
			SentinelAddrs:    cfg.SentinelAddrs,
			SentinelMaster:   cfg.SentinelMaster,
			SentinelPassword: cfg.SentinelPassword,
			PoolSize:         cfg.PoolSize,
			MaxRetries:       cfg.MaxRetries,
			DialTimeout:      cfg.DialTimeout,
			ReadTimeout:      cfg.ReadTimeout,
			WriteTimeout:     cfg.WriteTimeout,
			MinIdleConns:     cfg.MinIdleConns,
		}
		connCfg.Defaults()

		var tlsCfg *tls.Config
		if cfg.RedisTLS {
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		if len(cfg.SentinelAddrs) > 0 && cfg.SentinelMaster != "" {
			a.client = redis.NewFailoverClient(&redis.FailoverOptions{
				MasterName:       cfg.SentinelMaster,
				SentinelAddrs:    cfg.SentinelAddrs,
				SentinelPassword: cfg.SentinelPassword,
				Password:         cfg.RedisPassword,
				DB:               cfg.RedisDB,
				PoolSize:         connCfg.PoolSize,
				MinIdleConns:     connCfg.MinIdleConns,
				TLSConfig:        tlsCfg,
				MaxRetries:       connCfg.MaxRetries,
				MinRetryBackoff:  connCfg.MinRetryBackoff,
				MaxRetryBackoff:  connCfg.MaxRetryBackoff,
				DialTimeout:      connCfg.DialTimeout,
				ReadTimeout:      connCfg.ReadTimeout,
				WriteTimeout:     connCfg.WriteTimeout,
			})
		} else {
			a.client = redis.NewClient(&redis.Options{
				Addr:            cfg.RedisAddr,
				Password:        cfg.RedisPassword,
				DB:              cfg.RedisDB,
				PoolSize:        connCfg.PoolSize,
				MinIdleConns:    connCfg.MinIdleConns,
				TLSConfig:       tlsCfg,
				MaxRetries:      connCfg.MaxRetries,
				MinRetryBackoff: connCfg.MinRetryBackoff,
				MaxRetryBackoff: connCfg.MaxRetryBackoff,
				DialTimeout:     connCfg.DialTimeout,
				ReadTimeout:     connCfg.ReadTimeout,
				WriteTimeout:    connCfg.WriteTimeout,
			})
		}
		a.managed = redisutil.NewManagedConnFromClient(a.client, connCfg)
	}
	return a
}

func (a *BullMQAdapter) Name() string { return "bullmq" }
func (a *BullMQAdapter) Kind() string { return string(domain.TechnologyBullMQ) }

func (a *BullMQAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if a.cfg.DemoMode || a.client == nil {
		return a.demoPoll(ctx, since)
	}
	return a.redisPoll(ctx, since)
}

func (a *BullMQAdapter) redisPoll(ctx context.Context, _ time.Time) ([]domain.Envelope, error) {
	now := time.Now().UTC()
	var envelopes []domain.Envelope
	prefix := a.cfg.QueuePrefix

	// Discover queue names: use configured list or scan Redis for BullMQ keys
	queueNames := a.cfg.QueueNames
	if len(queueNames) == 0 {
		var err error
		queueNames, err = a.discoverQueues(ctx, prefix)
		if err != nil {
			slog.Warn("bullmq: queue discovery failed, using empty list", "error", err)
		}
	}

	for _, qName := range queueNames {
		queueID := fmt.Sprintf("%s:%s:%s", a.cfg.WorkspaceID, prefix, qName)
		keyPrefix := prefix + ":" + qName + ":"

		// BullMQ stores jobs in sorted sets: wait, active, completed, failed, delayed
		waiting, err := a.client.ZCard(ctx, keyPrefix+"wait").Result()
		if err != nil {
			slog.Debug("bullmq: failed to read wait set", "queue", qName, "error", err)
		}
		active, err := a.client.ZCard(ctx, keyPrefix+"active").Result()
		if err != nil {
			slog.Debug("bullmq: failed to read active set", "queue", qName, "error", err)
		}
		delayed, err := a.client.ZCard(ctx, keyPrefix+"delayed").Result()
		if err != nil {
			slog.Debug("bullmq: failed to read delayed set", "queue", qName, "error", err)
		}
		failed, err := a.client.ZCard(ctx, keyPrefix+"failed").Result()
		if err != nil {
			slog.Debug("bullmq: failed to read failed set", "queue", qName, "error", err)
		}
		completed, err := a.client.ZCard(ctx, keyPrefix+"completed").Result()
		if err != nil {
			slog.Debug("bullmq: failed to read completed set", "queue", qName, "error", err)
		}

		// Also check list-based wait (BullMQ v4+ uses lists)
		waitList, err := a.client.LLen(ctx, keyPrefix+"wait").Result()
		if err != nil {
			slog.Debug("bullmq: failed to read wait list", "queue", qName, "error", err)
		}
		if waitList > waiting {
			waiting = waitList
		}

		backlog := int(waiting + delayed)
		totalProcessed := completed + failed
		retryRate := 0.0
		if totalProcessed > 0 {
			retryRate = float64(failed) / float64(totalProcessed)
		}

		status := string(domain.QueueStatusHealthy)
		if backlog > 20 {
			status = string(domain.QueueStatusDegraded)
		}
		if backlog > 100 || (retryRate > 0.5 && totalProcessed > 10) {
			status = string(domain.QueueStatusStalled)
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("bullmq-queue-%s-%d", qName, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":                qName,
				"environment":         "production",
				"status":              status,
				"backlog_depth":       backlog,
				"active_count":        int(active),
				"waiting_count":       int(waiting),
				"delayed_count":       int(delayed),
				"failed_count":        int(failed),
				"completed_count":     int(completed),
				"retry_rate":          retryRate,
				"dead_lettered_count": int(failed),
			},
		})
	}

	// Discover active workers via BullMQ meta keys
	for _, qName := range queueNames {
		keyPrefix := prefix + ":" + qName + ":"
		metaKey := keyPrefix + "meta"
		meta, err := a.client.HGetAll(ctx, metaKey).Result()
		if err != nil || len(meta) == 0 {
			continue
		}
		queueID := fmt.Sprintf("%s:%s:%s", a.cfg.WorkspaceID, prefix, qName)

		// Check active workers count from meta
		activeCount, err := a.client.ZCard(ctx, keyPrefix+"active").Result()
		if err != nil {
			slog.Warn("redis op failed", "key", keyPrefix+"active", "error", err)
		}
		workerID := fmt.Sprintf("%s:%s:%s:workers", a.cfg.WorkspaceID, prefix, qName)
		workerStatus := string(domain.WorkerStatusIdle)
		occupancy := 0.0
		if activeCount > 0 {
			workerStatus = string(domain.WorkerStatusBusy)
			occupancy = 0.5 + float64(activeCount%10)*0.05
			if occupancy > 1.0 {
				occupancy = 1.0
			}
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("bullmq-worker-%s-%d", qName, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
			EntityType:  "worker",
			EntityID:    workerID,
			EventType:   "worker.heartbeat",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{WorkerID: workerID, Status: workerStatus},
			SourceMetadata: map[string]interface{}{
				"pool_id":   "bullmq-workers",
				"host":      a.cfg.RedisAddr,
				"region":    "default",
				"occupancy": occupancy,
				"queues":    queueID,
			},
		})
	}

	return envelopes, nil
}

// discoverQueues scans Redis for BullMQ queue patterns.
func (a *BullMQAdapter) discoverQueues(ctx context.Context, prefix string) ([]string, error) {
	seen := make(map[string]struct{})
	var cursor uint64
	pattern := prefix + ":*:meta"
	var scanErr error
	for {
		keys, next, err := a.client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			scanErr = fmt.Errorf("bullmq: scan for queues: %w", err)
			break
		}
		for _, key := range keys {
			// Extract queue name: "bull:myqueue:meta" -> "myqueue"
			trimmed := strings.TrimPrefix(key, prefix+":")
			trimmed = strings.TrimSuffix(trimmed, ":meta")
			if trimmed != "" && !strings.Contains(trimmed, ":") {
				seen[trimmed] = struct{}{}
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	return names, scanErr
}

func (a *BullMQAdapter) demoPoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()
	queueID := fmt.Sprintf("%s:%s:emails", a.cfg.WorkspaceID, a.cfg.QueuePrefix)
	workerID := fmt.Sprintf("%s:%s:worker-%d", a.cfg.WorkspaceID, a.cfg.QueuePrefix, (seq%2)+1)
	jobID := fmt.Sprintf("%s:%s:job-%d", a.cfg.WorkspaceID, a.cfg.QueuePrefix, seq)
	attemptID := fmt.Sprintf("%s:%s:attempt-%d", a.cfg.WorkspaceID, a.cfg.QueuePrefix, seq)
	return []domain.Envelope{
		{
			EventID:     fmt.Sprintf("bullmq-queue-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: string(domain.QueueStatusStalled)},
			SourceMetadata: map[string]interface{}{
				"name":                "emails",
				"environment":         "demo",
				"service":             "email-dispatcher",
				"status":              string(domain.QueueStatusStalled),
				"backlog_depth":       22 + int(seq%4),
				"retry_rate":          0.42,
				"drain_eta_seconds":   180,
				"risk_score":          96.0,
				"owner_id":            "growth-eng",
				"dead_lettered_count": 8,
			},
		},
		{
			EventID:        fmt.Sprintf("bullmq-worker-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "worker",
			EntityID:       workerID,
			EventType:      "worker.heartbeat",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{WorkerID: workerID, Status: string(domain.WorkerStatusBusy)},
			SourceMetadata: map[string]interface{}{"pool_id": "bullmq-workers", "host": "bullmq-worker.local", "region": "local", "occupancy": 0.83},
		},
		{
			EventID:        fmt.Sprintf("bullmq-job-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "job",
			EntityID:       jobID,
			EventType:      "job.failed",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{QueueID: queueID, JobID: jobID, FailureReason: "smtp provider rejected request"},
			SourceMetadata: map[string]interface{}{"job_type": "send_email", "correlation_id": fmt.Sprintf("bullmq-%d", seq), "payload_classification": "outbound"},
		},
		{
			EventID:     fmt.Sprintf("bullmq-attempt-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "attempt",
			EntityID:    attemptID,
			EventType:   "attempt.failed",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{JobID: jobID, WorkerID: workerID, FailureReason: "smtp provider rejected request"},
			SourceMetadata: map[string]interface{}{
				"number":         2,
				"started_at":     now.Add(-30 * time.Second).Format(time.RFC3339),
				"failure_reason": "smtp provider rejected request",
			},
		},
	}, nil
}

func (a *BullMQAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(a.cfg.PollInterval)
		defer ticker.Stop()
		var since time.Time
		for {
			events, err := a.Poll(ctx, since)
			since = time.Now().UTC()
			if err == nil {
				for _, event := range events {
					select {
					case <-ctx.Done():
						return
					case sink <- event:
					}
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return done, nil
}

func (a *BullMQAdapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
	select {
	case <-ctx.Done():
		return adapter.HealthStatus{}, ctx.Err()
	default:
	}

	if a.client != nil {
		if err := a.client.Ping(ctx).Err(); err != nil {
			if a.managed != nil {
				a.managed.RecordError()
			}
			return adapter.HealthStatus{Healthy: false, Message: fmt.Sprintf("redis ping failed: %v", err), LastCheckAt: time.Now().UTC()}, nil
		}
		msg := fmt.Sprintf("connected to redis at %s", a.cfg.RedisAddr)
		if a.managed != nil {
			stats := a.managed.Stats()
			msg = fmt.Sprintf("connected to redis at %s (state=%s, pings=%d, errors=%d, reconnects=%d)",
				a.cfg.RedisAddr, stats.State, stats.PingCount, stats.ErrorCount, stats.ReconnectCount)
		}
		return adapter.HealthStatus{Healthy: true, Message: msg, LastCheckAt: time.Now().UTC()}, nil
	}
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("bullmq demo adapter connected to %s", a.cfg.RedisAddr), LastCheckAt: time.Now().UTC()}, nil
}

// ConnStats returns the managed connection statistics, if available.
func (a *BullMQAdapter) ConnStats() *redisutil.ConnStats {
	if a.managed == nil {
		return nil
	}
	stats := a.managed.Stats()
	return &stats
}

// Close shuts down the managed connection and releases resources.
func (a *BullMQAdapter) Close() error {
	if a.managed != nil {
		return a.managed.Close()
	}
	if a.client != nil {
		return a.client.Close()
	}
	return nil
}
