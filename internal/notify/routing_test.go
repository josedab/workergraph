// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

type mockSender struct {
	name  string
	sent  []domain.Envelope
	fail  bool
}

func (m *mockSender) Send(_ context.Context, env domain.Envelope) error {
	if m.fail {
		return fmt.Errorf("mock send failure")
	}
	m.sent = append(m.sent, env)
	return nil
}

func (m *mockSender) Name() string { return m.name }

func incidentEnvelope(id, severity, incType string) domain.Envelope {
	return domain.Envelope{
		EventID:     "evt-" + id,
		EntityID:    id,
		EntityType:  "incident",
		EventType:   "incident.created",
		WorkspaceID: "ws-1",
		OccurredAt:  time.Now(),
		SourceMetadata: map[string]interface{}{
			"severity":    severity,
			"inc_type":    incType,
			"fingerprint": "fp-" + id,
		},
	}
}

func TestAlertRouter_Route_DefaultRouting(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{})
	slack := &mockSender{name: "slack"}
	pd := &mockSender{name: "pagerduty"}
	router.RegisterChannel("slack", slack)
	router.RegisterChannel("pagerduty", pd)

	env := incidentEnvelope("inc-1", "sev1", "backlog_growth")
	result, err := router.Route(context.Background(), env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Snoozed {
		t.Fatal("expected not snoozed")
	}
	if len(result.Channels) < 2 {
		t.Fatalf("sev1 should route to slack+pagerduty, got %v", result.Channels)
	}
	if len(slack.sent) != 1 {
		t.Fatalf("expected 1 slack message, got %d", len(slack.sent))
	}
	if len(pd.sent) != 1 {
		t.Fatalf("expected 1 pagerduty message, got %d", len(pd.sent))
	}
}

func TestAlertRouter_Route_RuleMatching(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{
		Rules: []AdvancedRoutingRule{
			{
				ID:            "critical-alerts",
				Name:          "Critical Alerts",
				Severity:      []string{"sev1"},
				IncidentTypes: []string{"backlog_growth"},
				Channels:      []string{"pagerduty"},
			},
		},
	})
	pd := &mockSender{name: "pagerduty"}
	router.RegisterChannel("pagerduty", pd)

	env := incidentEnvelope("inc-2", "sev1", "backlog_growth")
	result, err := router.Route(context.Background(), env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.MatchedRules) != 1 || result.MatchedRules[0] != "critical-alerts" {
		t.Fatalf("expected rule 'critical-alerts' matched, got %v", result.MatchedRules)
	}
}

func TestAlertRouter_FlappingDetection(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{
		FatigueWindow:     1 * time.Hour,
		FlappingThreshold: 3,
		AutoSnoozeDuration: 5 * time.Minute,
	})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	// Send 3 alerts with same fingerprint to trigger flapping
	for i := 0; i < 3; i++ {
		env := incidentEnvelope("inc-flap", "sev3", "retry_storm")
		env.SourceMetadata["fingerprint"] = "flap-fp"
		router.Route(context.Background(), env)
	}

	// 4th alert should be snoozed
	env := incidentEnvelope("inc-flap", "sev3", "retry_storm")
	env.SourceMetadata["fingerprint"] = "flap-fp"
	result, _ := router.Route(context.Background(), env)
	if !result.Snoozed {
		t.Fatal("expected alert to be snoozed after flapping detection")
	}
}

func TestAlertRouter_ManualSnooze(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{})

	router.SnoozeAlert("fp-manual", 10*time.Minute)

	env := incidentEnvelope("inc-snooze", "sev2", "stalled_queue")
	env.SourceMetadata["fingerprint"] = "fp-manual"
	result, _ := router.Route(context.Background(), env)
	if !result.Snoozed {
		t.Fatal("expected manually snoozed alert")
	}
}

func TestAlertRouter_Acknowledge(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	env := incidentEnvelope("inc-ack", "sev3", "heartbeat_gap")
	router.Route(context.Background(), env)

	if !router.AcknowledgeAlert("inc-ack") {
		t.Fatal("expected acknowledge to succeed")
	}
	if router.AcknowledgeAlert("nonexistent") {
		t.Fatal("expected acknowledge to fail for nonexistent alert")
	}
}

func TestAlertRouter_NonIncidentSkipped(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{})
	env := domain.Envelope{EntityType: "queue"}
	result, err := router.Route(context.Background(), env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Fatal("expected nil result for non-incident")
	}
}

func TestAlertRouter_Escalation(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{
		Rules: []AdvancedRoutingRule{
			{
				ID:            "fast-escalate",
				Severity:      []string{"sev1"},
				Channels:      []string{"slack"},
				EscalateAfter: 1 * time.Millisecond,
				EscalateTo:    []string{"pagerduty"},
			},
		},
	})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	env := incidentEnvelope("inc-esc", "sev1", "backlog_growth")
	router.Route(context.Background(), env)

	time.Sleep(5 * time.Millisecond)
	escalations := router.CheckEscalations(context.Background())
	if len(escalations) != 1 {
		t.Fatalf("expected 1 escalation, got %d", len(escalations))
	}
	if escalations[0].IncidentID != "inc-esc" {
		t.Fatalf("expected escalation for inc-esc, got %s", escalations[0].IncidentID)
	}
}

func TestAlertRouter_RuleMatches_QueuePatterns(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{
		Rules: []AdvancedRoutingRule{
			{
				ID:            "queue-rule",
				QueuePatterns: []string{"payment"},
				Channels:      []string{"pagerduty"},
			},
		},
	})
	pd := &mockSender{name: "pagerduty"}
	router.RegisterChannel("pagerduty", pd)

	// Matching queue
	env := incidentEnvelope("payment-q", "sev2", "backlog_growth")
	result, err := router.Route(context.Background(), env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.MatchedRules) != 1 || result.MatchedRules[0] != "queue-rule" {
		t.Fatalf("expected queue-rule matched, got %v", result.MatchedRules)
	}

	// Non-matching queue
	env2 := incidentEnvelope("email-q", "sev2", "backlog_growth")
	result2, _ := router.Route(context.Background(), env2)
	for _, r := range result2.MatchedRules {
		if r == "queue-rule" {
			t.Fatal("queue-rule should not match email-q")
		}
	}
}

func TestAlertRouter_RuleMatches_TeamOwners(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{
		Rules: []AdvancedRoutingRule{
			{
				ID:         "team-rule",
				TeamOwners: []string{"platform"},
				Channels:   []string{"slack"},
			},
		},
	})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	env := incidentEnvelope("inc-1", "sev2", "backlog_growth")
	env.SourceMetadata["owner"] = "platform"
	result, _ := router.Route(context.Background(), env)
	if len(result.MatchedRules) != 1 || result.MatchedRules[0] != "team-rule" {
		t.Fatalf("expected team-rule matched, got %v", result.MatchedRules)
	}

	// No owner set
	env2 := incidentEnvelope("inc-2", "sev2", "backlog_growth")
	result2, _ := router.Route(context.Background(), env2)
	for _, r := range result2.MatchedRules {
		if r == "team-rule" {
			t.Fatal("team-rule should not match without owner")
		}
	}
}

func TestAlertRouter_RuleMatches_IncidentTypes(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{
		Rules: []AdvancedRoutingRule{
			{
				ID:            "type-rule",
				IncidentTypes: []string{"retry_storm"},
				Channels:      []string{"slack"},
			},
		},
	})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	env := incidentEnvelope("inc-1", "sev2", "retry_storm")
	result, _ := router.Route(context.Background(), env)
	if len(result.MatchedRules) != 1 || result.MatchedRules[0] != "type-rule" {
		t.Fatalf("expected type-rule matched, got %v", result.MatchedRules)
	}

	env2 := incidentEnvelope("inc-2", "sev2", "backlog_growth")
	result2, _ := router.Route(context.Background(), env2)
	for _, r := range result2.MatchedRules {
		if r == "type-rule" {
			t.Fatal("type-rule should not match backlog_growth")
		}
	}
}

func TestAlertRouter_GetFatigueMetrics(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	// No metrics yet
	_, ok := router.GetFatigueMetrics("fp-1")
	if ok {
		t.Fatal("expected no metrics for unknown fingerprint")
	}

	// Route an alert to create fatigue tracking
	env := incidentEnvelope("inc-1", "sev2", "backlog_growth")
	env.SourceMetadata["fingerprint"] = "fp-1"
	router.Route(context.Background(), env)

	m, ok := router.GetFatigueMetrics("fp-1")
	if !ok {
		t.Fatal("expected fatigue metrics after alert")
	}
	if m.AlertCount != 1 {
		t.Errorf("expected alert count 1, got %d", m.AlertCount)
	}
	if m.TriggerCount != 1 {
		t.Errorf("expected trigger count 1, got %d", m.TriggerCount)
	}
}

func TestAlertRouter_ListAlertStates(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	// No states yet
	states := router.ListAlertStates()
	if len(states) != 0 {
		t.Fatalf("expected 0 states, got %d", len(states))
	}

	// Route alerts
	router.Route(context.Background(), incidentEnvelope("inc-1", "sev1", "backlog_growth"))
	router.Route(context.Background(), incidentEnvelope("inc-2", "sev2", "retry_storm"))

	states = router.ListAlertStates()
	if len(states) != 2 {
		t.Fatalf("expected 2 states, got %d", len(states))
	}
	// Should be sorted by LastAlerted descending
	if states[0].LastAlerted.Before(states[1].LastAlerted) {
		t.Error("expected sorted by LastAlerted descending")
	}
}

func TestAlertRouter_RunEscalationLoop_ContextCancellation(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{EscalationCheck: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		router.RunEscalationLoop(ctx)
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunEscalationLoop did not exit on context cancel")
	}
}

func TestAlertRouter_TrackFatigue_WindowRollover(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{
		FatigueWindow:     1 * time.Millisecond,
		FlappingThreshold: 100,
	})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	env := incidentEnvelope("inc-1", "sev2", "backlog_growth")
	env.SourceMetadata["fingerprint"] = "fp-rollover"
	router.Route(context.Background(), env)
	router.Route(context.Background(), env)

	// Wait for window to expire
	time.Sleep(5 * time.Millisecond)

	// Route again - should reset window
	router.Route(context.Background(), env)

	m, ok := router.GetFatigueMetrics("fp-rollover")
	if !ok {
		t.Fatal("expected fatigue metrics")
	}
	if m.AlertCount != 1 {
		t.Errorf("expected alert count reset to 1 after window rollover, got %d", m.AlertCount)
	}
}

func TestAlertRouter_SendFailure(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{})
	failing := &mockSender{name: "slack", fail: true}
	router.RegisterChannel("slack", failing)

	env := incidentEnvelope("inc-1", "sev3", "backlog_growth")
	_, err := router.Route(context.Background(), env)
	if err == nil {
		t.Fatal("expected error when channel fails")
	}
}

func TestAlertRouter_EscalationNotTriggeredWhenAcknowledged(t *testing.T) {
	router := NewAlertRouter(RoutingConfig{
		Rules: []AdvancedRoutingRule{
			{
				ID:            "esc-rule",
				Severity:      []string{"sev1"},
				Channels:      []string{"slack"},
				EscalateAfter: 1 * time.Millisecond,
				EscalateTo:    []string{"pagerduty"},
			},
		},
	})
	slack := &mockSender{name: "slack"}
	router.RegisterChannel("slack", slack)

	env := incidentEnvelope("inc-ack-esc", "sev1", "backlog_growth")
	router.Route(context.Background(), env)
	router.AcknowledgeAlert("inc-ack-esc")

	time.Sleep(5 * time.Millisecond)
	escalations := router.CheckEscalations(context.Background())
	if len(escalations) != 0 {
		t.Fatal("acknowledged alerts should not be escalated")
	}
}
