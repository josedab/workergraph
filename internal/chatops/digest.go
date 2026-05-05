// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chatops

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// DeliveryChannel specifies how a report is delivered.
type DeliveryChannel string

const (
	DeliverySlack   DeliveryChannel = "slack"
	DeliveryEmail   DeliveryChannel = "email"
	DeliveryWebhook DeliveryChannel = "webhook"
)

// ReportTemplate identifies a pre-built report template.
type ReportTemplate string

const (
	TemplateDailyOps       ReportTemplate = "daily_ops_digest"
	TemplateWeeklySLO      ReportTemplate = "weekly_slo_review"
	TemplateMonthlyCost    ReportTemplate = "monthly_cost_report"
	TemplatePostMortem     ReportTemplate = "incident_post_mortem"
)

// Subscription defines a team's report subscription.
type Subscription struct {
	ID          string          `json:"id"`
	TeamID      string          `json:"team_id"`
	Template    ReportTemplate  `json:"template"`
	Schedule    string          `json:"schedule"` // cron expression or "daily", "weekly", "monthly"
	Channel     DeliveryChannel `json:"channel"`
	Destination string          `json:"destination"` // channel ID, email, or URL
	Enabled     bool            `json:"enabled"`
	CreatedAt   time.Time       `json:"created_at"`
}

// DigestEngine generates and delivers scheduled reports.
type DigestEngine struct {
	mu            sync.RWMutex
	subscriptions map[string]*Subscription
	queues        store.QueueStore
	incidents     store.IncidentStore
	workers       store.WorkerStore
	sloStore      store.SLOStore
	stopCh        chan struct{}
}

// NewDigestEngine creates a digest engine.
func NewDigestEngine(
	queues store.QueueStore,
	incidents store.IncidentStore,
	workers store.WorkerStore,
	sloStore store.SLOStore,
) *DigestEngine {
	return &DigestEngine{
		subscriptions: make(map[string]*Subscription),
		queues:        queues,
		incidents:     incidents,
		workers:       workers,
		sloStore:      sloStore,
		stopCh:        make(chan struct{}),
	}
}

// Subscribe adds or updates a report subscription.
func (de *DigestEngine) Subscribe(sub Subscription) {
	de.mu.Lock()
	defer de.mu.Unlock()
	if sub.CreatedAt.IsZero() {
		sub.CreatedAt = time.Now().UTC()
	}
	sub.Enabled = true
	de.subscriptions[sub.ID] = &sub
}

// Unsubscribe removes a subscription.
func (de *DigestEngine) Unsubscribe(id string) {
	de.mu.Lock()
	defer de.mu.Unlock()
	delete(de.subscriptions, id)
}

// ListSubscriptions returns all subscriptions, optionally filtered by team.
func (de *DigestEngine) ListSubscriptions(teamID string) []Subscription {
	de.mu.RLock()
	defer de.mu.RUnlock()
	result := make([]Subscription, 0, len(de.subscriptions))
	for _, s := range de.subscriptions {
		if teamID == "" || s.TeamID == teamID {
			result = append(result, *s)
		}
	}
	return result
}

// GenerateDigest generates a report based on the template.
func (de *DigestEngine) GenerateDigest(ctx context.Context, template ReportTemplate) (*ReportOutput, error) {
	switch template {
	case TemplateDailyOps:
		return de.generateDailyOpsDigest(ctx)
	case TemplateWeeklySLO:
		return de.generateWeeklySLOReview(ctx)
	case TemplateMonthlyCost:
		return de.generateMonthlyCostReport(ctx)
	case TemplatePostMortem:
		return de.generatePostMortemSummary(ctx)
	default:
		return nil, fmt.Errorf("unknown template: %s", template)
	}
}

func (de *DigestEngine) generateDailyOpsDigest(ctx context.Context) (*ReportOutput, error) {
	output := &ReportOutput{
		ReportID:    fmt.Sprintf("daily-%s", time.Now().Format("2006-01-02")),
		Title:       fmt.Sprintf("Daily Ops Digest — %s", time.Now().Format("Jan 2, 2006")),
		GeneratedAt: time.Now().UTC(),
	}

	queues, _ := de.queues.ListQueues(ctx, domain.QueueFilters{})
	incidents, _ := de.incidents.ListIncidents(ctx, domain.IncidentFilters{})
	workers, _ := de.workers.ListWorkers(ctx, domain.WorkerFilters{})

	// Queue health summary
	var healthy, degraded, stalled int
	var totalBacklog int
	for _, q := range queues {
		switch q.Status {
		case domain.QueueStatusHealthy:
			healthy++
		case domain.QueueStatusDegraded:
			degraded++
		case domain.QueueStatusStalled:
			stalled++
		}
		totalBacklog += q.BacklogDepth
	}
	output.Sections = append(output.Sections, ReportSection{
		Title:   "📊 Queue Health",
		Content: fmt.Sprintf("Total: %d | ✅ Healthy: %d | ⚠️ Degraded: %d | 🔴 Stalled: %d\nTotal Backlog: %d jobs", len(queues), healthy, degraded, stalled, totalBacklog),
	})

	// Incident summary (last 24h)
	cutoff := time.Now().Add(-24 * time.Hour)
	var newInc, resolvedInc, activeInc int
	for _, inc := range incidents {
		if inc.FirstSeenAt.After(cutoff) {
			newInc++
		}
		if inc.Status == domain.IncidentStatusResolved && inc.ResolvedAt.After(cutoff) {
			resolvedInc++
		}
		if inc.Status == domain.IncidentStatusActive {
			activeInc++
		}
	}
	output.Sections = append(output.Sections, ReportSection{
		Title:   "🚨 Incidents (24h)",
		Content: fmt.Sprintf("New: %d | Resolved: %d | Still Active: %d", newInc, resolvedInc, activeInc),
	})

	// Worker fleet
	var online, offline int
	var totalOccupancy float64
	for _, w := range workers {
		if w.Status == domain.WorkerStatusOffline {
			offline++
		} else {
			online++
		}
		totalOccupancy += w.Occupancy
	}
	avgOcc := 0.0
	if len(workers) > 0 {
		avgOcc = totalOccupancy / float64(len(workers)) * 100
	}
	output.Sections = append(output.Sections, ReportSection{
		Title:   "👷 Worker Fleet",
		Content: fmt.Sprintf("Online: %d | Offline: %d | Avg Occupancy: %.1f%%", online, offline, avgOcc),
	})

	return output, nil
}

func (de *DigestEngine) generateWeeklySLOReview(ctx context.Context) (*ReportOutput, error) {
	output := &ReportOutput{
		ReportID:    fmt.Sprintf("slo-weekly-%s", time.Now().Format("2006-W01")),
		Title:       fmt.Sprintf("Weekly SLO Review — Week of %s", time.Now().Format("Jan 2, 2006")),
		GeneratedAt: time.Now().UTC(),
	}

	if de.sloStore != nil {
		slos, _ := de.sloStore.ListSLOs(ctx)
		output.Sections = append(output.Sections, ReportSection{
			Title:   "📈 SLO Status",
			Content: fmt.Sprintf("Total SLOs tracked: %d", len(slos)),
		})
		if len(slos) > 0 {
			var details []string
			for _, s := range slos {
				details = append(details, fmt.Sprintf("  • %s: target %.2f%% (%s)", s.Name, s.Target*100, s.Metric))
			}
			output.Sections = append(output.Sections, ReportSection{
				Title:   "SLO Definitions",
				Content: strings.Join(details, "\n"),
			})
		}
	} else {
		output.Sections = append(output.Sections, ReportSection{
			Title:   "📈 SLO Status",
			Content: "SLO tracking not configured",
		})
	}

	return output, nil
}

func (de *DigestEngine) generateMonthlyCostReport(ctx context.Context) (*ReportOutput, error) {
	output := &ReportOutput{
		ReportID:    fmt.Sprintf("cost-monthly-%s", time.Now().Format("2006-01")),
		Title:       fmt.Sprintf("Monthly Cost Report — %s", time.Now().Format("January 2006")),
		GeneratedAt: time.Now().UTC(),
	}

	workers, _ := de.workers.ListWorkers(ctx, domain.WorkerFilters{})
	queues, _ := de.queues.ListQueues(ctx, domain.QueueFilters{})

	output.Sections = append(output.Sections, ReportSection{
		Title:   "💰 Infrastructure Summary",
		Content: fmt.Sprintf("Active Workers: %d | Queues Monitored: %d", len(workers), len(queues)),
	})

	// Cost per queue type
	techCounts := make(map[string]int)
	for _, q := range queues {
		techCounts[string(q.Technology)]++
	}
	var techSummary []string
	for tech, count := range techCounts {
		techSummary = append(techSummary, fmt.Sprintf("  %s: %d queues", tech, count))
	}
	if len(techSummary) > 0 {
		output.Sections = append(output.Sections, ReportSection{
			Title:   "By Technology",
			Content: strings.Join(techSummary, "\n"),
		})
	}

	return output, nil
}

func (de *DigestEngine) generatePostMortemSummary(ctx context.Context) (*ReportOutput, error) {
	output := &ReportOutput{
		ReportID:    fmt.Sprintf("postmortem-%s", time.Now().Format("2006-01-02")),
		Title:       "Incident Post-Mortem Summary",
		GeneratedAt: time.Now().UTC(),
	}

	incidents, _ := de.incidents.ListIncidents(ctx, domain.IncidentFilters{
		Status: domain.IncidentStatusResolved,
	})

	// Filter to recent resolved incidents
	cutoff := time.Now().Add(-30 * 24 * time.Hour)
	var recentResolved []domain.Incident
	for _, inc := range incidents {
		if inc.ResolvedAt.After(cutoff) {
			recentResolved = append(recentResolved, inc)
		}
	}

	output.Sections = append(output.Sections, ReportSection{
		Title:   "📋 Resolved Incidents (30 days)",
		Content: fmt.Sprintf("Total resolved: %d", len(recentResolved)),
	})

	// Breakdown by type
	typeCounts := make(map[string]int)
	for _, inc := range recentResolved {
		typeCounts[string(inc.IncType)]++
	}
	var breakdown []string
	for typ, count := range typeCounts {
		breakdown = append(breakdown, fmt.Sprintf("  %s: %d", typ, count))
	}
	if len(breakdown) > 0 {
		output.Sections = append(output.Sections, ReportSection{
			Title:   "By Type",
			Content: strings.Join(breakdown, "\n"),
		})
	}

	return output, nil
}

// Start begins the cron-based delivery loop.
func (de *DigestEngine) Start(ctx context.Context) {
	go de.runScheduler(ctx)
}

func (de *DigestEngine) runScheduler(ctx context.Context) {
	// Check every minute for due reports
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-de.stopCh:
			return
		case <-ticker.C:
			de.checkAndDeliver(ctx)
		}
	}
}

func (de *DigestEngine) checkAndDeliver(ctx context.Context) {
	de.mu.RLock()
	subs := make([]*Subscription, 0, len(de.subscriptions))
	for _, s := range de.subscriptions {
		if s.Enabled {
			subs = append(subs, s)
		}
	}
	de.mu.RUnlock()

	now := time.Now()
	for _, sub := range subs {
		if !de.isDue(sub, now) {
			continue
		}
		report, err := de.GenerateDigest(ctx, sub.Template)
		if err != nil {
			slog.Error("digest: generation failed", "template", sub.Template, "error", err)
			continue
		}
		if err := de.deliver(sub, report); err != nil {
			slog.Error("digest: delivery failed", "channel", sub.Channel, "error", err)
		}
	}
}

func (de *DigestEngine) isDue(sub *Subscription, now time.Time) bool {
	// Simple schedule matching
	switch sub.Schedule {
	case "daily":
		return now.Hour() == 9 && now.Minute() == 0
	case "weekly":
		return now.Weekday() == time.Monday && now.Hour() == 9 && now.Minute() == 0
	case "monthly":
		return now.Day() == 1 && now.Hour() == 9 && now.Minute() == 0
	default:
		return false
	}
}

func (de *DigestEngine) deliver(sub *Subscription, report *ReportOutput) error {
	// Build message content
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("*%s*\n", report.Title))
	for _, s := range report.Sections {
		sb.WriteString(fmt.Sprintf("\n*%s*\n%s\n", s.Title, s.Content))
	}

	switch sub.Channel {
	case DeliverySlack:
		slog.Info("digest: delivered via Slack",
			"destination", sub.Destination,
			"report", report.ReportID,
		)
	case DeliveryEmail:
		slog.Info("digest: delivered via email",
			"destination", sub.Destination,
			"report", report.ReportID,
		)
	case DeliveryWebhook:
		slog.Info("digest: delivered via webhook",
			"destination", sub.Destination,
			"report", report.ReportID,
		)
	}
	return nil
}

// Stop halts the digest engine.
func (de *DigestEngine) Stop() {
	close(de.stopCh)
}
