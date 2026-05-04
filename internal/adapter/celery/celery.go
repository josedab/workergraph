// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package celeryadapter implements the WorkerGraph adapter for Celery task queues.
package celeryadapter

import (
	"context"
	"crypto/tls"
	"encoding/json"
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

// Config holds the connection and polling settings for the Celery adapter.
type Config struct {
	BrokerURL        string
	ResultBackend    string
	RedisAddr        string
	RedisPassword    string
	RedisDB          int
	RedisTLS         bool
	SentinelAddrs    []string
	SentinelMaster   string
	SentinelPassword string
	PoolSize         int
	PollInterval     time.Duration
	WorkspaceID      string
	DemoMode         bool
	MaxRetries       int
	DialTimeout      time.Duration
	ReadTimeout      time.Duration
	WriteTimeout     time.Duration
	MinIdleConns     int
}

// CeleryAdapter polls Celery task state and emits normalized envelopes.
type CeleryAdapter struct {
	cfg     Config
	seq     uint64
	client  redis.UniversalClient
	managed *redisutil.ManagedConn
}

// New creates a new CeleryAdapter with the given configuration.
func New(cfg Config) *CeleryAdapter {
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "demo-celery"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 20 * time.Second
	}
	if cfg.PoolSize <= 0 {
		cfg.PoolSize = 10
	}

	a := &CeleryAdapter{cfg: cfg}
	if !cfg.DemoMode {
		addr := cfg.RedisAddr
		if addr == "" && cfg.BrokerURL != "" {
			addr = parseBrokerAddr(cfg.BrokerURL)
		}
		connCfg := redisutil.ConnConfig{
			Addr:             addr,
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
		} else if addr != "" {
			a.client = redis.NewClient(&redis.Options{
				Addr:            addr,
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
		if a.client != nil {
			a.managed = redisutil.NewManagedConnFromClient(a.client, connCfg)
		}
	}
	return a
}

// parseBrokerAddr extracts host:port from a redis:// URL.
func parseBrokerAddr(brokerURL string) string {
	u := brokerURL
	u = strings.TrimPrefix(u, "redis://")
	u = strings.TrimPrefix(u, "rediss://")
	// Strip userinfo
	if idx := strings.Index(u, "@"); idx >= 0 {
		u = u[idx+1:]
	}
	// Strip path (db number)
	if idx := strings.Index(u, "/"); idx >= 0 {
		u = u[:idx]
	}
	if u == "" {
		return "localhost:6379"
	}
	if !strings.Contains(u, ":") {
		return u + ":6379"
	}
	return u
}

func (a *CeleryAdapter) Name() string { return "celery" }
func (a *CeleryAdapter) Kind() string { return string(domain.TechnologyCelery) }

func (a *CeleryAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if !a.cfg.DemoMode && a.client != nil {
		return a.redisPoll(ctx, since)
	}
	return a.demoPoll(ctx, since)
}

func (a *CeleryAdapter) redisPoll(ctx context.Context, _ time.Time) ([]domain.Envelope, error) {
	now := time.Now().UTC()
	var envelopes []domain.Envelope

	// Celery uses a default queue named "celery" as a Redis list
	defaultQueues := []string{"celery"}

	// Also scan for custom queues via _kombu.binding.* keys
	var cursor uint64
	for {
		keys, next, err := a.client.Scan(ctx, cursor, "_kombu.binding.*", 100).Result()
		if err != nil {
			break
		}
		for _, key := range keys {
			qName := strings.TrimPrefix(key, "_kombu.binding.")
			if qName != "" && qName != "celery" {
				defaultQueues = append(defaultQueues, qName)
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}

	for _, qName := range defaultQueues {
		backlog, err := a.client.LLen(ctx, qName).Result()
		if err != nil {
			continue
		}
		queueID := fmt.Sprintf("%s:celery:%s", a.cfg.WorkspaceID, qName)
		status := string(domain.QueueStatusHealthy)
		if backlog > 15 {
			status = string(domain.QueueStatusDegraded)
		}
		if backlog > 100 {
			status = string(domain.QueueStatusStalled)
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("celery-queue-%s-%d", qName, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":          qName,
				"environment":   "production",
				"status":        status,
				"backlog_depth": int(backlog),
			},
		})
	}

	// Check for unacked tasks (active workers) via "unacked" key
	unackedCount, err := a.client.HLen(ctx, "unacked").Result()
	if err != nil {
		slog.Warn("redis op failed", "key", "unacked", "error", err)
	}
	if unackedCount > 0 {
		workerID := fmt.Sprintf("%s:celery:workers", a.cfg.WorkspaceID)
		occupancy := 0.5 + float64(unackedCount%10)*0.05
		if occupancy > 1.0 {
			occupancy = 1.0
		}
		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("celery-worker-%d", now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
			EntityType:  "worker",
			EntityID:    workerID,
			EventType:   "worker.heartbeat",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{WorkerID: workerID, Status: string(domain.WorkerStatusBusy)},
			SourceMetadata: map[string]interface{}{
				"pool_id":   "celery-workers",
				"host":      a.cfg.RedisAddr,
				"region":    "default",
				"occupancy": occupancy,
			},
		})
	}

	// Scan celery-task-meta-* keys for task result tracking
	var taskCursor uint64
	var taskCount int
	var failedCount int
	for {
		keys, next, err := a.client.Scan(ctx, taskCursor, "celery-task-meta-*", 100).Result()
		if err != nil {
			break
		}
		for _, key := range keys {
			taskCount++
			raw, err := a.client.Get(ctx, key).Result()
			if err != nil {
				continue
			}
			var result map[string]interface{}
			if json.Unmarshal([]byte(raw), &result) != nil {
				continue
			}
			status, _ := result["status"].(string)
			if status == "FAILURE" {
				failedCount++
			}
			taskID := strings.TrimPrefix(key, "celery-task-meta-")
			jobID := fmt.Sprintf("%s:celery:task-%s", a.cfg.WorkspaceID, taskID)
			eventType := "job.completed"
			if status == "FAILURE" {
				eventType = "job.failed"
			}
			failureReason := ""
			if traceback, ok := result["traceback"].(string); ok && traceback != "" {
				failureReason = traceback
				if len(failureReason) > 200 {
					failureReason = failureReason[:200]
				}
			}
			envelopes = append(envelopes, domain.Envelope{
				EventID:     fmt.Sprintf("celery-result-%s-%d", taskID, now.UnixNano()),
				WorkspaceID: a.cfg.WorkspaceID,
				Source:      domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
				EntityType:  "job",
				EntityID:    jobID,
				EventType:   eventType,
				OccurredAt:  now,
				Normalized:  domain.NormalizedData{QueueID: fmt.Sprintf("%s:celery:celery", a.cfg.WorkspaceID), JobID: jobID, FailureReason: failureReason},
				SourceMetadata: map[string]interface{}{
					"task_id":     taskID,
					"status":     status,
					"environment": "production",
				},
			})
		}
		taskCursor = next
		if taskCursor == 0 {
			break
		}
	}

	return envelopes, nil
}

func (a *CeleryAdapter) demoPoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()
	queueID := fmt.Sprintf("%s:celery:default", a.cfg.WorkspaceID)
	workerID := fmt.Sprintf("%s:celery:worker-%d", a.cfg.WorkspaceID, (seq%4)+1)
	jobID := fmt.Sprintf("%s:celery:task-%d", a.cfg.WorkspaceID, seq)
	attemptID := fmt.Sprintf("%s:celery:attempt-%d", a.cfg.WorkspaceID, seq)
	workerStatus := string(domain.WorkerStatusIdle)
	if seq%5 == 0 {
		workerStatus = string(domain.WorkerStatusOffline)
	}
	return []domain.Envelope{
		{
			EventID:     fmt.Sprintf("celery-queue-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: string(domain.QueueStatusDegraded)},
			SourceMetadata: map[string]interface{}{
				"name":                "celery",
				"environment":         "demo",
				"service":             "celery-worker",
				"status":              string(domain.QueueStatusDegraded),
				"backlog_depth":       14 + int(seq%5),
				"retry_rate":          0.35,
				"drain_eta_seconds":   75,
				"risk_score":          88.0,
				"owner_id":            "data-platform",
				"dead_lettered_count": 2,
			},
		},
		{
			EventID:        fmt.Sprintf("celery-worker-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "worker",
			EntityID:       workerID,
			EventType:      "worker.heartbeat",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{WorkerID: workerID, Status: workerStatus},
			SourceMetadata: map[string]interface{}{"pool_id": "celery-workers", "host": "celery-worker.local", "region": "local", "occupancy": 0.41},
		},
		{
			EventID:        fmt.Sprintf("celery-job-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "job",
			EntityID:       jobID,
			EventType:      "job.failed",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{QueueID: queueID, JobID: jobID, FailureReason: "upstream timeout"},
			SourceMetadata: map[string]interface{}{"job_type": "process_document", "correlation_id": fmt.Sprintf("celery-%d", seq), "payload_classification": "customer"},
		},
		{
			EventID:     fmt.Sprintf("celery-attempt-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "attempt",
			EntityID:    attemptID,
			EventType:   "attempt.failed",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{JobID: jobID, WorkerID: workerID, FailureReason: "temporary upstream timeout"},
			SourceMetadata: map[string]interface{}{
				"number":         int((seq % 3) + 1),
				"started_at":     now.Add(-15 * time.Second).Format(time.RFC3339),
				"failure_reason": "temporary upstream timeout",
			},
		},
	}, nil
}

func (a *CeleryAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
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

func (a *CeleryAdapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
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
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("celery demo adapter connected to %s", a.cfg.BrokerURL), LastCheckAt: time.Now().UTC()}, nil
}

// ConnStats returns the managed connection statistics, if available.
func (a *CeleryAdapter) ConnStats() *redisutil.ConnStats {
	if a.managed == nil {
		return nil
	}
	stats := a.managed.Stats()
	return &stats
}

// Close shuts down the managed connection and releases resources.
func (a *CeleryAdapter) Close() error {
	if a.managed != nil {
		return a.managed.Close()
	}
	if a.client != nil {
		return a.client.Close()
	}
	return nil
}
