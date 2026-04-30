// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package chatops implements natural language query parsing for conversational operations.
package chatops

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// QueryResult represents the result of a parsed natural language query.
type QueryResult struct {
	Query      string      `json:"query"`
	Intent     string      `json:"intent"`
	Confidence float64     `json:"confidence"`
	Data       interface{} `json:"data"`
	Summary    string      `json:"summary"`
	ParsedAt   time.Time   `json:"parsed_at"`
}

// Parser converts natural language queries into structured API calls.
type Parser struct {
	queues    store.QueueStore
	incidents store.IncidentStore
	workers   store.WorkerStore
	patterns  []pattern
}

type pattern struct {
	keywords []string
	intent   string
	handler  func(ctx context.Context, p *Parser, query string) (*QueryResult, error)
}

// NewParser creates a new NLQ parser with configured patterns.
func NewParser(queues store.QueueStore, incidents store.IncidentStore, workers store.WorkerStore) *Parser {
	p := &Parser{
		queues:    queues,
		incidents: incidents,
		workers:   workers,
	}

	p.patterns = []pattern{
		{keywords: []string{"degraded", "unhealthy", "failing"}, intent: "list_degraded_queues", handler: handleDegradedQueues},
		{keywords: []string{"stalled", "stuck"}, intent: "list_stalled_queues", handler: handleStalledQueues},
		{keywords: []string{"incident", "alert"}, intent: "list_incidents", handler: handleIncidents},
		{keywords: []string{"retry rate", "retry"}, intent: "retry_rate", handler: handleRetryRate},
		{keywords: []string{"backlog", "depth", "queue size"}, intent: "backlog_status", handler: handleBacklogStatus},
		{keywords: []string{"worker", "offline", "down"}, intent: "worker_status", handler: handleWorkerStatus},
		{keywords: []string{"queue", "status", "health"}, intent: "queue_status", handler: handleQueueStatus},
		{keywords: []string{"risk", "score", "risky"}, intent: "high_risk_queues", handler: handleHighRiskQueues},
		{keywords: []string{"sev1", "critical", "p1"}, intent: "critical_incidents", handler: handleCriticalIncidents},
		{keywords: []string{"summary", "overview", "dashboard"}, intent: "system_summary", handler: handleSystemSummary},
		{keywords: []string{"production", "prod", "environment"}, intent: "production_queues", handler: handleProductionQueues},
		{keywords: []string{"dead letter", "dlq", "dead_letter"}, intent: "dead_letter_queues", handler: handleDeadLetterQueues},
		{keywords: []string{"capacity", "throughput", "drain"}, intent: "capacity_status", handler: handleCapacityStatus},
	}

	return p
}

// Parse processes a natural language query and returns structured results.
func (p *Parser) Parse(ctx context.Context, query string) (*QueryResult, error) {
	lower := strings.ToLower(strings.TrimSpace(query))
	if lower == "" {
		return &QueryResult{
			Query:    query,
			Intent:   "unknown",
			Summary:  "Please provide a query. Try: 'show degraded queues', 'incidents in the last hour', 'retry rate for X'",
			ParsedAt: time.Now().UTC(),
		}, nil
	}

	bestMatch := -1
	bestScore := 0
	for i, pat := range p.patterns {
		score := 0
		for _, kw := range pat.keywords {
			if strings.Contains(lower, kw) {
				score += len(kw)
			}
		}
		if score > bestScore {
			bestScore = score
			bestMatch = i
		}
	}

	if bestMatch >= 0 {
		result, err := p.patterns[bestMatch].handler(ctx, p, lower)
		if err != nil {
			return nil, err
		}
		result.Query = query
		result.Intent = p.patterns[bestMatch].intent
		result.Confidence = float64(bestScore) / float64(len(lower)+1)
		if result.Confidence > 1.0 {
			result.Confidence = 1.0
		}
		result.ParsedAt = time.Now().UTC()
		return result, nil
	}

	return &QueryResult{
		Query:      query,
		Intent:     "unknown",
		Confidence: 0.0,
		Summary:    "I couldn't understand that query. Try: 'show degraded queues', 'what's the retry rate?', 'incidents in the last hour', 'worker status'",
		ParsedAt:   time.Now().UTC(),
	}, nil
}

// Suggestions returns autocomplete suggestions for a partial query.
func (p *Parser) Suggestions(prefix string) []string {
	suggestions := []string{
		"show degraded queues",
		"show stalled queues",
		"incidents in the last hour",
		"what's the retry rate?",
		"backlog status",
		"worker status",
		"show high risk queues",
		"critical incidents",
		"system summary",
		"show degraded queues in production with retry rate above 20%",
		"dead letter queues",
		"production queue status",
		"capacity and throughput overview",
	}

	if prefix == "" {
		return suggestions
	}

	lower := strings.ToLower(prefix)
	var matches []string
	for _, s := range suggestions {
		if strings.Contains(s, lower) {
			matches = append(matches, s)
		}
	}
	return matches
}

func handleDegradedQueues(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{Status: domain.QueueStatusDegraded})
	if err != nil {
		return nil, fmt.Errorf("chatops: list degraded queues: %w", err)
	}
	summary := fmt.Sprintf("Found %d degraded queue(s)", len(queues))
	if len(queues) > 0 {
		names := make([]string, 0, len(queues))
		for _, q := range queues {
			names = append(names, q.Name)
		}
		summary += ": " + strings.Join(names, ", ")
	}
	return &QueryResult{Data: queues, Summary: summary}, nil
}

func handleStalledQueues(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{Status: domain.QueueStatusStalled})
	if err != nil {
		return nil, fmt.Errorf("chatops: list stalled queues: %w", err)
	}
	return &QueryResult{
		Data:    queues,
		Summary: fmt.Sprintf("Found %d stalled queue(s)", len(queues)),
	}, nil
}

func handleIncidents(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	incidents, err := p.incidents.ListIncidents(ctx, domain.IncidentFilters{Status: domain.IncidentStatusActive, Limit: 20})
	if err != nil {
		return nil, fmt.Errorf("chatops: list incidents: %w", err)
	}
	return &QueryResult{
		Data:    incidents,
		Summary: fmt.Sprintf("Found %d active incident(s)", len(incidents)),
	}, nil
}

func handleRetryRate(ctx context.Context, p *Parser, query string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("chatops: list queues: %w", err)
	}

	type retryInfo struct {
		QueueID   string  `json:"queue_id"`
		QueueName string  `json:"queue_name"`
		RetryRate float64 `json:"retry_rate"`
	}
	var results []retryInfo
	for _, q := range queues {
		if q.RetryRate > 0 {
			results = append(results, retryInfo{QueueID: q.ID, QueueName: q.Name, RetryRate: q.RetryRate})
		}
	}
	return &QueryResult{
		Data:    results,
		Summary: fmt.Sprintf("%d queue(s) have non-zero retry rates", len(results)),
	}, nil
}

func handleBacklogStatus(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("chatops: list queues: %w", err)
	}

	type backlogInfo struct {
		QueueID      string `json:"queue_id"`
		QueueName    string `json:"queue_name"`
		BacklogDepth int    `json:"backlog_depth"`
	}
	var results []backlogInfo
	for _, q := range queues {
		if q.BacklogDepth > 0 {
			results = append(results, backlogInfo{QueueID: q.ID, QueueName: q.Name, BacklogDepth: q.BacklogDepth})
		}
	}
	return &QueryResult{
		Data:    results,
		Summary: fmt.Sprintf("%d queue(s) have non-empty backlogs", len(results)),
	}, nil
}

func handleWorkerStatus(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	workers, err := p.workers.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		return nil, fmt.Errorf("chatops: list workers: %w", err)
	}

	statusCounts := make(map[domain.WorkerStatus]int)
	for _, w := range workers {
		statusCounts[w.Status]++
	}
	return &QueryResult{
		Data:    statusCounts,
		Summary: fmt.Sprintf("%d worker(s) total: %d busy, %d idle, %d offline", len(workers), statusCounts[domain.WorkerStatusBusy], statusCounts[domain.WorkerStatusIdle], statusCounts[domain.WorkerStatusOffline]),
	}, nil
}

func handleQueueStatus(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("chatops: list queues: %w", err)
	}

	statusCounts := make(map[domain.QueueStatus]int)
	for _, q := range queues {
		statusCounts[q.Status]++
	}
	return &QueryResult{
		Data:    statusCounts,
		Summary: fmt.Sprintf("%d queue(s): %d healthy, %d degraded, %d stalled", len(queues), statusCounts[domain.QueueStatusHealthy], statusCounts[domain.QueueStatusDegraded], statusCounts[domain.QueueStatusStalled]),
	}, nil
}

func handleHighRiskQueues(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("chatops: list queues: %w", err)
	}

	var highRisk []domain.Queue
	for _, q := range queues {
		if q.RiskScore >= 70 {
			highRisk = append(highRisk, q)
		}
	}
	return &QueryResult{
		Data:    highRisk,
		Summary: fmt.Sprintf("%d queue(s) with high risk (score >= 70)", len(highRisk)),
	}, nil
}

func handleCriticalIncidents(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	incidents, err := p.incidents.ListIncidents(ctx, domain.IncidentFilters{Severity: domain.IncidentSeveritySEV1, Limit: 20})
	if err != nil {
		return nil, fmt.Errorf("chatops: list critical incidents: %w", err)
	}
	return &QueryResult{
		Data:    incidents,
		Summary: fmt.Sprintf("%d SEV1 incident(s)", len(incidents)),
	}, nil
}

func handleSystemSummary(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		slog.Error("chatops: failed to list queues for summary", "error", err)
	}
	workers, err := p.workers.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		slog.Error("chatops: failed to list workers for summary", "error", err)
	}
	incidents, err := p.incidents.ListIncidents(ctx, domain.IncidentFilters{Status: domain.IncidentStatusActive})
	if err != nil {
		slog.Error("chatops: failed to list incidents for summary", "error", err)
	}

	summary := map[string]interface{}{
		"total_queues":    len(queues),
		"total_workers":   len(workers),
		"active_incidents": len(incidents),
	}
	return &QueryResult{
		Data:    summary,
		Summary: fmt.Sprintf("System: %d queues, %d workers, %d active incidents", len(queues), len(workers), len(incidents)),
	}, nil
}

func handleProductionQueues(ctx context.Context, p *Parser, query string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("chatops: list queues: %w", err)
	}
	var prodQueues []domain.Queue
	for _, q := range queues {
		if strings.EqualFold(q.Environment, "production") || strings.EqualFold(q.Environment, "prod") {
			// Apply compound filters from query
			if strings.Contains(query, "degraded") && q.Status != domain.QueueStatusDegraded {
				continue
			}
			if strings.Contains(query, "retry") {
				threshold := extractThreshold(query)
				if threshold > 0 && q.RetryRate < threshold/100.0 {
					continue
				}
			}
			prodQueues = append(prodQueues, q)
		}
	}
	return &QueryResult{
		Data:    prodQueues,
		Summary: fmt.Sprintf("Found %d production queue(s) matching criteria", len(prodQueues)),
	}, nil
}

func handleDeadLetterQueues(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("chatops: list queues: %w", err)
	}
	type dlqInfo struct {
		QueueID  string `json:"queue_id"`
		Name     string `json:"name"`
		DLQCount int    `json:"dlq_count"`
	}
	var results []dlqInfo
	for _, q := range queues {
		if meta := q.SourceMetadata; meta != nil {
			if count, ok := meta["dead_lettered_count"]; ok {
				if c, ok := count.(int); ok && c > 0 {
					results = append(results, dlqInfo{QueueID: q.ID, Name: q.Name, DLQCount: c})
				}
			}
		}
	}
	return &QueryResult{
		Data:    results,
		Summary: fmt.Sprintf("%d queue(s) with dead-lettered messages", len(results)),
	}, nil
}

func handleCapacityStatus(ctx context.Context, p *Parser, _ string) (*QueryResult, error) {
	queues, err := p.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("chatops: list queues: %w", err)
	}
	type capacityInfo struct {
		QueueID      string  `json:"queue_id"`
		Name         string  `json:"name"`
		BacklogDepth int     `json:"backlog_depth"`
		DrainETA     int     `json:"drain_eta_seconds"`
		RetryRate    float64 `json:"retry_rate"`
	}
	var results []capacityInfo
	for _, q := range queues {
		results = append(results, capacityInfo{
			QueueID:      q.ID,
			Name:         q.Name,
			BacklogDepth: q.BacklogDepth,
			DrainETA:     q.DrainETASeconds,
			RetryRate:    q.RetryRate,
		})
	}
	return &QueryResult{
		Data:    results,
		Summary: fmt.Sprintf("Capacity status for %d queue(s)", len(results)),
	}, nil
}

// extractThreshold parses a numeric threshold from query strings like "above 20%" or "> 30".
func extractThreshold(query string) float64 {
	for _, prefix := range []string{"above ", "over ", "greater than ", "> "} {
		idx := strings.Index(query, prefix)
		if idx < 0 {
			continue
		}
		numStr := query[idx+len(prefix):]
		numStr = strings.TrimSuffix(strings.TrimSpace(strings.SplitN(numStr, " ", 2)[0]), "%")
		var val float64
		if _, err := fmt.Sscanf(numStr, "%f", &val); err == nil {
			return val
		}
	}
	return 0
}
