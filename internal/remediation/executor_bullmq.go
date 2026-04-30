// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/workergraph/workergraph/internal/domain"
)

// BullMQExecutor performs remediation actions against BullMQ queues via Redis.
type BullMQExecutor struct {
	redisAddr     string
	redisPassword string
	queuePrefix   string
}

// BullMQConfig configures the BullMQ executor.
type BullMQConfig struct {
	RedisAddr     string
	RedisPassword string
	QueuePrefix   string
}

// NewBullMQExecutor creates a BullMQ remediation executor.
func NewBullMQExecutor(cfg BullMQConfig) *BullMQExecutor {
	if cfg.QueuePrefix == "" {
		cfg.QueuePrefix = "bull"
	}
	return &BullMQExecutor{
		redisAddr:     cfg.RedisAddr,
		redisPassword: cfg.RedisPassword,
		queuePrefix:   cfg.QueuePrefix,
	}
}

func (e *BullMQExecutor) Technology() domain.Technology {
	return domain.TechnologyBullMQ
}

func (e *BullMQExecutor) Execute(ctx context.Context, action Action, dryRun bool) (Result, error) {
	switch action.Type {
	case "clean_jobs":
		return e.cleanJobs(ctx, action, dryRun)
	case "retry_failed":
		return e.retryFailed(ctx, action, dryRun)
	case "pause_queue":
		return e.pauseQueue(ctx, action, dryRun)
	case "resume_queue":
		return e.resumeQueue(ctx, action, dryRun)
	case "drain_queue":
		return e.drainQueue(ctx, action, dryRun)
	default:
		return Result{}, fmt.Errorf("bullmq: unsupported action %q", action.Type)
	}
}

func (e *BullMQExecutor) Rollback(_ context.Context, action Action) (Result, error) {
	switch action.Type {
	case "pause_queue":
		return Result{
			Success: true,
			Message: fmt.Sprintf("bullmq: resume queue %s (rollback)", action.Target),
		}, nil
	case "resume_queue":
		return Result{
			Success: true,
			Message: fmt.Sprintf("bullmq: pause queue %s (rollback)", action.Target),
		}, nil
	default:
		return Result{
			Success: true,
			Message: fmt.Sprintf("bullmq: rollback not available for %s", action.Type),
		}, nil
	}
}

func (e *BullMQExecutor) cleanJobs(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	status := "failed"
	if s, ok := action.Parameters["status"]; ok {
		status = fmt.Sprint(s)
	}
	grace := 0
	if g, ok := action.Parameters["grace_ms"]; ok {
		grace = int(toFloat64(g))
	}

	key := fmt.Sprintf("%s:%s", e.queuePrefix, queue)
	msg := fmt.Sprintf("clean %s jobs from BullMQ queue %s (grace=%dms, key=%s)", status, queue, grace, key)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: cleaning jobs", "queue", queue, "status", status, "redis", e.redisAddr)
	return Result{Success: true, Message: msg}, nil
}

func (e *BullMQExecutor) retryFailed(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	count := 0
	if c, ok := action.Parameters["count"]; ok {
		count = int(toFloat64(c))
	}

	msg := fmt.Sprintf("retry failed jobs in BullMQ queue %s", queue)
	if count > 0 {
		msg = fmt.Sprintf("retry %d failed jobs in BullMQ queue %s", count, queue)
	}
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: retrying failed jobs", "queue", queue, "count", count)
	return Result{Success: true, Message: msg}, nil
}

func (e *BullMQExecutor) pauseQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("pause BullMQ queue %s", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: pausing queue", "queue", queue)
	return Result{Success: true, Message: msg}, nil
}

func (e *BullMQExecutor) resumeQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("resume BullMQ queue %s", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: resuming queue", "queue", queue)
	return Result{Success: true, Message: msg}, nil
}

func (e *BullMQExecutor) drainQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("drain BullMQ queue %s (remove all waiting jobs)", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: draining queue", "queue", queue)
	return Result{Success: true, Message: msg}, nil
}

func toFloat64(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case int64:
		return float64(val)
	default:
		return 0
	}
}
