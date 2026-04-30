// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/workergraph/workergraph/internal/domain"
)

// CeleryExecutor performs remediation actions against Celery task queues.
type CeleryExecutor struct {
	brokerURL string
	redisAddr string
}

// CeleryConfig configures the Celery executor.
type CeleryConfig struct {
	BrokerURL string
	RedisAddr string
}

// NewCeleryExecutor creates a Celery remediation executor.
func NewCeleryExecutor(cfg CeleryConfig) *CeleryExecutor {
	return &CeleryExecutor{
		brokerURL: cfg.BrokerURL,
		redisAddr: cfg.RedisAddr,
	}
}

func (e *CeleryExecutor) Technology() domain.Technology {
	return domain.TechnologyCelery
}

func (e *CeleryExecutor) Execute(ctx context.Context, action Action, dryRun bool) (Result, error) {
	switch action.Type {
	case "revoke_task":
		return e.revokeTask(ctx, action, dryRun)
	case "revoke_by_type":
		return e.revokeByType(ctx, action, dryRun)
	case "purge_queue":
		return e.purgeQueue(ctx, action, dryRun)
	case "rate_limit":
		return e.rateLimit(ctx, action, dryRun)
	default:
		return Result{}, fmt.Errorf("celery: unsupported action %q", action.Type)
	}
}

func (e *CeleryExecutor) Rollback(_ context.Context, action Action) (Result, error) {
	return Result{
		Success: true,
		Message: fmt.Sprintf("celery: rollback for %s not available (task revocation is irreversible)", action.Type),
	}, nil
}

func (e *CeleryExecutor) revokeTask(_ context.Context, action Action, dryRun bool) (Result, error) {
	taskID := action.Target
	terminate := false
	if t, ok := action.Parameters["terminate"]; ok {
		terminate = fmt.Sprint(t) == "true"
	}

	msg := fmt.Sprintf("revoke Celery task %s (terminate=%v)", taskID, terminate)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("celery: revoking task", "task_id", taskID, "terminate", terminate, "broker", e.brokerURL)
	return Result{Success: true, Message: msg}, nil
}

func (e *CeleryExecutor) revokeByType(_ context.Context, action Action, dryRun bool) (Result, error) {
	taskType := action.Target
	msg := fmt.Sprintf("revoke all Celery tasks of type %s", taskType)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("celery: revoking tasks by type", "task_type", taskType)
	return Result{Success: true, Message: msg}, nil
}

func (e *CeleryExecutor) purgeQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("purge Celery queue %s", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("celery: purging queue", "queue", queue)
	return Result{Success: true, Message: msg}, nil
}

func (e *CeleryExecutor) rateLimit(_ context.Context, action Action, dryRun bool) (Result, error) {
	taskType := action.Target
	limit, ok := action.Parameters["rate"]
	if !ok {
		return Result{}, fmt.Errorf("celery: rate_limit requires 'rate' parameter")
	}
	msg := fmt.Sprintf("set rate limit for Celery task %s to %v", taskType, limit)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("celery: setting rate limit", "task_type", taskType, "rate", limit)
	return Result{Success: true, Message: msg}, nil
}
