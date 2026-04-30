// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// mockAlertChannel implements AlertChannel for testing.
type mockAlertChannel struct {
	name    string
	sent    []*Alert
	mu      sync.Mutex
	failErr error
}

func (m *mockAlertChannel) Name() string { return m.name }
func (m *mockAlertChannel) Send(_ context.Context, alert *Alert) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	m.sent = append(m.sent, alert)
	return nil
}

func (m *mockAlertChannel) sentCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

func newIncidentEnvelope(entityID, severity string) domain.Envelope {
	return domain.Envelope{
		EventID:     "evt-" + entityID,
		WorkspaceID: "ws-1",
		EntityType:  "incident",
		EntityID:    entityID,
		EventType:   "incident.created",
		OccurredAt:  time.Now(),
		SourceMetadata: map[string]interface{}{
			"severity": severity,
		},
	}
}

func TestProcessIncident_NewAlert(t *testing.T) {
	slack := &mockAlertChannel{name: "slack"}
	am := NewAlertManager(AlertManagerConfig{})
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev3")
	if err := am.ProcessIncident(context.Background(), env); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	alerts := am.ListAlerts("")
	if len(alerts) != 1 {
		t.Fatalf("expected 1 alert, got %d", len(alerts))
	}
	if alerts[0].Status != AlertStatusFiring {
		t.Errorf("expected firing, got %s", alerts[0].Status)
	}
	if alerts[0].Severity != "sev3" {
		t.Errorf("expected sev3, got %s", alerts[0].Severity)
	}
	if slack.sentCount() != 1 {
		t.Errorf("expected 1 notification, got %d", slack.sentCount())
	}
}

func TestProcessIncident_NonIncidentSkipped(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	env := domain.Envelope{EntityType: "queue"}
	if err := am.ProcessIncident(context.Background(), env); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(am.ListAlerts("")) != 0 {
		t.Fatal("expected no alerts for non-incident")
	}
}

func TestProcessIncident_Deduplication(t *testing.T) {
	slack := &mockAlertChannel{name: "slack"}
	am := NewAlertManager(AlertManagerConfig{DedupWindow: 1 * time.Hour})
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev2")
	am.ProcessIncident(context.Background(), env)
	am.ProcessIncident(context.Background(), env)
	am.ProcessIncident(context.Background(), env)

	// Only first should send, rest deduped within window
	if slack.sentCount() != 1 {
		t.Fatalf("expected 1 notification (deduped), got %d", slack.sentCount())
	}

	alerts := am.ListAlerts("")
	if len(alerts) != 1 {
		t.Fatalf("expected 1 alert, got %d", len(alerts))
	}
	if alerts[0].NotifyCount != 3 {
		t.Errorf("expected notify count 3, got %d", alerts[0].NotifyCount)
	}
}

func TestProcessIncident_MaintenanceWindowSuppression(t *testing.T) {
	now := time.Now().UTC()
	am := NewAlertManager(AlertManagerConfig{
		MaintenanceWindows: []MaintenanceWindow{
			{Name: "global", StartTime: now.Add(-1 * time.Hour), EndTime: now.Add(1 * time.Hour)},
		},
	})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev1")
	if err := am.ProcessIncident(context.Background(), env); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(am.ListAlerts("")) != 0 {
		t.Fatal("alert should be suppressed during maintenance")
	}
	if slack.sentCount() != 0 {
		t.Fatal("no notification should be sent during maintenance")
	}
}

func TestProcessIncident_MaintenanceWindowQueueSpecific(t *testing.T) {
	now := time.Now().UTC()
	am := NewAlertManager(AlertManagerConfig{
		MaintenanceWindows: []MaintenanceWindow{
			{Name: "q-maint", StartTime: now.Add(-1 * time.Hour), EndTime: now.Add(1 * time.Hour), QueueIDs: []string{"q-maintenance"}},
		},
	})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	// Alert for non-maintenance queue should proceed
	env := newIncidentEnvelope("q-other", "sev2")
	am.ProcessIncident(context.Background(), env)
	if len(am.ListAlerts("")) != 1 {
		t.Fatal("alert for non-maintenance queue should not be suppressed")
	}

	// Alert for maintenance queue should be suppressed
	env2 := newIncidentEnvelope("q-maintenance", "sev2")
	am.ProcessIncident(context.Background(), env2)
	if len(am.ListAlerts("")) != 1 {
		t.Fatal("alert for maintenance queue should be suppressed")
	}
}

func TestProcessIncident_ExpiredMaintenanceWindow(t *testing.T) {
	now := time.Now().UTC()
	am := NewAlertManager(AlertManagerConfig{
		MaintenanceWindows: []MaintenanceWindow{
			{Name: "expired", StartTime: now.Add(-2 * time.Hour), EndTime: now.Add(-1 * time.Hour)},
		},
	})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev1")
	am.ProcessIncident(context.Background(), env)
	if len(am.ListAlerts("")) != 1 {
		t.Fatal("alert should fire when maintenance window is expired")
	}
}

func TestAcknowledge(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev2")
	am.ProcessIncident(context.Background(), env)

	alerts := am.ListAlerts("")
	if len(alerts) != 1 {
		t.Fatalf("expected 1 alert, got %d", len(alerts))
	}

	if err := am.Acknowledge(alerts[0].ID); err != nil {
		t.Fatalf("acknowledge failed: %v", err)
	}

	alert, _ := am.GetAlert(alerts[0].ID)
	if alert.Status != AlertStatusAcknowledged {
		t.Errorf("expected acknowledged, got %s", alert.Status)
	}
	if alert.AcknowledgedAt.IsZero() {
		t.Error("expected AcknowledgedAt to be set")
	}
}

func TestAcknowledge_NotFound(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	if err := am.Acknowledge("nonexistent"); err == nil {
		t.Fatal("expected error for nonexistent alert")
	}
}

func TestSnooze(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev2")
	am.ProcessIncident(context.Background(), env)

	alerts := am.ListAlerts("")
	if err := am.Snooze(alerts[0].ID, 10*time.Minute); err != nil {
		t.Fatalf("snooze failed: %v", err)
	}

	alert, _ := am.GetAlert(alerts[0].ID)
	if alert.Status != AlertStatusSnoozed {
		t.Errorf("expected snoozed, got %s", alert.Status)
	}
	if alert.SnoozedUntil.Before(time.Now().Add(-1 * time.Second)) {
		t.Error("snoozed_until should be in the future (with 1s buffer for CI)")
	}
}

func TestSnooze_DefaultDuration(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{DefaultSnooze: 45 * time.Minute})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev2")
	am.ProcessIncident(context.Background(), env)

	alerts := am.ListAlerts("")
	am.Snooze(alerts[0].ID, 0) // Zero uses default

	alert, _ := am.GetAlert(alerts[0].ID)
	if alert.Status != AlertStatusSnoozed {
		t.Errorf("expected snoozed, got %s", alert.Status)
	}
}

func TestSnooze_NotFound(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	if err := am.Snooze("nonexistent", time.Minute); err == nil {
		t.Fatal("expected error for nonexistent alert")
	}
}

func TestResolve(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev2")
	am.ProcessIncident(context.Background(), env)

	alerts := am.ListAlerts("")
	if err := am.Resolve(alerts[0].ID); err != nil {
		t.Fatalf("resolve failed: %v", err)
	}

	alert, _ := am.GetAlert(alerts[0].ID)
	if alert.Status != AlertStatusResolved {
		t.Errorf("expected resolved, got %s", alert.Status)
	}
	if alert.ResolvedAt.IsZero() {
		t.Error("expected ResolvedAt to be set")
	}
}

func TestResolve_NotFound(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	if err := am.Resolve("nonexistent"); err == nil {
		t.Fatal("expected error for nonexistent alert")
	}
}

func TestResolve_ReFireResolved(t *testing.T) {
	slack := &mockAlertChannel{name: "slack"}
	am := NewAlertManager(AlertManagerConfig{DedupWindow: 1 * time.Millisecond})
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev2")
	am.ProcessIncident(context.Background(), env)

	alerts := am.ListAlerts("")
	am.Resolve(alerts[0].ID)

	// Wait for dedup window to expire
	time.Sleep(5 * time.Millisecond)

	// Re-fire should transition from resolved to firing
	am.ProcessIncident(context.Background(), env)
	alert, _ := am.GetAlert(alerts[0].ID)
	if alert.Status != AlertStatusFiring {
		t.Errorf("expected re-fired to firing, got %s", alert.Status)
	}
}

func TestProcessIncident_SnoozedSuppressed(t *testing.T) {
	slack := &mockAlertChannel{name: "slack"}
	am := NewAlertManager(AlertManagerConfig{})
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev2")
	am.ProcessIncident(context.Background(), env)

	alerts := am.ListAlerts("")
	am.Snooze(alerts[0].ID, 1*time.Hour)
	initialSent := slack.sentCount()

	// Processing same incident while snoozed should be suppressed
	am.ProcessIncident(context.Background(), env)
	if slack.sentCount() != initialSent {
		t.Fatal("snoozed alert should not generate new notifications")
	}
}

func TestListAlerts_FilterByStatus(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	am.ProcessIncident(context.Background(), newIncidentEnvelope("inc-1", "sev1"))
	am.ProcessIncident(context.Background(), newIncidentEnvelope("inc-2", "sev2"))

	alerts := am.ListAlerts("")
	if len(alerts) != 2 {
		t.Fatalf("expected 2 alerts, got %d", len(alerts))
	}

	// Resolve one
	am.Resolve(alerts[0].ID)

	firing := am.ListAlerts(AlertStatusFiring)
	if len(firing) != 1 {
		t.Fatalf("expected 1 firing, got %d", len(firing))
	}

	resolved := am.ListAlerts(AlertStatusResolved)
	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved, got %d", len(resolved))
	}
}

func TestGetAlert_NotFound(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	_, err := am.GetAlert("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent alert")
	}
}

func TestRoute_SeverityMatching(t *testing.T) {
	tests := []struct {
		severity        string
		expectedChannel string
	}{
		{"sev1", "pagerduty"},
		{"sev2", "slack"},
		{"sev4", "webhook"},
	}

	for _, tt := range tests {
		t.Run(tt.severity, func(t *testing.T) {
			t.Parallel()
			ch := &mockAlertChannel{name: tt.expectedChannel}
			am := NewAlertManager(AlertManagerConfig{})
			am.RegisterChannel(ch)

			env := newIncidentEnvelope("inc-"+tt.severity, tt.severity)
			am.ProcessIncident(context.Background(), env)

			if ch.sentCount() != 1 {
				t.Errorf("expected %s to receive alert for %s", tt.expectedChannel, tt.severity)
			}
		})
	}
}

func TestRoute_ChannelSendFailure(t *testing.T) {
	ch := &mockAlertChannel{name: "slack", failErr: fmt.Errorf("send failed")}
	am := NewAlertManager(AlertManagerConfig{})
	am.RegisterChannel(ch)

	env := newIncidentEnvelope("inc-1", "sev2")
	err := am.ProcessIncident(context.Background(), env)
	if err == nil {
		t.Fatal("expected error when channel fails")
	}
}

func TestRun_ContextCancellation(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	ctx, cancel := context.WithCancel(context.Background())
	sub := make(chan domain.Envelope, 1)

	done := make(chan error, 1)
	go func() { done <- am.Run(ctx, sub) }()

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not exit on context cancellation")
	}
}

func TestRun_ChannelClosed(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	ctx := context.Background()
	sub := make(chan domain.Envelope, 1)

	done := make(chan error, 1)
	go func() { done <- am.Run(ctx, sub) }()

	close(sub)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected nil on channel close, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not exit on channel close")
	}
}

func TestRun_ProcessesEnvelopes(t *testing.T) {
	slack := &mockAlertChannel{name: "slack"}
	am := NewAlertManager(AlertManagerConfig{})
	am.RegisterChannel(slack)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sub := make(chan domain.Envelope, 5)

	go am.Run(ctx, sub)

	sub <- newIncidentEnvelope("inc-1", "sev3")
	time.Sleep(50 * time.Millisecond)

	if slack.sentCount() != 1 {
		t.Fatalf("expected 1 notification, got %d", slack.sentCount())
	}
}

func TestUnsnoozeExpired(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	slack := &mockAlertChannel{name: "slack"}
	am.RegisterChannel(slack)

	env := newIncidentEnvelope("inc-1", "sev2")
	am.ProcessIncident(context.Background(), env)

	alerts := am.ListAlerts("")
	am.Snooze(alerts[0].ID, 1*time.Millisecond)

	time.Sleep(5 * time.Millisecond)
	am.unsnoozeExpired()

	alert, _ := am.GetAlert(alerts[0].ID)
	if alert.Status != AlertStatusFiring {
		t.Errorf("expected unsnoozed to firing, got %s", alert.Status)
	}
}

func TestAddMaintenanceWindow(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	now := time.Now().UTC()
	am.AddMaintenanceWindow(MaintenanceWindow{
		Name:      "test",
		StartTime: now.Add(-1 * time.Hour),
		EndTime:   now.Add(1 * time.Hour),
	})

	env := newIncidentEnvelope("inc-1", "sev1")
	am.ProcessIncident(context.Background(), env)
	if len(am.ListAlerts("")) != 0 {
		t.Fatal("expected alert suppressed by added maintenance window")
	}
}

func TestNewAlertManager_Defaults(t *testing.T) {
	am := NewAlertManager(AlertManagerConfig{})
	if am.cfg.DedupWindow != 15*time.Minute {
		t.Errorf("expected 15m dedup window, got %v", am.cfg.DedupWindow)
	}
	if am.cfg.DefaultSnooze != 30*time.Minute {
		t.Errorf("expected 30m default snooze, got %v", am.cfg.DefaultSnooze)
	}
	if len(am.cfg.RoutingRules) == 0 {
		t.Error("expected default routing rules")
	}
}
