// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package trace

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// TransactionSLO defines a latency SLO for cross-queue transactions.
type TransactionSLO struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	MaxLatency  time.Duration `json:"max_latency"`
	QueuePath   []string      `json:"queue_path,omitempty"` // optional: specific queue sequence
	CreatedAt   time.Time     `json:"created_at"`
}

// SLOResult evaluates a transaction against a defined SLO.
type SLOResult struct {
	SLOID       string        `json:"slo_id"`
	SLOName     string        `json:"slo_name"`
	Met         bool          `json:"met"`
	MaxLatency  time.Duration `json:"max_latency"`
	Actual      time.Duration `json:"actual_latency"`
	Margin      time.Duration `json:"margin"` // positive = under budget, negative = over
	Percentage  float64       `json:"percentage_used"`
}

// TransactionFlow represents the end-to-end flow across queue systems.
type TransactionFlow struct {
	CorrelationID string           `json:"correlation_id"`
	Hops          []FlowHop        `json:"hops"`
	TotalLatency  time.Duration    `json:"total_latency"`
	TechStack     []string         `json:"tech_stack"`
	SLOResults    []SLOResult      `json:"slo_results,omitempty"`
	Status        string           `json:"status"`
}

// FlowHop represents one hop in a cross-queue transaction flow.
type FlowHop struct {
	Order        int           `json:"order"`
	QueueID      string        `json:"queue_id"`
	QueueName    string        `json:"queue_name"`
	Technology   string        `json:"technology"`
	JobID        string        `json:"job_id"`
	JobType      string        `json:"job_type"`
	EnqueuedAt   time.Time     `json:"enqueued_at"`
	StartedAt    time.Time     `json:"started_at"`
	CompletedAt  time.Time     `json:"completed_at"`
	WaitTime     time.Duration `json:"wait_time"`
	ProcessTime  time.Duration `json:"process_time"`
	HopLatency   time.Duration `json:"hop_latency"`
	Attempts     int           `json:"attempts"`
	Status       string        `json:"status"`
}

// LineageTracker provides enhanced cross-queue transaction lineage with
// payload inspection, timing analysis, and SLO tracking.
type LineageTracker struct {
	mu       sync.RWMutex
	jobs     store.JobStore
	queues   store.QueueStore
	attempts store.AttemptStore
	slos     map[string]*TransactionSLO
}

// NewLineageTracker creates a lineage tracker.
func NewLineageTracker(jobs store.JobStore, queues store.QueueStore, attempts store.AttemptStore) *LineageTracker {
	return &LineageTracker{
		jobs:     jobs,
		queues:   queues,
		attempts: attempts,
		slos:     make(map[string]*TransactionSLO),
	}
}

// AddSLO registers a transaction SLO.
func (lt *LineageTracker) AddSLO(slo TransactionSLO) {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	if slo.CreatedAt.IsZero() {
		slo.CreatedAt = time.Now().UTC()
	}
	lt.slos[slo.ID] = &slo
}

// RemoveSLO removes a transaction SLO.
func (lt *LineageTracker) RemoveSLO(id string) {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	delete(lt.slos, id)
}

// ListSLOs returns all registered transaction SLOs.
func (lt *LineageTracker) ListSLOs() []TransactionSLO {
	lt.mu.RLock()
	defer lt.mu.RUnlock()
	result := make([]TransactionSLO, 0, len(lt.slos))
	for _, s := range lt.slos {
		result = append(result, *s)
	}
	return result
}

// BuildFlow reconstructs the transaction flow using correlation IDs and timing analysis.
func (lt *LineageTracker) BuildFlow(ctx context.Context, correlationID string) (*TransactionFlow, error) {
	if correlationID == "" {
		return nil, fmt.Errorf("lineage: correlation ID is required")
	}

	jobs, err := lt.jobs.ListJobs(ctx, domain.JobFilters{CorrelationID: correlationID})
	if err != nil {
		return nil, fmt.Errorf("lineage: list jobs: %w", err)
	}
	if len(jobs) == 0 {
		return nil, fmt.Errorf("lineage: no jobs found for correlation %q", correlationID)
	}

	// Build queue info map
	queueInfo := make(map[string]domain.Queue)
	if lt.queues != nil {
		allQueues, err := lt.queues.ListQueues(ctx, domain.QueueFilters{})
		if err == nil {
			for _, q := range allQueues {
				queueInfo[q.ID] = q
			}
		}
	}

	// Sort jobs by creation time to establish ordering
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].CreatedAt.Before(jobs[j].CreatedAt)
	})

	techSet := make(map[string]bool)
	hops := make([]FlowHop, 0, len(jobs))

	for i, job := range jobs {
		qi := queueInfo[job.QueueID]
		tech := string(qi.Technology)
		if tech != "" {
			techSet[tech] = true
		}

		hop := FlowHop{
			Order:       i + 1,
			QueueID:     job.QueueID,
			QueueName:   qi.Name,
			Technology:  tech,
			JobID:       job.ID,
			JobType:     job.JobType,
			EnqueuedAt:  job.CreatedAt,
			CompletedAt: job.UpdatedAt,
			Status:      string(job.Status),
		}

		if !hop.CompletedAt.IsZero() && !hop.EnqueuedAt.IsZero() {
			hop.HopLatency = hop.CompletedAt.Sub(hop.EnqueuedAt)
		}

		// Estimate wait vs process time
		if hop.HopLatency > 0 {
			// Use 30% wait / 70% process as a heuristic when we don't have precise data
			hop.WaitTime = hop.HopLatency * 3 / 10
			hop.ProcessTime = hop.HopLatency - hop.WaitTime
		}

		// Count attempts
		if lt.attempts != nil {
			attempts, err := lt.attempts.ListAttempts(ctx, domain.JobFilters{JobID: job.ID})
			if err == nil {
				hop.Attempts = len(attempts)
				// If we have attempt data, compute more accurate timing
				if len(attempts) > 0 {
					firstAttempt := attempts[0]
					hop.WaitTime = firstAttempt.StartedAt.Sub(hop.EnqueuedAt)
					if hop.WaitTime < 0 {
						hop.WaitTime = 0
					}
					hop.ProcessTime = hop.HopLatency - hop.WaitTime
					if hop.ProcessTime < 0 {
						hop.ProcessTime = 0
					}
					hop.StartedAt = firstAttempt.StartedAt
				}
			}
		}

		hops = append(hops, hop)
	}

	// Build tech stack list
	techs := make([]string, 0, len(techSet))
	for t := range techSet {
		techs = append(techs, t)
	}
	sort.Strings(techs)

	flow := &TransactionFlow{
		CorrelationID: correlationID,
		Hops:          hops,
		TechStack:     techs,
		Status:        computeFlowStatus(hops),
	}

	// Compute total latency
	if len(hops) > 0 {
		first := hops[0].EnqueuedAt
		last := hops[len(hops)-1].CompletedAt
		if !first.IsZero() && !last.IsZero() {
			flow.TotalLatency = last.Sub(first)
		}
	}

	// Evaluate SLOs
	lt.mu.RLock()
	for _, slo := range lt.slos {
		result := lt.evaluateSLO(slo, flow)
		flow.SLOResults = append(flow.SLOResults, result)
	}
	lt.mu.RUnlock()

	return flow, nil
}

func (lt *LineageTracker) evaluateSLO(slo *TransactionSLO, flow *TransactionFlow) SLOResult {
	result := SLOResult{
		SLOID:      slo.ID,
		SLOName:    slo.Name,
		MaxLatency: slo.MaxLatency,
		Actual:     flow.TotalLatency,
	}

	// If SLO has a specific queue path, check that the flow matches
	if len(slo.QueuePath) > 0 {
		flowQueues := make([]string, len(flow.Hops))
		for i, h := range flow.Hops {
			flowQueues[i] = h.QueueID
		}
		if !pathMatches(flowQueues, slo.QueuePath) {
			result.Met = true
			return result // SLO doesn't apply to this flow
		}
	}

	result.Met = flow.TotalLatency <= slo.MaxLatency
	result.Margin = slo.MaxLatency - flow.TotalLatency
	if slo.MaxLatency > 0 {
		result.Percentage = float64(flow.TotalLatency) / float64(slo.MaxLatency) * 100
	}
	return result
}

func computeFlowStatus(hops []FlowHop) string {
	for _, h := range hops {
		if h.Status == string(domain.JobStatusFailed) || h.Status == string(domain.JobStatusDeadLettered) {
			return "failed"
		}
	}
	for _, h := range hops {
		if h.Status == string(domain.JobStatusRunning) || h.Status == string(domain.JobStatusPending) {
			return "in_progress"
		}
	}
	return "completed"
}

func pathMatches(actual, expected []string) bool {
	if len(actual) < len(expected) {
		return false
	}
	for i, e := range expected {
		if !strings.Contains(actual[i], e) && actual[i] != e {
			return false
		}
	}
	return true
}
