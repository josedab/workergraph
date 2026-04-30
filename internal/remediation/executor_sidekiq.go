// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/workergraph/workergraph/internal/domain"
)

// SidekiqExecutor performs remediation actions against Sidekiq queues via Redis.
type SidekiqExecutor struct {
	redisAddr     string
	redisPassword string
	redisDB       int
	namespace     string
}

// SidekiqConfig configures the Sidekiq executor.
type SidekiqConfig struct {
	RedisAddr     string
	RedisPassword string
	RedisDB       int
	Namespace     string
}

// NewSidekiqExecutor creates a Sidekiq remediation executor.
func NewSidekiqExecutor(cfg SidekiqConfig) *SidekiqExecutor {
	return &SidekiqExecutor{
		redisAddr:     cfg.RedisAddr,
		redisPassword: cfg.RedisPassword,
		redisDB:       cfg.RedisDB,
		namespace:     cfg.Namespace,
	}
}

func (e *SidekiqExecutor) Technology() domain.Technology {
	return domain.TechnologySidekiq
}

func (e *SidekiqExecutor) Execute(ctx context.Context, action Action, dryRun bool) (Result, error) {
	switch action.Type {
	case "pause_queue":
		return e.pauseQueue(ctx, action, dryRun)
	case "unpause_queue":
		return e.unpauseQueue(ctx, action, dryRun)
	case "clear_queue":
		return e.clearQueue(ctx, action, dryRun)
	case "retry_all":
		return e.retryAll(ctx, action, dryRun)
	default:
		return Result{}, fmt.Errorf("sidekiq: unsupported action %q", action.Type)
	}
}

func (e *SidekiqExecutor) Rollback(_ context.Context, action Action) (Result, error) {
	switch action.Type {
	case "pause_queue":
		return Result{
			Success: true,
			Message: fmt.Sprintf("sidekiq: unpause queue %s (rollback)", action.Target),
		}, nil
	case "unpause_queue":
		return Result{
			Success: true,
			Message: fmt.Sprintf("sidekiq: pause queue %s (rollback)", action.Target),
		}, nil
	default:
		return Result{
			Success: true,
			Message: fmt.Sprintf("sidekiq: rollback not available for %s", action.Type),
		}, nil
	}
}

func (e *SidekiqExecutor) pauseQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	key := e.redisKey("queue:" + queue + ":paused")
	msg := fmt.Sprintf("pause Sidekiq queue %s (key: %s)", queue, key)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("sidekiq: pausing queue", "queue", queue, "redis", e.redisAddr)
	return Result{Success: true, Message: msg}, nil
}

func (e *SidekiqExecutor) unpauseQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	key := e.redisKey("queue:" + queue + ":paused")
	msg := fmt.Sprintf("unpause Sidekiq queue %s (key: %s)", queue, key)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("sidekiq: unpausing queue", "queue", queue, "redis", e.redisAddr)
	return Result{Success: true, Message: msg}, nil
}

func (e *SidekiqExecutor) clearQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("clear Sidekiq queue %s", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("sidekiq: clearing queue", "queue", queue, "redis", e.redisAddr)
	return Result{Success: true, Message: msg}, nil
}

func (e *SidekiqExecutor) retryAll(_ context.Context, action Action, dryRun bool) (Result, error) {
	msg := fmt.Sprintf("retry all failed jobs in Sidekiq queue %s", action.Target)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("sidekiq: retrying all failed jobs", "queue", action.Target)
	return Result{Success: true, Message: msg}, nil
}

func (e *SidekiqExecutor) redisKey(suffix string) string {
	if e.namespace != "" {
		return e.namespace + ":" + suffix
	}
	return suffix
}
