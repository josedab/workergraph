// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package slo implements service level objective tracking and burn-rate alerting.
package slo

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// Computer periodically computes SLI compliance from queue metrics.
type Computer struct {
	slos    store.SLOStore
	queues  store.QueueStore
	results map[string]domain.SLI
	budgets map[string]domain.ErrorBudget
}

// NewComputer creates a new SLO computer.
func NewComputer(slos store.SLOStore, queues store.QueueStore) *Computer {
	return &Computer{
		slos:    slos,
		queues:  queues,
		results: make(map[string]domain.SLI),
		budgets: make(map[string]domain.ErrorBudget),
	}
}

// Run starts the SLI computation loop. It blocks until the context is cancelled.
func (c *Computer) Run(ctx context.Context) error {
	if c.slos == nil {
		return errors.New("slo: store is nil")
	}

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := c.ComputeAll(ctx); err != nil {
				slog.Error("slo computation failed", "error", err)
			}
		}
	}
}

// ComputeAll evaluates all SLOs against current queue state.
func (c *Computer) ComputeAll(ctx context.Context) error {
	slos, err := c.slos.ListSLOs(ctx)
	if err != nil {
		return err
	}

	for _, s := range slos {
		sli, budget := c.evaluate(ctx, s)
		c.results[s.ID] = sli
		c.budgets[s.ID] = budget
	}
	return nil
}

func (c *Computer) evaluate(ctx context.Context, s domain.SLO) (domain.SLI, domain.ErrorBudget) {
	now := time.Now().UTC()
	queue, err := c.queues.GetQueue(ctx, s.QueueID)
	if err != nil {
		return domain.SLI{SLOID: s.ID, MeasuredAt: now}, domain.ErrorBudget{SLOID: s.ID, Status: "unknown", MeasuredAt: now}
	}

	var value float64
	switch s.Metric {
	case "retry_rate":
		value = queue.RetryRate
	case "backlog_depth":
		value = float64(queue.BacklogDepth)
	case "drain_eta_seconds":
		value = float64(queue.DrainETASeconds)
	case "risk_score":
		value = queue.RiskScore
	default:
		value = 0
	}

	compliant := value <= s.Target

	totalBudget := s.Target * 0.1
	if totalBudget <= 0 {
		totalBudget = 1.0
	}
	consumed := 0.0
	if !compliant {
		consumed = value - s.Target
	}
	remaining := totalBudget - consumed
	if remaining < 0 {
		remaining = 0
	}

	burnRate := 0.0
	if totalBudget > 0 {
		burnRate = consumed / totalBudget
	}

	status := domain.SLOStatus(remaining, totalBudget)

	sli := domain.SLI{
		SLOID:      s.ID,
		Value:      value,
		Target:     s.Target,
		Compliant:  compliant,
		Window:     s.Window,
		MeasuredAt: now,
	}

	budget := domain.ErrorBudget{
		SLOID:           s.ID,
		TotalBudget:     totalBudget,
		ConsumedBudget:  consumed,
		RemainingBudget: remaining,
		BurnRate:        burnRate,
		Status:          status,
		MeasuredAt:      now,
	}

	return sli, budget
}

// GetSLI returns the latest SLI for an SLO.
func (c *Computer) GetSLI(sloID string) (domain.SLI, bool) {
	sli, ok := c.results[sloID]
	return sli, ok
}

// GetErrorBudget returns the latest error budget for an SLO.
func (c *Computer) GetErrorBudget(sloID string) (domain.ErrorBudget, bool) {
	budget, ok := c.budgets[sloID]
	return budget, ok
}

// GetAllSLIs returns all computed SLIs.
func (c *Computer) GetAllSLIs() []domain.SLI {
	result := make([]domain.SLI, 0, len(c.results))
	for _, sli := range c.results {
		result = append(result, sli)
	}
	return result
}

// GetAllBudgets returns all computed error budgets.
func (c *Computer) GetAllBudgets() []domain.ErrorBudget {
	result := make([]domain.ErrorBudget, 0, len(c.budgets))
	for _, budget := range c.budgets {
		result = append(result, budget)
	}
	return result
}
