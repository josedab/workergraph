// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// DriftStatus indicates the type of drift detected.
type DriftStatus string

const (
	DriftStatusOK              DriftStatus = "ok"
	DriftStatusConcurrencyDrift DriftStatus = "concurrency_drift"
	DriftStatusMissingWorker   DriftStatus = "missing_worker"
	DriftStatusExtraQueue      DriftStatus = "extra_queue"
	DriftStatusMissingQueue    DriftStatus = "missing_queue"
	DriftStatusPolicyViolation DriftStatus = "policy_violation"
	DriftStatusStatusDrift     DriftStatus = "status_drift"
)

// BaselineQueue defines expected queue configuration.
type BaselineQueue struct {
	Name              string   `yaml:"name" json:"name"`
	Technology        string   `yaml:"technology" json:"technology"`
	Environment       string   `yaml:"environment" json:"environment"`
	ExpectedWorkers   int      `yaml:"expected_workers" json:"expected_workers"`
	MaxBacklogDepth   int      `yaml:"max_backlog_depth" json:"max_backlog_depth"`
	MaxRetryRate      float64  `yaml:"max_retry_rate" json:"max_retry_rate"`
	AllowedStatuses   []string `yaml:"allowed_statuses" json:"allowed_statuses"`
}

// BaselineConfig defines the expected system configuration.
type BaselineConfig struct {
	Version     string          `yaml:"version" json:"version"`
	Environment string          `yaml:"environment" json:"environment"`
	Queues      []BaselineQueue `yaml:"queues" json:"queues"`
}

// DriftResult represents a single configuration drift finding.
type DriftResult struct {
	QueueName    string      `json:"queue_name"`
	DriftType    DriftStatus `json:"drift_type"`
	Expected     string      `json:"expected"`
	Actual       string      `json:"actual"`
	Severity     string      `json:"severity"`
	DetectedAt   time.Time   `json:"detected_at"`
}

// DriftReport is the complete drift analysis output.
type DriftReport struct {
	Baseline     string        `json:"baseline"`
	Environment  string        `json:"environment"`
	TotalQueues  int           `json:"total_queues"`
	DriftCount   int           `json:"drift_count"`
	Results      []DriftResult `json:"results"`
	CheckedAt    time.Time     `json:"checked_at"`
	OverallStatus DriftStatus  `json:"overall_status"`
}

// DriftEngine compares live adapter snapshots against baseline configurations.
type DriftEngine struct {
	queues   store.QueueStore
	workers  store.WorkerStore
	baseline *BaselineConfig
}

// NewDriftEngine creates a drift engine with the given baseline.
func NewDriftEngine(queues store.QueueStore, workers store.WorkerStore, baseline *BaselineConfig) *DriftEngine {
	return &DriftEngine{
		queues:   queues,
		workers:  workers,
		baseline: baseline,
	}
}

// SetBaseline updates the baseline configuration.
func (e *DriftEngine) SetBaseline(baseline *BaselineConfig) {
	e.baseline = baseline
}

// Check performs a drift analysis comparing live state against the baseline.
func (e *DriftEngine) Check(ctx context.Context) (*DriftReport, error) {
	if e.baseline == nil {
		return nil, fmt.Errorf("drift: no baseline configured")
	}
	if e.queues == nil {
		return nil, fmt.Errorf("drift: queue store is nil")
	}

	liveQueues, err := e.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("drift: list queues: %w", err)
	}

	liveWorkers, err := e.workers.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		return nil, fmt.Errorf("drift: list workers: %w", err)
	}

	// Build lookup maps
	liveQueueMap := make(map[string]domain.Queue, len(liveQueues))
	for _, q := range liveQueues {
		liveQueueMap[q.Name] = q
	}
	workersByQueue := make(map[string]int)
	for _, w := range liveWorkers {
		workersByQueue[w.PoolID]++
	}

	results := make([]DriftResult, 0)
	now := time.Now().UTC()

	// Check each baseline queue
	for _, bq := range e.baseline.Queues {
		lq, exists := liveQueueMap[bq.Name]
		if !exists {
			results = append(results, DriftResult{
				QueueName:  bq.Name,
				DriftType:  DriftStatusMissingQueue,
				Expected:   bq.Name,
				Actual:     "(not found)",
				Severity:   "high",
				DetectedAt: now,
			})
			continue
		}
		delete(liveQueueMap, bq.Name)

		// Check worker concurrency
		if bq.ExpectedWorkers > 0 {
			actualWorkers := workersByQueue[lq.ID]
			if actualWorkers != bq.ExpectedWorkers {
				results = append(results, DriftResult{
					QueueName:  bq.Name,
					DriftType:  DriftStatusConcurrencyDrift,
					Expected:   fmt.Sprintf("%d workers", bq.ExpectedWorkers),
					Actual:     fmt.Sprintf("%d workers", actualWorkers),
					Severity:   severityForConcurrencyDrift(bq.ExpectedWorkers, actualWorkers),
					DetectedAt: now,
				})
			}
		}

		// Check retry rate policy
		if bq.MaxRetryRate > 0 && lq.RetryRate > bq.MaxRetryRate {
			results = append(results, DriftResult{
				QueueName:  bq.Name,
				DriftType:  DriftStatusPolicyViolation,
				Expected:   fmt.Sprintf("retry_rate <= %.2f", bq.MaxRetryRate),
				Actual:     fmt.Sprintf("retry_rate = %.2f", lq.RetryRate),
				Severity:   "medium",
				DetectedAt: now,
			})
		}

		// Check backlog depth policy
		if bq.MaxBacklogDepth > 0 && lq.BacklogDepth > bq.MaxBacklogDepth {
			results = append(results, DriftResult{
				QueueName:  bq.Name,
				DriftType:  DriftStatusPolicyViolation,
				Expected:   fmt.Sprintf("backlog_depth <= %d", bq.MaxBacklogDepth),
				Actual:     fmt.Sprintf("backlog_depth = %d", lq.BacklogDepth),
				Severity:   "medium",
				DetectedAt: now,
			})
		}

		// Check allowed statuses
		if len(bq.AllowedStatuses) > 0 {
			statusAllowed := false
			for _, s := range bq.AllowedStatuses {
				if strings.EqualFold(string(lq.Status), s) {
					statusAllowed = true
					break
				}
			}
			if !statusAllowed {
				results = append(results, DriftResult{
					QueueName:  bq.Name,
					DriftType:  DriftStatusStatusDrift,
					Expected:   fmt.Sprintf("status in [%s]", strings.Join(bq.AllowedStatuses, ",")),
					Actual:     fmt.Sprintf("status = %s", lq.Status),
					Severity:   "high",
					DetectedAt: now,
				})
			}
		}
	}

	// Check for extra queues not in baseline
	for name := range liveQueueMap {
		results = append(results, DriftResult{
			QueueName:  name,
			DriftType:  DriftStatusExtraQueue,
			Expected:   "(not in baseline)",
			Actual:     name,
			Severity:   "low",
			DetectedAt: now,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		return severityOrder(results[i].Severity) < severityOrder(results[j].Severity)
	})

	overallStatus := DriftStatusOK
	if len(results) > 0 {
		overallStatus = results[0].DriftType
	}

	return &DriftReport{
		Baseline:      e.baseline.Version,
		Environment:   e.baseline.Environment,
		TotalQueues:   len(e.baseline.Queues),
		DriftCount:    len(results),
		Results:       results,
		CheckedAt:     now,
		OverallStatus: overallStatus,
	}, nil
}

// RunBackground starts periodic drift checking.
func (e *DriftEngine) RunBackground(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			report, err := e.Check(ctx)
			if err != nil {
				slog.Error("drift: check failed", "error", err)
				continue
			}
			if report.DriftCount > 0 {
				slog.Warn("drift: configuration drift detected",
					"drift_count", report.DriftCount,
					"environment", report.Environment,
				)
			}
		}
	}
}

func severityForConcurrencyDrift(expected, actual int) string {
	if actual == 0 {
		return "critical"
	}
	ratio := float64(actual) / float64(expected)
	if ratio < 0.5 || ratio > 2.0 {
		return "high"
	}
	return "medium"
}

func severityOrder(s string) int {
	switch s {
	case "critical":
		return 0
	case "high":
		return 1
	case "medium":
		return 2
	case "low":
		return 3
	default:
		return 4
	}
}
