// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chatops_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/chatops"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

// --- DigestEngine tests ---

func TestGenerateDigest_DailyOps(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	engine := chatops.NewDigestEngine(s, s, s, s.SLOs())

	ctx := context.Background()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Status: domain.QueueStatusHealthy, BacklogDepth: 10})
	s.UpsertQueue(ctx, domain.Queue{ID: "q2", Status: domain.QueueStatusDegraded, BacklogDepth: 50})

	report, err := engine.GenerateDigest(ctx, chatops.TemplateDailyOps)
	require.NoError(t, err)
	require.NotNil(t, report)
	assert.Contains(t, report.Title, "Daily Ops")
	assert.NotEmpty(t, report.Sections)
	assert.NotEmpty(t, report.ReportID)
}

func TestGenerateDigest_WeeklySLO(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	sloStore := s.SLOs()
	engine := chatops.NewDigestEngine(s, s, s, sloStore)

	ctx := context.Background()
	sloStore.UpsertSLO(ctx, domain.SLO{ID: "slo-1", Name: "Latency P99", Target: 0.999, Metric: "latency_p99"})

	report, err := engine.GenerateDigest(ctx, chatops.TemplateWeeklySLO)
	require.NoError(t, err)
	assert.Contains(t, report.Title, "SLO")
	assert.NotEmpty(t, report.Sections)
}

func TestGenerateDigest_MonthlyCost(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	engine := chatops.NewDigestEngine(s, s, s, s.SLOs())

	report, err := engine.GenerateDigest(context.Background(), chatops.TemplateMonthlyCost)
	require.NoError(t, err)
	assert.Contains(t, report.Title, "Cost")
}

func TestGenerateDigest_PostMortem(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	engine := chatops.NewDigestEngine(s, s, s, s.SLOs())

	report, err := engine.GenerateDigest(context.Background(), chatops.TemplatePostMortem)
	require.NoError(t, err)
	assert.Contains(t, report.Title, "Post-Mortem")
}

func TestGenerateDigest_UnknownTemplate(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	engine := chatops.NewDigestEngine(s, s, s, s.SLOs())

	_, err := engine.GenerateDigest(context.Background(), chatops.ReportTemplate("nonexistent"))
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unknown template")
}

func TestGenerateDigest_HandlesEmptyStore(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	engine := chatops.NewDigestEngine(s, s, s, s.SLOs())

	report, err := engine.GenerateDigest(context.Background(), chatops.TemplateDailyOps)
	require.NoError(t, err)
	assert.NotNil(t, report)
}

// --- Subscription CRUD tests ---

func TestSubscribe_Unsubscribe_List(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	engine := chatops.NewDigestEngine(s, s, s, s.SLOs())

	assert.Empty(t, engine.ListSubscriptions(""))

	engine.Subscribe(chatops.Subscription{
		ID:          "sub-1",
		TeamID:      "team-a",
		Template:    chatops.TemplateDailyOps,
		Schedule:    "daily",
		Channel:     chatops.DeliverySlack,
		Destination: "#ops",
	})
	engine.Subscribe(chatops.Subscription{
		ID:          "sub-2",
		TeamID:      "team-b",
		Template:    chatops.TemplateWeeklySLO,
		Schedule:    "weekly",
		Channel:     chatops.DeliveryEmail,
		Destination: "slo@example.com",
	})

	all := engine.ListSubscriptions("")
	assert.Len(t, all, 2)

	teamA := engine.ListSubscriptions("team-a")
	assert.Len(t, teamA, 1)
	assert.Equal(t, "sub-1", teamA[0].ID)
	assert.True(t, teamA[0].Enabled)

	engine.Unsubscribe("sub-1")
	assert.Len(t, engine.ListSubscriptions(""), 1)

	engine.Unsubscribe("sub-2")
	assert.Empty(t, engine.ListSubscriptions(""))
}

func TestSubscribe_SetsEnabled(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	engine := chatops.NewDigestEngine(s, s, s, s.SLOs())

	engine.Subscribe(chatops.Subscription{ID: "sub-x", Enabled: false})
	subs := engine.ListSubscriptions("")
	require.Len(t, subs, 1)
	assert.True(t, subs[0].Enabled, "subscribe should set Enabled=true")
}

// --- ReportScheduler tests ---

func TestReportScheduler_GenerateReport_Summary(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Status: domain.QueueStatusHealthy})
	s.UpsertIncident(ctx, domain.Incident{ID: "inc-1", Status: domain.IncidentStatusActive})

	scheduler := chatops.NewReportScheduler(s, s, s)
	report, err := scheduler.GenerateReport(ctx, chatops.ScheduledReport{
		ID: "r-1", Name: "Test Summary", ReportType: "summary",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, report.Sections)
	assert.Equal(t, "Test Summary", report.Title)
}

func TestReportScheduler_GenerateReport_Incidents(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	scheduler := chatops.NewReportScheduler(s, s, s)

	report, err := scheduler.GenerateReport(context.Background(), chatops.ScheduledReport{
		ID: "r-2", Name: "Incident Report", ReportType: "incidents",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, report.Sections)
}

func TestReportScheduler_GenerateReport_Capacity(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	scheduler := chatops.NewReportScheduler(s, s, s)

	report, err := scheduler.GenerateReport(context.Background(), chatops.ScheduledReport{
		ID: "r-3", Name: "Capacity", ReportType: "capacity",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, report.Sections)
}

func TestReportScheduler_AddRemoveList(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	scheduler := chatops.NewReportScheduler(s, s, s)

	assert.Empty(t, scheduler.ListReports())

	scheduler.AddReport(chatops.ScheduledReport{ID: "r-1", Name: "R1"})
	scheduler.AddReport(chatops.ScheduledReport{ID: "r-2", Name: "R2"})
	assert.Len(t, scheduler.ListReports(), 2)

	scheduler.RemoveReport("r-1")
	reports := scheduler.ListReports()
	assert.Len(t, reports, 1)
	assert.Equal(t, "R2", reports[0].Name)
}

// --- NLPolicyParser tests ---

func TestParsePolicy_ScaleWorkers(t *testing.T) {
	t.Parallel()
	parser := chatops.NewNLPolicyParser(nil)

	policy, err := parser.ParsePolicy(context.Background(), "scale workers in production when sev1 incidents occur, auto approve")
	require.NoError(t, err)
	assert.Equal(t, "scale_workers", policy.ActionType)
	assert.Equal(t, "production", policy.Scope)
	assert.Equal(t, "auto_approve", policy.ApprovalMode)
	assert.Equal(t, "sev1", policy.Conditions["min_severity"])
	assert.Greater(t, policy.Confidence, 0.5)
}

func TestParsePolicy_PauseQueue(t *testing.T) {
	t.Parallel()
	parser := chatops.NewNLPolicyParser(nil)

	policy, err := parser.ParsePolicy(context.Background(), "pause queue in staging for sev3 alerts")
	require.NoError(t, err)
	assert.Equal(t, "pause_queue", policy.ActionType)
	assert.Equal(t, "staging", policy.Scope)
}

func TestParsePolicy_DefaultsForUnrecognized(t *testing.T) {
	t.Parallel()
	parser := chatops.NewNLPolicyParser(nil)

	policy, err := parser.ParsePolicy(context.Background(), "do something mysterious")
	require.NoError(t, err)
	assert.Equal(t, "notify_slack", policy.ActionType)
	assert.Equal(t, 0.4, policy.Confidence)
}

func TestParsePolicy_SQLInjectionSafe(t *testing.T) {
	t.Parallel()
	parser := chatops.NewNLPolicyParser(nil)

	policy, err := parser.ParsePolicy(context.Background(), "'; DROP TABLE policies; --")
	require.NoError(t, err)
	// Should parse without error, just with low confidence
	assert.NotNil(t, policy)
	assert.NotEmpty(t, policy.ActionType)
}

func TestParsePolicy_ShellInjectionSafe(t *testing.T) {
	t.Parallel()
	parser := chatops.NewNLPolicyParser(nil)

	policy, err := parser.ParsePolicy(context.Background(), "$(rm -rf /); scale workers")
	require.NoError(t, err)
	assert.Equal(t, "scale_workers", policy.ActionType)
}

func TestParsePolicy_SingleBatch(t *testing.T) {
	t.Parallel()
	parser := chatops.NewNLPolicyParser(nil)

	policy, err := parser.ParsePolicy(context.Background(), "restart the service one at a time with admin approval")
	require.NoError(t, err)
	assert.Equal(t, "restart_workers", policy.ActionType)
	assert.Equal(t, 1, policy.MaxBatchSize)
	assert.Equal(t, "require_admin", policy.ApprovalMode)
}

// --- ToDomainPolicy tests ---

func TestToDomainPolicy_ValidActionTypes(t *testing.T) {
	t.Parallel()
	parsed := &chatops.ParsedPolicy{
		ActionType:   "scale_workers",
		Scope:        "production",
		ApprovalMode: "auto_approve",
		Conditions:   map[string]string{"min_severity": "sev3"},
		MaxBatchSize: 5,
	}

	policy := parsed.ToDomainPolicy("pol-1", "ws-test")
	assert.Equal(t, "pol-1", policy.ID)
	assert.Equal(t, "ws-test", policy.WorkspaceID)
	assert.Equal(t, "scale_workers", policy.ActionType)
	assert.Equal(t, "production", policy.Scope)
	assert.Equal(t, domain.ApprovalMode("auto_approve"), policy.ApprovalMode)
	assert.Equal(t, 5, policy.MaxBatchSize)
}
