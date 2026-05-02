// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func makeAlertEnvelope(entityID, severity string) domain.Envelope {
	return domain.Envelope{
		EventID:    "evt-" + entityID,
		EntityType: "incident",
		EntityID:   entityID,
		EventType:  "incident.created",
		OccurredAt: time.Now().UTC(),
		SourceMetadata: map[string]interface{}{
			"severity": severity,
		},
	}
}

func newTestAlertEngine() *UnifiedAlertEngine {
	return NewUnifiedAlertEngine(UnifiedAlertConfig{})
}

// --- ProcessAlert tests ---

func TestProcessAlert_Deduplication(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	ctx := context.Background()

	env := makeAlertEnvelope("inc-1", "sev2")

	r1, err := engine.ProcessAlert(ctx, env)
	if err != nil {
		t.Fatalf("first alert: %v", err)
	}
	if r1.IsDuplicate {
		t.Fatal("first alert should not be duplicate")
	}

	r2, err := engine.ProcessAlert(ctx, env)
	if err != nil {
		t.Fatalf("second alert: %v", err)
	}
	if !r2.IsDuplicate {
		t.Fatal("second alert with same ID should be duplicate")
	}
	if r2.GroupID != r1.GroupID {
		t.Fatal("duplicates should be in the same group")
	}
	if r2.AlertCount != 1 {
		t.Fatalf("expected 1 alert in group (deduped), got %d", r2.AlertCount)
	}
}

func TestProcessAlert_NonIncidentSkipped(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()

	env := domain.Envelope{
		EventID:    "evt-q",
		EntityType: "queue",
		EntityID:   "q-1",
	}
	result, err := engine.ProcessAlert(context.Background(), env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Fatal("non-incident events should return nil result")
	}
}

func TestProcessAlert_GroupsByFingerprint(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	ctx := context.Background()

	// Two different incident IDs but same fingerprint → same group
	env1 := domain.Envelope{
		EventID: "evt-1", EntityType: "incident", EntityID: "inc-1",
		EventType:      "incident.created",
		SourceMetadata: map[string]interface{}{"fingerprint": "fp-abc", "severity": "sev2"},
	}
	env2 := domain.Envelope{
		EventID: "evt-2", EntityType: "incident", EntityID: "inc-2",
		EventType:      "incident.created",
		SourceMetadata: map[string]interface{}{"fingerprint": "fp-abc", "severity": "sev2"},
	}

	r1, _ := engine.ProcessAlert(ctx, env1)
	r2, _ := engine.ProcessAlert(ctx, env2)

	if r1.GroupID != r2.GroupID {
		t.Fatal("same fingerprint should be in same group")
	}
	if r2.AlertCount != 2 {
		t.Fatalf("expected 2 alerts in group, got %d", r2.AlertCount)
	}
}

func TestProcessAlert_SeverityUpgrade(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	ctx := context.Background()

	env1 := domain.Envelope{
		EventID: "evt-1", EntityType: "incident", EntityID: "inc-1",
		EventType:      "incident.created",
		SourceMetadata: map[string]interface{}{"fingerprint": "fp-sev", "severity": "sev3"},
	}
	engine.ProcessAlert(ctx, env1)

	env2 := domain.Envelope{
		EventID: "evt-2", EntityType: "incident", EntityID: "inc-2",
		EventType:      "incident.created",
		SourceMetadata: map[string]interface{}{"fingerprint": "fp-sev", "severity": "sev1"},
	}
	engine.ProcessAlert(ctx, env2)

	groups := engine.ListGroups()
	found := false
	for _, g := range groups {
		if g.GroupKey == "fp-sev" {
			found = true
			if g.Severity != "sev1" {
				t.Fatalf("expected severity upgraded to sev1, got %s", g.Severity)
			}
		}
	}
	if !found {
		t.Fatal("expected group with key fp-sev")
	}
}

// --- CheckEscalations tests ---

func TestCheckEscalations_TriggersAtSLAThreshold(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{
		Chains: []EscalationChain{
			{
				ID: "test-chain", Name: "Test", Severity: []string{"sev1"},
				Levels: []EscalationLevel{
					{Level: 1, Name: "L1", Channels: []string{"slack"}, SLADuration: 1 * time.Millisecond, AutoEscalate: true},
					{Level: 2, Name: "L2", Channels: []string{"pagerduty"}, SLADuration: 1 * time.Hour, AutoEscalate: true},
				},
			},
		},
	})

	env := makeAlertEnvelope("inc-esc", "sev1")
	engine.ProcessAlert(context.Background(), env)

	time.Sleep(5 * time.Millisecond)

	escalations := engine.CheckEscalations(context.Background())
	if len(escalations) == 0 {
		t.Fatal("expected escalation after SLA breach")
	}
	if escalations[0].FromLevel != 1 || escalations[0].ToLevel != 2 {
		t.Fatalf("expected L1→L2, got L%d→L%d", escalations[0].FromLevel, escalations[0].ToLevel)
	}
}

func TestCheckEscalations_SkipsAcknowledged(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{
		Chains: []EscalationChain{
			{
				ID: "test", Severity: []string{"sev1"},
				Levels: []EscalationLevel{
					{Level: 1, Channels: []string{"slack"}, SLADuration: 1 * time.Millisecond, AutoEscalate: true},
					{Level: 2, Channels: []string{"pagerduty"}, SLADuration: 1 * time.Millisecond, AutoEscalate: true},
				},
			},
		},
	})

	env := makeAlertEnvelope("inc-ack", "sev1")
	result, _ := engine.ProcessAlert(context.Background(), env)

	engine.AcknowledgeGroup(result.GroupID, "ops-user")

	time.Sleep(5 * time.Millisecond)
	escalations := engine.CheckEscalations(context.Background())
	if len(escalations) != 0 {
		t.Fatalf("acknowledged group should not escalate, got %d escalations", len(escalations))
	}
}

// --- AcknowledgeGroup tests ---

func TestAcknowledgeGroup_Success(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	result, _ := engine.ProcessAlert(context.Background(), makeAlertEnvelope("inc-a", "sev2"))

	err := engine.AcknowledgeGroup(result.GroupID, "ops-user")
	if err != nil {
		t.Fatalf("AcknowledgeGroup failed: %v", err)
	}

	groups := engine.ListGroups()
	for _, g := range groups {
		if g.ID == result.GroupID {
			if !g.Acknowledged {
				t.Fatal("group should be acknowledged")
			}
			if g.AcknowledgedBy != "ops-user" {
				t.Fatalf("expected ops-user, got %s", g.AcknowledgedBy)
			}
		}
	}
}

func TestAcknowledgeGroup_NotFound(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	err := engine.AcknowledgeGroup("nonexistent", "user")
	if err == nil {
		t.Fatal("expected error for nonexistent group")
	}
}

// --- ResolveGroup tests ---

func TestResolveGroup(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	result, _ := engine.ProcessAlert(context.Background(), makeAlertEnvelope("inc-r", "sev3"))

	err := engine.ResolveGroup(result.GroupID)
	if err != nil {
		t.Fatalf("ResolveGroup failed: %v", err)
	}

	groups := engine.ListGroups()
	for _, g := range groups {
		if g.ID == result.GroupID && !g.Resolved {
			t.Fatal("group should be resolved")
		}
	}
}

// --- Suppression tests ---

func TestSuppression_BlocksMatchingAlerts(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	engine.AddSuppression(SuppressionConfig{
		ID:            "supp-1",
		Name:          "test-suppress",
		MatchSeverity: []string{"sev4"},
		Reason:        "maintenance",
	})

	env := makeAlertEnvelope("inc-supp", "sev4")
	result, _ := engine.ProcessAlert(context.Background(), env)
	if !result.Suppressed {
		t.Fatal("alert should be suppressed")
	}
}

func TestSuppression_AllowsNonMatching(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	engine.AddSuppression(SuppressionConfig{
		ID:            "supp-2",
		Name:          "test-suppress",
		MatchSeverity: []string{"sev5"},
		Reason:        "maintenance",
	})

	env := makeAlertEnvelope("inc-pass", "sev1")
	result, _ := engine.ProcessAlert(context.Background(), env)
	if result.Suppressed {
		t.Fatal("non-matching alert should not be suppressed")
	}
}

func TestSuppression_Expired(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	engine.AddSuppression(SuppressionConfig{
		ID:            "supp-exp",
		Name:          "expired-rule",
		MatchSeverity: []string{"sev3"},
		ExpiresAt:     time.Now().Add(-1 * time.Hour),
		Reason:        "old maintenance",
	})

	env := makeAlertEnvelope("inc-exp", "sev3")
	result, _ := engine.ProcessAlert(context.Background(), env)
	if result.Suppressed {
		t.Fatal("expired suppression should not block")
	}
}

func TestListSuppressions_FiltersExpired(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	engine.AddSuppression(SuppressionConfig{ID: "active", Name: "active"})
	engine.AddSuppression(SuppressionConfig{ID: "expired", Name: "expired", ExpiresAt: time.Now().Add(-1 * time.Hour)})

	active := engine.ListSuppressions()
	if len(active) != 1 {
		t.Fatalf("expected 1 active suppression, got %d", len(active))
	}
	if active[0].ID != "active" {
		t.Fatalf("expected active suppression, got %s", active[0].ID)
	}
}

// --- Rotation tests ---

func TestRegisterAndListRotations(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	engine.RegisterRotation(OnCallRotation{ID: "rot-1", Name: "Alpha"})
	engine.RegisterRotation(OnCallRotation{ID: "rot-2", Name: "Bravo"})

	rotations := engine.ListRotations()
	if len(rotations) != 2 {
		t.Fatalf("expected 2 rotations, got %d", len(rotations))
	}
}

func TestSyncRotation(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	engine.RegisterRotation(OnCallRotation{ID: "rot-1", Name: "Primary"})

	err := engine.SyncRotation("rot-1", []OnCallPerson{
		{Name: "Alice", Email: "alice@example.com"},
	})
	if err != nil {
		t.Fatalf("SyncRotation failed: %v", err)
	}

	onCall, _ := engine.GetCurrentOnCall("rot-1")
	if len(onCall) != 1 || onCall[0].Name != "Alice" {
		t.Fatalf("expected Alice on call, got %v", onCall)
	}
}

func TestSyncRotation_NotFound(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	err := engine.SyncRotation("nonexistent", nil)
	if err == nil {
		t.Fatal("expected error for nonexistent rotation")
	}
}

// --- TeamResolver tests ---

func TestTeamResolver_ExactMatch(t *testing.T) {
	t.Parallel()
	tr := NewTeamResolver([]TeamMapping{
		{Pattern: "payments", Team: "payments-team", Channel: "#payments", Priority: 1},
	})

	m := tr.Resolve("payments-queue", "")
	if m == nil {
		t.Fatal("expected match")
	}
	if m.Team != "payments-team" {
		t.Fatalf("expected payments-team, got %s", m.Team)
	}
}

func TestTeamResolver_WildcardMatch(t *testing.T) {
	t.Parallel()
	tr := NewTeamResolver([]TeamMapping{
		{Pattern: "payments*", Team: "payments-team", Channel: "#payments", Priority: 1},
	})

	m := tr.Resolve("payments-critical", "")
	if m == nil {
		t.Fatal("expected wildcard match")
	}
	if m.Team != "payments-team" {
		t.Fatalf("expected payments-team, got %s", m.Team)
	}
}

func TestTeamResolver_NoMatch(t *testing.T) {
	t.Parallel()
	tr := NewTeamResolver([]TeamMapping{
		{Pattern: "payments", Team: "payments-team", Priority: 1},
	})

	m := tr.Resolve("emails-queue", "email-service")
	if m != nil {
		t.Fatalf("expected no match, got %+v", m)
	}
}

func TestTeamResolver_PriorityOrder(t *testing.T) {
	t.Parallel()
	tr := NewTeamResolver([]TeamMapping{
		{Pattern: "pay", Team: "generic", Priority: 1},
		{Pattern: "payments", Team: "payments-team", Priority: 10},
	})

	m := tr.Resolve("payments-queue", "")
	if m == nil || m.Team != "payments-team" {
		t.Fatalf("expected higher priority match payments-team, got %v", m)
	}
}

func TestTeamResolver_AddMapping(t *testing.T) {
	t.Parallel()
	tr := NewTeamResolver(nil)
	tr.AddMapping(TeamMapping{Pattern: "new-pattern", Team: "new-team", Priority: 1})

	m := tr.Resolve("new-pattern-queue", "")
	if m == nil || m.Team != "new-team" {
		t.Fatal("expected match after AddMapping")
	}
}

// --- NotificationDeduplicator tests ---

func TestDeduplicator_ShouldNotify_FirstCall(t *testing.T) {
	t.Parallel()
	d := NewNotificationDeduplicator(5 * time.Minute)
	if !d.ShouldNotify("key-1") {
		t.Fatal("first notification should be allowed")
	}
}

func TestDeduplicator_ShouldNotify_WithinWindow(t *testing.T) {
	t.Parallel()
	d := NewNotificationDeduplicator(5 * time.Minute)
	d.ShouldNotify("key-1")
	if d.ShouldNotify("key-1") {
		t.Fatal("duplicate within window should be suppressed")
	}
}

func TestDeduplicator_ShouldNotify_OutsideWindow(t *testing.T) {
	t.Parallel()
	d := NewNotificationDeduplicator(1 * time.Millisecond)
	d.ShouldNotify("key-1")
	time.Sleep(5 * time.Millisecond)
	if !d.ShouldNotify("key-1") {
		t.Fatal("notification after window should be allowed")
	}
}

func TestDeduplicator_Stats(t *testing.T) {
	t.Parallel()
	d := NewNotificationDeduplicator(5 * time.Minute)
	d.ShouldNotify("key-1")
	d.ShouldNotify("key-1") // suppressed
	d.ShouldNotify("key-2")

	stats := d.Stats()
	if stats.ActiveKeys != 2 {
		t.Fatalf("expected 2 active keys, got %d", stats.ActiveKeys)
	}
	if stats.TotalSuppressed != 1 {
		t.Fatalf("expected 1 suppressed, got %d", stats.TotalSuppressed)
	}
}

func TestDeduplicator_Cleanup(t *testing.T) {
	t.Parallel()
	d := NewNotificationDeduplicator(1 * time.Millisecond)
	d.ShouldNotify("key-old")
	time.Sleep(5 * time.Millisecond)
	d.ShouldNotify("key-new")

	removed := d.Cleanup()
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}
}

func TestDeduplicator_DefaultWindow(t *testing.T) {
	t.Parallel()
	d := NewNotificationDeduplicator(0) // should use default 5 min
	if d.window != 5*time.Minute {
		t.Fatalf("expected default window 5m, got %v", d.window)
	}
}

// --- ProgressiveEscalation tests ---

func TestProgressiveEscalation_Track(t *testing.T) {
	t.Parallel()
	pe := NewProgressiveEscalation()
	tracker := pe.Track("group-1", "sev2")
	if tracker.GroupKey != "group-1" {
		t.Fatalf("expected group-1, got %s", tracker.GroupKey)
	}
	if tracker.CurrentLevel != 1 {
		t.Fatalf("expected level 1, got %d", tracker.CurrentLevel)
	}
}

func TestProgressiveEscalation_TrackIdempotent(t *testing.T) {
	t.Parallel()
	pe := NewProgressiveEscalation()
	t1 := pe.Track("group-1", "sev2")
	t2 := pe.Track("group-1", "sev2")
	if t1 != t2 {
		t.Fatal("Track should return existing tracker")
	}
}

func TestProgressiveEscalation_NeverSuppressSev1(t *testing.T) {
	t.Parallel()
	pe := NewProgressiveEscalation()
	pe.Track("sev1-group", "sev1")

	// Wait for SLA to breach
	pe.mu.Lock()
	pe.active["sev1-group"].SLADeadline = time.Now().Add(-1 * time.Second)
	pe.mu.Unlock()

	events := pe.CheckEscalations()

	hasSLABreach := false
	for _, ev := range events {
		if ev.GroupKey == "sev1-group" && ev.Type == "sla_breach" {
			hasSLABreach = true
		}
	}
	if !hasSLABreach {
		t.Fatal("sev1 SLA breach should never be suppressed")
	}
}

func TestProgressiveEscalation_NeverSuppressCritical(t *testing.T) {
	t.Parallel()
	pe := NewProgressiveEscalation()
	pe.Track("critical-group", "critical")

	pe.mu.Lock()
	pe.active["critical-group"].SLADeadline = time.Now().Add(-1 * time.Second)
	pe.mu.Unlock()

	events := pe.CheckEscalations()
	hasBreach := false
	for _, ev := range events {
		if ev.GroupKey == "critical-group" && ev.Type == "sla_breach" {
			hasBreach = true
		}
	}
	if !hasBreach {
		t.Fatal("critical severity SLA breach should never be suppressed")
	}
}

func TestProgressiveEscalation_Acknowledge(t *testing.T) {
	t.Parallel()
	pe := NewProgressiveEscalation()
	pe.Track("group-ack", "sev2")

	err := pe.Acknowledge("group-ack", "ops-user")
	if err != nil {
		t.Fatalf("Acknowledge failed: %v", err)
	}

	// Force SLA breach
	pe.mu.Lock()
	pe.active["group-ack"].SLADeadline = time.Now().Add(-1 * time.Second)
	pe.mu.Unlock()

	events := pe.CheckEscalations()
	for _, ev := range events {
		if ev.GroupKey == "group-ack" {
			t.Fatal("acknowledged group should not escalate")
		}
	}
}

func TestProgressiveEscalation_Acknowledge_NotFound(t *testing.T) {
	t.Parallel()
	pe := NewProgressiveEscalation()
	err := pe.Acknowledge("nonexistent", "user")
	if err == nil {
		t.Fatal("expected error for nonexistent group")
	}
}

func TestProgressiveEscalation_Resolve(t *testing.T) {
	t.Parallel()
	pe := NewProgressiveEscalation()
	pe.Track("group-res", "sev3")
	pe.Resolve("group-res")

	events := pe.CheckEscalations()
	for _, ev := range events {
		if ev.GroupKey == "group-res" {
			t.Fatal("resolved group should not appear in escalations")
		}
	}
}

// --- Concurrent access tests ---

func TestConcurrent_AlertProcessing(t *testing.T) {
	t.Parallel()
	engine := newTestAlertEngine()
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			env := makeAlertEnvelope("inc-conc", "sev2")
			engine.ProcessAlert(ctx, env)
			engine.CheckEscalations(ctx)
			_ = engine.ListGroups()
		}(i)
	}
	wg.Wait()
}

func TestConcurrent_ProgressiveEscalation(t *testing.T) {
	t.Parallel()
	pe := NewProgressiveEscalation()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			pe.Track("group-conc", "sev2")
			pe.CheckEscalations()
		}(i)
	}
	wg.Wait()
}
