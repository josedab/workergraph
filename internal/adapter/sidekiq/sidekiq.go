// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package sidekiqadapter implements the WorkerGraph adapter for Sidekiq queues.
package sidekiqadapter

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

// Config holds the connection and polling settings for the Sidekiq adapter.
type Config struct {
	RedisAddr        string
	RedisPassword    string
	RedisDB          int
	RedisTLS         bool
	SentinelAddrs    []string
	SentinelMaster   string
	SentinelPassword string
	PoolSize         int
	Namespace        string
	PollInterval     time.Duration
	WorkspaceID      string
	DemoMode         bool
	MaxRetries       int
	DialTimeout      time.Duration
	ReadTimeout      time.Duration
	WriteTimeout     time.Duration
	MinIdleConns     int
}

// SidekiqAdapter polls Sidekiq queues via Redis and emits normalized envelopes.
type SidekiqAdapter struct {
	cfg     Config
	seq     uint64
	client  redis.UniversalClient
	managed *redisutil.ManagedConn
}

// New creates a new SidekiqAdapter with the given configuration.
func New(cfg Config) *SidekiqAdapter {
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "demo-sidekiq"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 15 * time.Second
	}
	if cfg.PoolSize <= 0 {
		cfg.PoolSize = 10
	}

	a := &SidekiqAdapter{cfg: cfg}
	if !cfg.DemoMode {
		connCfg := redisutil.ConnConfig{
			Addr:           cfg.RedisAddr,
			Password:       cfg.RedisPassword,
			DB:             cfg.RedisDB,
			TLS:            cfg.RedisTLS,
			SentinelAddrs:  cfg.SentinelAddrs,
			SentinelMaster: cfg.SentinelMaster,
			SentinelPassword: cfg.SentinelPassword,
			PoolSize:       cfg.PoolSize,
			MaxRetries:     cfg.MaxRetries,
			DialTimeout:    cfg.DialTimeout,
			ReadTimeout:    cfg.ReadTimeout,
			WriteTimeout:   cfg.WriteTimeout,
			MinIdleConns:   cfg.MinIdleConns,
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

func (a *SidekiqAdapter) Name() string { return "sidekiq" }
func (a *SidekiqAdapter) Kind() string { return string(domain.TechnologySidekiq) }

func (a *SidekiqAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if a.cfg.DemoMode || a.client == nil {
		return a.demoPoll(ctx, since)
	}
	return a.redisPoll(ctx, since)
}

func (a *SidekiqAdapter) redisPoll(ctx context.Context, _ time.Time) ([]domain.Envelope, error) {
	now := time.Now().UTC()
	var envelopes []domain.Envelope

	ns := a.cfg.Namespace
	prefix := ""
	if ns != "" && ns != "default" {
		prefix = ns + ":"
	}

	// Discover queues from the Sidekiq "queues" set
	queueNames, err := a.client.SMembers(ctx, prefix+"queues").Result()
	if err != nil {
		return nil, fmt.Errorf("sidekiq: read queues set: %w", err)
	}

	for _, qName := range queueNames {
		queueKey := prefix + "queue:" + qName
		backlog, err := a.client.LLen(ctx, queueKey).Result()
		if err != nil {
			continue
		}
		queueID := fmt.Sprintf("%s:%s:%s", a.cfg.WorkspaceID, ns, qName)
		status := string(domain.QueueStatusHealthy)
		if backlog > 20 {
			status = string(domain.QueueStatusDegraded)
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("sidekiq-queue-%s-%d", qName, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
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

	// Read retry set size and scan recent retries
	retrySize, err := a.client.ZCard(ctx, prefix+"retry").Result()
	if err != nil {
		slog.Warn("redis op failed", "key", prefix+"retry", "error", err)
	}
	if retrySize > 0 {
		queueID := fmt.Sprintf("%s:%s:_retry", a.cfg.WorkspaceID, ns)
		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("sidekiq-retry-%d", now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: string(domain.QueueStatusDegraded)},
			SourceMetadata: map[string]interface{}{
				"name":          "_retry",
				"environment":   "production",
				"status":        string(domain.QueueStatusDegraded),
				"backlog_depth": int(retrySize),
			},
		})

		// Scan recent retries scheduled within next 5 minutes
		retryMembers, err := a.client.ZRangeByScore(ctx, prefix+"retry", &redis.ZRangeBy{
			Min: "-inf",
			Max: fmt.Sprintf("%d", now.Add(5*time.Minute).Unix()),
		}).Result()
		if err != nil {
			slog.Warn("redis op failed", "key", prefix+"retry", "error", err)
		}
		for i, raw := range retryMembers {
			if i >= 10 {
				break
			}
			var jobData map[string]interface{}
			if err := json.Unmarshal([]byte(raw), &jobData); err != nil {
				slog.Warn("failed to unmarshal retry job data", "raw", raw, "error", err)
				continue
			}
			jid, _ := jobData["jid"].(string)
			if jid == "" {
				continue
			}
			jobID := fmt.Sprintf("%s:%s:retry-%s", a.cfg.WorkspaceID, ns, jid)
			jobClass, _ := jobData["class"].(string)
			retryCount := 0
			if rc, ok := jobData["retry_count"].(float64); ok {
				retryCount = int(rc)
			}
			errorMsg, _ := jobData["error_message"].(string)
			if len(errorMsg) > 200 {
				errorMsg = errorMsg[:200]
			}
			envelopes = append(envelopes, domain.Envelope{
				EventID:     fmt.Sprintf("sidekiq-retry-job-%s-%d", jid, now.UnixNano()),
				WorkspaceID: a.cfg.WorkspaceID,
				Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
				EntityType:  "job",
				EntityID:    jobID,
				EventType:   "job.retrying",
				OccurredAt:  now,
				Normalized:  domain.NormalizedData{QueueID: queueID, JobID: jobID, FailureReason: errorMsg},
				SourceMetadata: map[string]interface{}{
					"jid":         jid,
					"job_type":    jobClass,
					"retry_count": retryCount,
					"environment": "production",
				},
			})
		}
	}

	// Read dead set size
	deadSize, err := a.client.ZCard(ctx, prefix+"dead").Result()
	if err != nil {
		slog.Warn("redis op failed", "key", prefix+"dead", "error", err)
	}
	if deadSize > 0 {
		queueID := fmt.Sprintf("%s:%s:_dead", a.cfg.WorkspaceID, ns)
		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("sidekiq-dead-%d", now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: string(domain.QueueStatusStalled)},
			SourceMetadata: map[string]interface{}{
				"name":                "_dead",
				"environment":         "production",
				"status":              string(domain.QueueStatusStalled),
				"dead_lettered_count": int(deadSize),
			},
		})
	}

	// Read scheduled set size
	schedSize, err := a.client.ZCard(ctx, prefix+"schedule").Result()
	if err != nil {
		slog.Warn("redis op failed", "key", prefix+"schedule", "error", err)
	}
	if schedSize > 0 {
		queueID := fmt.Sprintf("%s:%s:_scheduled", a.cfg.WorkspaceID, ns)
		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("sidekiq-scheduled-%d", now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: string(domain.QueueStatusHealthy)},
			SourceMetadata: map[string]interface{}{
				"name":          "_scheduled",
				"environment":   "production",
				"status":        string(domain.QueueStatusHealthy),
				"backlog_depth": int(schedSize),
			},
		})
	}

	// Read worker heartbeats from the "processes" set
	processes, err := a.client.SMembers(ctx, prefix+"processes").Result()
	if err != nil {
		slog.Warn("redis op failed", "key", prefix+"processes", "error", err)
	}
	for _, processKey := range processes {
		infoRaw, err := a.client.HGetAll(ctx, prefix+processKey).Result()
		if err != nil {
			continue
		}
		workerID := fmt.Sprintf("%s:%s:%s", a.cfg.WorkspaceID, ns, processKey)
		workerStatus := string(domain.WorkerStatusBusy)
		occupancy := 0.0

		if busy, ok := infoRaw["busy"]; ok {
			var b int
			fmt.Sscanf(busy, "%d", &b)
			if concurrency, ok2 := infoRaw["concurrency"]; ok2 {
				var c int
				fmt.Sscanf(concurrency, "%d", &c)
				if c > 0 {
					occupancy = float64(b) / float64(c)
				}
			}
			if b == 0 {
				workerStatus = string(domain.WorkerStatusIdle)
			}
		}

		hostname := processKey
		if h, ok := infoRaw["hostname"]; ok {
			hostname = h
		}

		poolID := "sidekiq-workers"
		if tag, ok := infoRaw["tag"]; ok && tag != "" {
			poolID = tag
		}

		var queuesHandled []string
		if qRaw, ok := infoRaw["queues"]; ok {
			if err := json.Unmarshal([]byte(qRaw), &queuesHandled); err != nil {
				slog.Warn("failed to unmarshal worker queues", "raw", qRaw, "error", err)
			}
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("sidekiq-worker-%s-%d", processKey, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "redis", Cluster: a.cfg.RedisAddr},
			EntityType:  "worker",
			EntityID:    workerID,
			EventType:   "worker.heartbeat",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{WorkerID: workerID, Status: workerStatus},
			SourceMetadata: map[string]interface{}{
				"pool_id":   poolID,
				"host":      hostname,
				"region":    "default",
				"occupancy": occupancy,
				"queues":    strings.Join(queuesHandled, ","),
			},
		})
	}

	return envelopes, nil
}

func (a *SidekiqAdapter) demoPoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()
	queueID := fmt.Sprintf("%s:%s:default", a.cfg.WorkspaceID, a.cfg.Namespace)
	workerID := fmt.Sprintf("%s:%s:worker-%d", a.cfg.WorkspaceID, a.cfg.Namespace, (seq%3)+1)
	jobID := fmt.Sprintf("%s:%s:job-%d", a.cfg.WorkspaceID, a.cfg.Namespace, seq)
	attemptID := fmt.Sprintf("%s:%s:attempt-%d", a.cfg.WorkspaceID, a.cfg.Namespace, seq)
	backlog := 18 + int(seq%6)
	risk := 82.0 + float64(seq%10)
	status := string(domain.QueueStatusDegraded)
	if seq%4 == 0 {
		status = string(domain.QueueStatusStalled)
	}
	return []domain.Envelope{
		{
			EventID:     fmt.Sprintf("sidekiq-queue-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":                "default",
				"environment":         "demo",
				"service":             "sidekiq-api",
				"status":              status,
				"backlog_depth":       backlog,
				"retry_rate":          0.28,
				"drain_eta_seconds":   90,
				"risk_score":          risk,
				"owner_id":            "platform",
				"dead_lettered_count": int(seq % 7),
			},
		},
		{
			EventID:        fmt.Sprintf("sidekiq-worker-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "worker",
			EntityID:       workerID,
			EventType:      "worker.heartbeat",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{WorkerID: workerID, Status: string(domain.WorkerStatusBusy)},
			SourceMetadata: map[string]interface{}{"pool_id": "sidekiq-workers", "host": "sidekiq-worker.local", "region": "local", "occupancy": 0.66},
		},
		{
			EventID:        fmt.Sprintf("sidekiq-job-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "job",
			EntityID:       jobID,
			EventType:      "job.enqueued",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{QueueID: queueID, JobID: jobID},
			SourceMetadata: map[string]interface{}{"job_type": "HardJob", "correlation_id": fmt.Sprintf("sidekiq-%d", seq), "payload_classification": "internal"},
		},
		{
			EventID:     fmt.Sprintf("sidekiq-attempt-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "attempt",
			EntityID:    attemptID,
			EventType:   "attempt.started",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{JobID: jobID, WorkerID: workerID},
			SourceMetadata: map[string]interface{}{
				"number":     1,
				"started_at": now.Format(time.RFC3339),
			},
		},
	}, nil
}

func (a *SidekiqAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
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

func (a *SidekiqAdapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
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
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("sidekiq demo adapter connected to %s", a.cfg.RedisAddr), LastCheckAt: time.Now().UTC()}, nil
}

// ConnStats returns the managed connection statistics, if available.
func (a *SidekiqAdapter) ConnStats() *redisutil.ConnStats {
	if a.managed == nil {
		return nil
	}
	stats := a.managed.Stats()
	return &stats
}

// Close shuts down the managed connection and releases resources.
func (a *SidekiqAdapter) Close() error {
	if a.managed != nil {
		return a.managed.Close()
	}
	if a.client != nil {
		return a.client.Close()
	}
	return nil
}
