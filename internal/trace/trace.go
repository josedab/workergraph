// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package trace provides distributed transaction tracing across queue systems.
package trace

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// TraceSpan represents a single job's execution within a cross-queue transaction.
type TraceSpan struct {
	JobID       string        `json:"job_id"`
	QueueID     string        `json:"queue_id"`
	QueueName   string        `json:"queue_name"`
	JobType     string        `json:"job_type"`
	Status      string        `json:"status"`
	StartTime   time.Time     `json:"start_time"`
	EndTime     time.Time     `json:"end_time"`
	Duration    time.Duration `json:"duration"`
	AttemptCount int          `json:"attempt_count"`
}

// Transaction represents a complete cross-queue transaction traced by correlation ID.
type Transaction struct {
	CorrelationID string        `json:"correlation_id"`
	Spans         []TraceSpan   `json:"spans"`
	TotalDuration time.Duration `json:"total_duration"`
	StartTime     time.Time     `json:"start_time"`
	EndTime       time.Time     `json:"end_time"`
	Status        string        `json:"status"`
	QueueCount    int           `json:"queue_count"`
	Bottleneck    *Bottleneck   `json:"bottleneck,omitempty"`
	StageBreakdown []StageLatency `json:"stage_breakdown"`
}

// Bottleneck identifies the slowest stage in a transaction.
type Bottleneck struct {
	QueueID     string        `json:"queue_id"`
	QueueName   string        `json:"queue_name"`
	Duration    time.Duration `json:"duration"`
	Percentage  float64       `json:"percentage"`
	Score       float64       `json:"score"`
}

// StageLatency represents per-stage timing breakdown.
type StageLatency struct {
	QueueID      string        `json:"queue_id"`
	QueueName    string        `json:"queue_name"`
	Duration     time.Duration `json:"duration"`
	WaitTime     time.Duration `json:"wait_time"`
	ProcessTime  time.Duration `json:"process_time"`
	Percentage   float64       `json:"percentage"`
	IsCriticalPath bool        `json:"is_critical_path"`
}

// Assembler links jobs across queues by correlation ID to build transactions.
type Assembler struct {
	mu         sync.RWMutex
	jobs       store.JobStore
	queues     store.QueueStore
	attempts   store.AttemptStore
	traceCache map[string]*Transaction
}

// NewAssembler creates a trace assembler.
func NewAssembler(jobs store.JobStore, queues store.QueueStore, attempts store.AttemptStore) *Assembler {
	return &Assembler{
		jobs:       jobs,
		queues:     queues,
		attempts:   attempts,
		traceCache: make(map[string]*Transaction),
	}
}

// AssembleTrace builds a transaction trace from a correlation ID.
func (a *Assembler) AssembleTrace(ctx context.Context, correlationID string) (*Transaction, error) {
	if correlationID == "" {
		return nil, fmt.Errorf("trace: correlation ID is required")
	}

	// Check cache
	a.mu.RLock()
	if cached, ok := a.traceCache[correlationID]; ok {
		a.mu.RUnlock()
		return cached, nil
	}
	a.mu.RUnlock()

	// Find all jobs with this correlation ID
	jobs, err := a.jobs.ListJobs(ctx, domain.JobFilters{CorrelationID: correlationID})
	if err != nil {
		return nil, fmt.Errorf("trace: list jobs: %w", err)
	}
	if len(jobs) == 0 {
		return nil, fmt.Errorf("trace: no jobs found for correlation ID %q", correlationID)
	}

	// Build queue name map
	queueNames := make(map[string]string)
	if a.queues != nil {
		queues, err := a.queues.ListQueues(ctx, domain.QueueFilters{})
		if err != nil {
			slog.Error("trace: failed to list queues for name map", "error", err)
		}
		for _, q := range queues {
			queueNames[q.ID] = q.Name
		}
	}

	// Build spans from jobs
	spans := make([]TraceSpan, 0, len(jobs))
	for _, job := range jobs {
		span := TraceSpan{
			JobID:     job.ID,
			QueueID:   job.QueueID,
			QueueName: queueNames[job.QueueID],
			JobType:   job.JobType,
			Status:    string(job.Status),
			StartTime: job.CreatedAt,
			EndTime:   job.UpdatedAt,
		}
		if !span.EndTime.IsZero() && !span.StartTime.IsZero() {
			span.Duration = span.EndTime.Sub(span.StartTime)
		}

		// Count attempts
		if a.attempts != nil {
			attempts, err := a.attempts.ListAttempts(ctx, domain.JobFilters{JobID: job.ID})
			if err != nil {
				slog.Error("trace: failed to list attempts", "job_id", job.ID, "error", err)
			}
			span.AttemptCount = len(attempts)
		}

		spans = append(spans, span)
	}

	// Sort by start time
	sort.Slice(spans, func(i, j int) bool { return spans[i].StartTime.Before(spans[j].StartTime) })

	txn := &Transaction{
		CorrelationID: correlationID,
		Spans:         spans,
		Status:        computeTransactionStatus(spans),
	}

	if len(spans) > 0 {
		txn.StartTime = spans[0].StartTime
		txn.EndTime = spans[len(spans)-1].EndTime
		if !txn.EndTime.IsZero() && !txn.StartTime.IsZero() {
			txn.TotalDuration = txn.EndTime.Sub(txn.StartTime)
		}
	}

	// Count unique queues
	uniqueQueues := make(map[string]bool)
	for _, s := range spans {
		uniqueQueues[s.QueueID] = true
	}
	txn.QueueCount = len(uniqueQueues)

	// Compute stage breakdown and bottleneck
	txn.StageBreakdown = computeStageBreakdown(spans, txn.TotalDuration)
	txn.Bottleneck = findBottleneck(txn.StageBreakdown)

	// Cache the result
	a.mu.Lock()
	a.traceCache[correlationID] = txn
	a.mu.Unlock()

	return txn, nil
}

// ListTraces finds all unique correlation IDs with cross-queue transactions.
func (a *Assembler) ListTraces(ctx context.Context, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 50
	}

	allJobs, err := a.jobs.ListJobs(ctx, domain.JobFilters{})
	if err != nil {
		return nil, fmt.Errorf("trace: list jobs: %w", err)
	}

	// Find correlation IDs that span multiple queues
	correlationQueues := make(map[string]map[string]bool)
	for _, job := range allJobs {
		if job.CorrelationID == "" {
			continue
		}
		if correlationQueues[job.CorrelationID] == nil {
			correlationQueues[job.CorrelationID] = make(map[string]bool)
		}
		correlationQueues[job.CorrelationID][job.QueueID] = true
	}

	var crossQueue []string
	for corrID, queues := range correlationQueues {
		if len(queues) >= 2 {
			crossQueue = append(crossQueue, corrID)
		}
	}

	sort.Strings(crossQueue)
	if len(crossQueue) > limit {
		crossQueue = crossQueue[:limit]
	}
	return crossQueue, nil
}

// ClearCache removes cached traces.
func (a *Assembler) ClearCache() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.traceCache = make(map[string]*Transaction)
}

func computeTransactionStatus(spans []TraceSpan) string {
	hasFailed := false
	hasRunning := false
	for _, s := range spans {
		switch s.Status {
		case string(domain.JobStatusFailed), string(domain.JobStatusDeadLettered):
			hasFailed = true
		case string(domain.JobStatusRunning), string(domain.JobStatusPending):
			hasRunning = true
		}
	}
	if hasFailed {
		return "failed"
	}
	if hasRunning {
		return "in_progress"
	}
	return "completed"
}

func computeStageBreakdown(spans []TraceSpan, totalDuration time.Duration) []StageLatency {
	// Group spans by queue
	byQueue := make(map[string][]TraceSpan)
	for _, s := range spans {
		byQueue[s.QueueID] = append(byQueue[s.QueueID], s)
	}

	stages := make([]StageLatency, 0, len(byQueue))
	for queueID, qSpans := range byQueue {
		var totalQueueDuration time.Duration
		for _, s := range qSpans {
			totalQueueDuration += s.Duration
		}

		pct := 0.0
		if totalDuration > 0 {
			pct = float64(totalQueueDuration) / float64(totalDuration) * 100
		}

		stage := StageLatency{
			QueueID:     queueID,
			QueueName:   qSpans[0].QueueName,
			Duration:    totalQueueDuration,
			ProcessTime: totalQueueDuration,
			Percentage:  pct,
		}

		// Compute wait time (time between spans in same queue)
		if len(qSpans) > 1 {
			for i := 1; i < len(qSpans); i++ {
				if !qSpans[i].StartTime.IsZero() && !qSpans[i-1].EndTime.IsZero() {
					wait := qSpans[i].StartTime.Sub(qSpans[i-1].EndTime)
					if wait > 0 {
						stage.WaitTime += wait
					}
				}
			}
		}

		stages = append(stages, stage)
	}

	sort.Slice(stages, func(i, j int) bool { return stages[i].Duration > stages[j].Duration })

	// Mark critical path (longest stage)
	if len(stages) > 0 {
		stages[0].IsCriticalPath = true
	}

	return stages
}

func findBottleneck(stages []StageLatency) *Bottleneck {
	if len(stages) == 0 {
		return nil
	}

	// Bottleneck scoring: duration weight + retry count contribution
	var maxScore float64
	var bottleneckStage StageLatency

	for _, s := range stages {
		score := float64(s.Duration.Milliseconds())
		if s.WaitTime > 0 {
			score += float64(s.WaitTime.Milliseconds()) * 0.5
		}
		if score > maxScore {
			maxScore = score
			bottleneckStage = s
		}
	}

	return &Bottleneck{
		QueueID:    bottleneckStage.QueueID,
		QueueName:  bottleneckStage.QueueName,
		Duration:   bottleneckStage.Duration,
		Percentage: bottleneckStage.Percentage,
		Score:      maxScore,
	}
}
