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
