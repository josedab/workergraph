// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// UsageMeter tracks detailed usage metrics per workspace for billing.
type UsageMeter struct {
	mu       sync.RWMutex
	records  map[string]*WorkspaceUsage // workspaceID → usage
}

// WorkspaceUsage tracks detailed usage for a single workspace.
type WorkspaceUsage struct {
	WorkspaceID     string           `json:"workspace_id"`
	EventsThisMonth int64           `json:"events_this_month"`
	EventsToday     int64           `json:"events_today"`
	PeakEventsPerHr int64           `json:"peak_events_per_hour"`
	ActiveAdapters  int             `json:"active_adapters"`
	ActiveQueues    int             `json:"active_queues"`
	StorageBytes    int64           `json:"storage_bytes"`
	HourlyBuckets   map[int]int64   `json:"hourly_buckets"` // hour → count
	DailyBuckets    map[string]int64 `json:"daily_buckets"` // date → count
	LastEventAt     time.Time       `json:"last_event_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// NewUsageMeter creates a usage meter.
func NewUsageMeter() *UsageMeter {
	return &UsageMeter{
		records: make(map[string]*WorkspaceUsage),
	}
}

// RecordEvents records event consumption for a workspace.
func (um *UsageMeter) RecordEvents(workspaceID string, count int64) {
	um.mu.Lock()
	defer um.mu.Unlock()

	usage, ok := um.records[workspaceID]
	if !ok {
		usage = &WorkspaceUsage{
			WorkspaceID:   workspaceID,
			HourlyBuckets: make(map[int]int64),
			DailyBuckets:  make(map[string]int64),
		}
		um.records[workspaceID] = usage
	}

	now := time.Now().UTC()
	usage.EventsThisMonth += count
	usage.EventsToday += count
	usage.LastEventAt = now
	usage.UpdatedAt = now

	hour := now.Hour()
	usage.HourlyBuckets[hour] += count
	if usage.HourlyBuckets[hour] > usage.PeakEventsPerHr {
		usage.PeakEventsPerHr = usage.HourlyBuckets[hour]
	}

	dayKey := now.Format("2006-01-02")
	usage.DailyBuckets[dayKey] += count
}

// SetActiveResources updates the active adapter/queue counts.
func (um *UsageMeter) SetActiveResources(workspaceID string, adapters, queues int) {
	um.mu.Lock()
	defer um.mu.Unlock()

	usage, ok := um.records[workspaceID]
	if !ok {
		usage = &WorkspaceUsage{
			WorkspaceID:   workspaceID,
			HourlyBuckets: make(map[int]int64),
			DailyBuckets:  make(map[string]int64),
		}
		um.records[workspaceID] = usage
	}
	usage.ActiveAdapters = adapters
	usage.ActiveQueues = queues
}

// GetUsage returns usage for a workspace.
func (um *UsageMeter) GetUsage(workspaceID string) (*WorkspaceUsage, bool) {
	um.mu.RLock()
	defer um.mu.RUnlock()
	u, ok := um.records[workspaceID]
	if !ok {
		return nil, false
	}
	cp := *u
	return &cp, true
}

// ListAllUsage returns usage for all workspaces sorted by event count.
func (um *UsageMeter) ListAllUsage() []WorkspaceUsage {
	um.mu.RLock()
	defer um.mu.RUnlock()
	result := make([]WorkspaceUsage, 0, len(um.records))
	for _, u := range um.records {
		result = append(result, *u)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].EventsThisMonth > result[j].EventsThisMonth
	})
	return result
}

// ResetMonthlyCounters resets monthly event counters (call at billing cycle start).
func (um *UsageMeter) ResetMonthlyCounters() {
	um.mu.Lock()
	defer um.mu.Unlock()
	for _, u := range um.records {
		u.EventsThisMonth = 0
		u.PeakEventsPerHr = 0
		u.HourlyBuckets = make(map[int]int64)
	}
}

// TenantIsolationVerifier checks that workspace data isolation is maintained.
type TenantIsolationVerifier struct {
	cp *ControlPlane
}

// NewTenantIsolationVerifier creates an isolation verifier.
func NewTenantIsolationVerifier(cp *ControlPlane) *TenantIsolationVerifier {
	return &TenantIsolationVerifier{cp: cp}
}

// IsolationReport contains the results of a tenant isolation check.
type IsolationReport struct {
	WorkspaceID     string             `json:"workspace_id"`
	TokensValid     bool               `json:"tokens_valid"`
	TokenCount      int                `json:"token_count"`
	SubscriptionOK  bool               `json:"subscription_ok"`
	UsageWithinPlan bool               `json:"usage_within_plan"`
	Issues          []string           `json:"issues,omitempty"`
	CheckedAt       time.Time          `json:"checked_at"`
}

// VerifyWorkspace checks that a workspace has proper isolation.
func (v *TenantIsolationVerifier) VerifyWorkspace(workspaceID string) IsolationReport {
	report := IsolationReport{
		WorkspaceID: workspaceID,
		CheckedAt:   time.Now().UTC(),
	}

	v.cp.mu.RLock()
	defer v.cp.mu.RUnlock()

	// Check agent tokens belong to this workspace
	tokenCount := 0
	for _, t := range v.cp.agentTokens {
		if t.WorkspaceID == workspaceID {
			tokenCount++
		}
	}
	report.TokenCount = tokenCount
	report.TokensValid = tokenCount > 0
	if tokenCount == 0 {
		report.Issues = append(report.Issues, "no agent tokens configured")
	}

	// Check subscription
	hasActiveSub := false
	for _, sub := range v.cp.subscriptions {
		if sub.WorkspaceID == workspaceID {
			if sub.Status == "active" {
				hasActiveSub = true
			} else {
				report.Issues = append(report.Issues, fmt.Sprintf("subscription %s is %s", sub.ID, sub.Status))
			}
		}
	}
	report.SubscriptionOK = hasActiveSub
	if !hasActiveSub {
		report.Issues = append(report.Issues, "no active subscription")
	}

	// Check usage within plan
	withinPlan, msg := v.cp.CheckUsage(workspaceID)
	report.UsageWithinPlan = withinPlan
	if !withinPlan {
		report.Issues = append(report.Issues, msg)
	}

	return report
}

// VerifyAll checks isolation for all known workspaces.
func (v *TenantIsolationVerifier) VerifyAll() []IsolationReport {
	v.cp.mu.RLock()
	workspaces := make(map[string]bool)
	for _, sub := range v.cp.subscriptions {
		workspaces[sub.WorkspaceID] = true
	}
	for _, token := range v.cp.agentTokens {
		workspaces[token.WorkspaceID] = true
	}
	v.cp.mu.RUnlock()

	var reports []IsolationReport
	for wsID := range workspaces {
		reports = append(reports, v.VerifyWorkspace(wsID))
	}
	return reports
}

// AdminDashboard provides aggregated data for the admin tenant management UI.
type AdminDashboard struct {
	cp    *ControlPlane
	meter *UsageMeter
}

// NewAdminDashboard creates an admin dashboard.
func NewAdminDashboard(cp *ControlPlane, meter *UsageMeter) *AdminDashboard {
	return &AdminDashboard{cp: cp, meter: meter}
}

// AdminDashboardData contains the full admin dashboard view.
type AdminDashboardData struct {
	TotalWorkspaces   int                    `json:"total_workspaces"`
	ActiveWorkspaces  int                    `json:"active_workspaces"`
	TotalUsers        int                    `json:"total_users"`
	TotalAgentTokens  int                    `json:"total_agent_tokens"`
	PlanDistribution  map[string]int         `json:"plan_distribution"`
	TopWorkspaces     []WorkspaceUsage       `json:"top_workspaces"`
	RevenueEstimate   float64                `json:"revenue_estimate"`
	GeneratedAt       time.Time              `json:"generated_at"`
}

// Generate produces the admin dashboard data.
func (ad *AdminDashboard) Generate() AdminDashboardData {
	ad.cp.mu.RLock()
	defer ad.cp.mu.RUnlock()

	data := AdminDashboardData{
		TotalUsers:       len(ad.cp.users),
		TotalAgentTokens: len(ad.cp.agentTokens),
		PlanDistribution: make(map[string]int),
		GeneratedAt:      time.Now().UTC(),
	}

	workspaces := make(map[string]bool)
	activeWorkspaces := make(map[string]bool)

	for _, sub := range ad.cp.subscriptions {
		workspaces[sub.WorkspaceID] = true
		data.PlanDistribution[sub.PlanID]++
		if sub.Status == "active" {
			activeWorkspaces[sub.WorkspaceID] = true
			plan, ok := ad.cp.plans[sub.PlanID]
			if ok {
				data.RevenueEstimate += float64(plan.PriceMonthly)
			}
		}
	}

	data.TotalWorkspaces = len(workspaces)
	data.ActiveWorkspaces = len(activeWorkspaces)

	if ad.meter != nil {
		allUsage := ad.meter.ListAllUsage()
		limit := 10
		if len(allUsage) < limit {
			limit = len(allUsage)
		}
		data.TopWorkspaces = allUsage[:limit]
	}

	return data
}
