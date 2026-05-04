// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chatops

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// ScheduledReport defines a recurring report configuration.
type ScheduledReport struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Channel     string        `json:"channel"`     // Slack channel or Teams channel
	Schedule    string        `json:"schedule"`     // "daily", "weekly", "hourly"
	ReportType  string        `json:"report_type"`  // "summary", "incidents", "slo", "capacity"
	Filters     map[string]string `json:"filters,omitempty"`
	WorkspaceID string        `json:"workspace_id"`
	CreatedBy   string        `json:"created_by"`
	CreatedAt   time.Time     `json:"created_at"`
	Enabled     bool          `json:"enabled"`
}

// ReportOutput is the generated report content.
type ReportOutput struct {
	ReportID    string    `json:"report_id"`
	Title       string    `json:"title"`
	Sections    []ReportSection `json:"sections"`
	GeneratedAt time.Time `json:"generated_at"`
}

// ReportSection is a section within a report.
type ReportSection struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

// ReportScheduler manages scheduled report generation.
type ReportScheduler struct {
	mu       sync.RWMutex
	reports  map[string]*ScheduledReport
	queues   store.QueueStore
	incidents store.IncidentStore
	workers  store.WorkerStore
	stopCh   chan struct{}
}

// NewReportScheduler creates a report scheduler.
func NewReportScheduler(queues store.QueueStore, incidents store.IncidentStore, workers store.WorkerStore) *ReportScheduler {
	return &ReportScheduler{
		reports:   make(map[string]*ScheduledReport),
		queues:    queues,
		incidents: incidents,
		workers:   workers,
		stopCh:    make(chan struct{}),
	}
}

// AddReport schedules a new report.
func (rs *ReportScheduler) AddReport(report ScheduledReport) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if report.CreatedAt.IsZero() {
		report.CreatedAt = time.Now().UTC()
	}
	report.Enabled = true
	rs.reports[report.ID] = &report
}

// RemoveReport removes a scheduled report.
func (rs *ReportScheduler) RemoveReport(id string) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	delete(rs.reports, id)
}

// ListReports returns all scheduled reports.
func (rs *ReportScheduler) ListReports() []ScheduledReport {
	rs.mu.RLock()
	defer rs.mu.RUnlock()
	result := make([]ScheduledReport, 0, len(rs.reports))
	for _, r := range rs.reports {
		result = append(result, *r)
	}
	return result
}

// GenerateReport produces a report for the given configuration.
func (rs *ReportScheduler) GenerateReport(ctx context.Context, report ScheduledReport) (*ReportOutput, error) {
	output := &ReportOutput{
		ReportID:    report.ID,
		Title:       report.Name,
		GeneratedAt: time.Now().UTC(),
	}

	switch report.ReportType {
	case "summary":
		rs.generateSummary(ctx, output)
	case "incidents":
		rs.generateIncidentReport(ctx, output)
	case "capacity":
		rs.generateCapacityReport(ctx, output)
	default:
		rs.generateSummary(ctx, output)
	}

	return output, nil
}

func (rs *ReportScheduler) generateSummary(ctx context.Context, output *ReportOutput) {
	queues, _ := rs.queues.ListQueues(ctx, domain.QueueFilters{})
	incidents, _ := rs.incidents.ListIncidents(ctx, domain.IncidentFilters{Status: domain.IncidentStatusActive})
	workers, _ := rs.workers.ListWorkers(ctx, domain.WorkerFilters{})

	var degraded, stalled int
	for _, q := range queues {
		switch q.Status {
		case domain.QueueStatusDegraded:
			degraded++
		case domain.QueueStatusStalled:
			stalled++
		}
	}

	var online, offline int
	for _, w := range workers {
		if w.Status == domain.WorkerStatusOffline {
			offline++
		} else {
			online++
		}
	}

	output.Sections = append(output.Sections,
		ReportSection{
			Title: "Queue Health",
			Content: fmt.Sprintf("Total: %d | Healthy: %d | Degraded: %d | Stalled: %d",
				len(queues), len(queues)-degraded-stalled, degraded, stalled),
		},
		ReportSection{
			Title:   "Active Incidents",
			Content: fmt.Sprintf("%d active incidents", len(incidents)),
		},
		ReportSection{
			Title:   "Worker Fleet",
			Content: fmt.Sprintf("Online: %d | Offline: %d", online, offline),
		},
	)
}

func (rs *ReportScheduler) generateIncidentReport(ctx context.Context, output *ReportOutput) {
	incidents, _ := rs.incidents.ListIncidents(ctx, domain.IncidentFilters{})

	var active, resolved int
	for _, inc := range incidents {
		if inc.Status == domain.IncidentStatusResolved {
			resolved++
		} else {
			active++
		}
	}

	output.Sections = append(output.Sections,
		ReportSection{
			Title:   "Incident Summary",
			Content: fmt.Sprintf("Total: %d | Active: %d | Resolved: %d", len(incidents), active, resolved),
		},
	)

	// Top incidents by severity
	var sevCounts [5]int
	for _, inc := range incidents {
		switch inc.Severity {
		case domain.IncidentSeveritySEV1:
			sevCounts[0]++
		case domain.IncidentSeveritySEV2:
			sevCounts[1]++
		case domain.IncidentSeveritySEV3:
			sevCounts[2]++
		case domain.IncidentSeveritySEV4:
			sevCounts[3]++
		case domain.IncidentSeveritySEV5:
			sevCounts[4]++
		}
	}

	output.Sections = append(output.Sections, ReportSection{
		Title: "By Severity",
		Content: fmt.Sprintf("SEV1: %d | SEV2: %d | SEV3: %d | SEV4: %d | SEV5: %d",
			sevCounts[0], sevCounts[1], sevCounts[2], sevCounts[3], sevCounts[4]),
	})
}

func (rs *ReportScheduler) generateCapacityReport(ctx context.Context, output *ReportOutput) {
	workers, _ := rs.workers.ListWorkers(ctx, domain.WorkerFilters{})

	var totalOccupancy float64
	for _, w := range workers {
		totalOccupancy += w.Occupancy
	}
	avgOccupancy := 0.0
	if len(workers) > 0 {
		avgOccupancy = totalOccupancy / float64(len(workers))
	}

	output.Sections = append(output.Sections,
		ReportSection{
			Title:   "Worker Capacity",
			Content: fmt.Sprintf("Workers: %d | Avg Occupancy: %.1f%%", len(workers), avgOccupancy*100),
		},
	)
}

// Stop halts the scheduler.
func (rs *ReportScheduler) Stop() {
	close(rs.stopCh)
}

// NLPolicyParser parses natural language policy descriptions into domain policies.
type NLPolicyParser struct {
	llm LLMProvider
}

// NewNLPolicyParser creates a policy parser.
func NewNLPolicyParser(llm LLMProvider) *NLPolicyParser {
	return &NLPolicyParser{llm: llm}
}

// ParsedPolicy is a policy derived from natural language.
type ParsedPolicy struct {
	ActionType   string            `json:"action_type"`
	Scope        string            `json:"scope"`
	ApprovalMode string            `json:"approval_mode"`
	Conditions   map[string]string `json:"conditions"`
	MaxBatchSize int               `json:"max_batch_size"`
	Confidence   float64           `json:"confidence"`
	Explanation  string            `json:"explanation"`
}

// ParsePolicy converts natural language to a policy configuration.
func (np *NLPolicyParser) ParsePolicy(_ context.Context, input string) (*ParsedPolicy, error) {
	lower := strings.ToLower(input)
	result := &ParsedPolicy{
		Conditions: make(map[string]string),
		Confidence: 0.7,
	}

	// Detect action type
	switch {
	case strings.Contains(lower, "scale") || strings.Contains(lower, "worker"):
		result.ActionType = "scale_workers"
	case strings.Contains(lower, "pause"):
		result.ActionType = "pause_queue"
	case strings.Contains(lower, "restart"):
		result.ActionType = "restart_workers"
	case strings.Contains(lower, "notify") || strings.Contains(lower, "alert"):
		result.ActionType = "notify_slack"
	default:
		result.ActionType = "notify_slack"
		result.Confidence = 0.4
	}

	// Detect scope
	switch {
	case strings.Contains(lower, "production") || strings.Contains(lower, "prod"):
		result.Scope = "production"
	case strings.Contains(lower, "staging"):
		result.Scope = "staging"
	default:
		result.Scope = "all"
	}

	// Detect approval mode
	switch {
	case strings.Contains(lower, "auto") && strings.Contains(lower, "approve"):
		result.ApprovalMode = "auto_approve"
	case strings.Contains(lower, "admin"):
		result.ApprovalMode = "require_admin"
	case strings.Contains(lower, "owner"):
		result.ApprovalMode = "require_owner"
	default:
		result.ApprovalMode = "require_operator"
	}

	// Detect severity conditions
	for _, sev := range []string{"sev1", "sev2", "sev3", "sev4", "sev5"} {
		if strings.Contains(lower, sev) {
			result.Conditions["min_severity"] = sev
			break
		}
	}

	// Detect batch size
	result.MaxBatchSize = 10
	if strings.Contains(lower, "one at a time") || strings.Contains(lower, "single") {
		result.MaxBatchSize = 1
	}

	result.Explanation = fmt.Sprintf("Parsed policy: %s on %s scope, approval: %s",
		result.ActionType, result.Scope, result.ApprovalMode)

	return result, nil
}

// ToDomainPolicy converts a parsed policy to a domain.Policy.
func (pp *ParsedPolicy) ToDomainPolicy(id, workspaceID string) domain.Policy {
	conditions := make(map[string]interface{}, len(pp.Conditions))
	for k, v := range pp.Conditions {
		conditions[k] = v
	}
	return domain.Policy{
		ID:           id,
		WorkspaceID:  workspaceID,
		ActionType:   pp.ActionType,
		Scope:        pp.Scope,
		ApprovalMode: domain.ApprovalMode(pp.ApprovalMode),
		Conditions:   conditions,
		MaxBatchSize: pp.MaxBatchSize,
	}
}
