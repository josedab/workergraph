// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
)

func makeIncidentEnvelope(entityID, fingerprint, severity, incType string) domain.Envelope {
	meta := map[string]interface{}{
		"fingerprint": fingerprint,
		"severity":    severity,
		"inc_type":    incType,
	}
	return domain.Envelope{
		EventID:        "evt-" + entityID,
		EntityType:     "incident",
		EntityID:       entityID,
		EventType:      "incident.triggered",
		SourceMetadata: meta,
		Normalized:     domain.NormalizedData{QueueID: "q-1"},
	}
}

func TestProcessAlert_CreatesNewGroup(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})
	ctx := context.Background()

	env := makeIncidentEnvelope("inc-1", "fp-1", "sev2", "backlog_growth")
	result, err := engine.ProcessAlert(ctx, env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.GroupID == "" {
		t.Error("expected non-empty group ID")
	}
	if result.AlertCount != 1 {
		t.Errorf("expected 1 alert, got %d", result.AlertCount)
	}
	if result.IsDuplicate {
		t.Error("first alert should not be a duplicate")
	}
}

func TestProcessAlert_DeduplicatesByFingerprint(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})
	ctx := context.Background()

	env := makeIncidentEnvelope("inc-1", "fp-same", "sev3", "retry_storm")
	engine.ProcessAlert(ctx, env)

	// Same entity ID = duplicate
	result, err := engine.ProcessAlert(ctx, env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsDuplicate {
		t.Error("same entity ID should be detected as duplicate")
	}
	if result.AlertCount != 1 {
		t.Errorf("deduplication should keep count at 1, got %d", result.AlertCount)
	}
}

func TestProcessAlert_UpgradesSeverityOnHigherSev(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})
	ctx := context.Background()

	// Start with sev3
	env1 := makeIncidentEnvelope("inc-1", "fp-upgrade", "sev3", "backlog_growth")
	engine.ProcessAlert(ctx, env1)

	// Higher severity alert with same fingerprint but different entity ID
	env2 := makeIncidentEnvelope("inc-2", "fp-upgrade", "sev1", "backlog_growth")
	engine.ProcessAlert(ctx, env2)

	groups := engine.ListGroups()
	found := false
	for _, g := range groups {
		if g.GroupKey == "fp-upgrade" {
			found = true
			if g.Severity != "sev1" {
				t.Errorf("expected severity upgrade to sev1, got %s", g.Severity)
			}
		}
	}
	if !found {
		t.Error("expected to find group with key fp-upgrade")
	}
}

func TestCheckEscalations_EscalatesAfterSLABreach(t *testing.T) {
	t.Parallel()
	chains := []EscalationChain{
		{
			ID: "test-chain", Name: "Test", Severity: []string{"sev1"},
			Levels: []EscalationLevel{
				{Level: 1, Name: "L1", Channels: []string{"slack"}, SLADuration: 1 * time.Millisecond, AutoEscalate: true},
				{Level: 2, Name: "L2", Channels: []string{"pagerduty"}, SLADuration: 5 * time.Minute, AutoEscalate: true},
			},
		},
	}
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{Chains: chains})
	ctx := context.Background()

	env := makeIncidentEnvelope("inc-esc", "fp-esc", "sev1", "backlog_growth")
	engine.ProcessAlert(ctx, env)

	// Wait for SLA breach then verify escalation
	var escalations []GroupEscalation
	require.Eventually(t, func() bool {
		escalations = engine.CheckEscalations(ctx)
		return len(escalations) > 0
	}, 5*time.Second, time.Millisecond)

	if escalations[0].FromLevel != 1 || escalations[0].ToLevel != 2 {
		t.Errorf("expected escalation from 1 to 2, got %d to %d", escalations[0].FromLevel, escalations[0].ToLevel)
	}
}

func TestCheckEscalations_SkipsAcknowledgedGroups(t *testing.T) {
	t.Parallel()
	chains := []EscalationChain{
		{
			ID: "test-chain", Name: "Test", Severity: []string{"sev1"},
			Levels: []EscalationLevel{
				{Level: 1, Name: "L1", Channels: []string{"slack"}, SLADuration: 1 * time.Millisecond, AutoEscalate: true},
				{Level: 2, Name: "L2", Channels: []string{"pagerduty"}, SLADuration: 5 * time.Minute, AutoEscalate: true},
			},
		},
	}
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{Chains: chains})
	ctx := context.Background()

	env := makeIncidentEnvelope("inc-ack", "fp-ack", "sev1", "backlog_growth")
	result, _ := engine.ProcessAlert(ctx, env)
	engine.AcknowledgeGroup(result.GroupID, "user@example.com")

	// SLA is 1ms — verify no escalation occurs even after it expires
	require.Never(t, func() bool {
		escalations := engine.CheckEscalations(ctx)
		return len(escalations) > 0
	}, 50*time.Millisecond, 2*time.Millisecond)
}

func TestCheckEscalations_SkipsResolvedGroups(t *testing.T) {
	t.Parallel()
	chains := []EscalationChain{
		{
			ID: "test-chain", Name: "Test", Severity: []string{"sev1"},
			Levels: []EscalationLevel{
				{Level: 1, Name: "L1", Channels: []string{"slack"}, SLADuration: 1 * time.Millisecond, AutoEscalate: true},
				{Level: 2, Name: "L2", Channels: []string{"pagerduty"}, SLADuration: 5 * time.Minute, AutoEscalate: true},
			},
		},
	}
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{Chains: chains})
	ctx := context.Background()

	env := makeIncidentEnvelope("inc-res", "fp-res", "sev1", "backlog_growth")
	result, _ := engine.ProcessAlert(ctx, env)
	engine.ResolveGroup(result.GroupID)

	// SLA is 1ms — verify no escalation occurs even after it expires
	require.Never(t, func() bool {
		escalations := engine.CheckEscalations(ctx)
		return len(escalations) > 0
	}, 50*time.Millisecond, 2*time.Millisecond)
}

func TestAcknowledgeGroup_SetsFlag(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})
	ctx := context.Background()

	env := makeIncidentEnvelope("inc-a1", "fp-a1", "sev2", "backlog_growth")
	result, _ := engine.ProcessAlert(ctx, env)

	err := engine.AcknowledgeGroup(result.GroupID, "oncall@example.com")
	if err != nil {
		t.Fatalf("acknowledge: %v", err)
	}

	groups := engine.ListGroups()
	for _, g := range groups {
		if g.ID == result.GroupID {
			if !g.Acknowledged {
				t.Error("expected group to be acknowledged")
			}
			if g.AcknowledgedBy != "oncall@example.com" {
				t.Errorf("expected acknowledgedBy oncall@example.com, got %s", g.AcknowledgedBy)
			}
		}
	}
}

func TestAcknowledgeGroup_ErrorForUnknown(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})

	err := engine.AcknowledgeGroup("nonexistent-group", "user")
	if err == nil {
		t.Fatal("expected error for unknown group")
	}
}

func TestAddSuppression_BlocksMatchingAlerts(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})
	ctx := context.Background()

	engine.AddSuppression(SuppressionConfig{
		ID:            "sup-1",
		Name:          "Suppress sev5",
		MatchSeverity: []string{"sev5"},
		Duration:      1 * time.Hour,
		Reason:        "known noise",
	})

	env := makeIncidentEnvelope("inc-sup", "fp-sup", "sev5", "backlog_growth")
	result, err := engine.ProcessAlert(ctx, env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || !result.Suppressed {
		t.Error("alert matching suppression rule should be suppressed")
	}
}

func TestAddSuppression_Expiry(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})

	engine.AddSuppression(SuppressionConfig{
		ID:            "sup-exp",
		Name:          "Expired rule",
		MatchSeverity: []string{"sev3"},
		CreatedAt:     time.Now().Add(-2 * time.Hour),
		ExpiresAt:     time.Now().Add(-1 * time.Hour),
		Reason:        "past",
	})

	active := engine.ListSuppressions()
	if len(active) != 0 {
		t.Errorf("expired suppression should not appear in active list, got %d", len(active))
	}
}

func TestRemoveSuppression(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})

	engine.AddSuppression(SuppressionConfig{
		ID: "sup-rm", Name: "To remove", Duration: 1 * time.Hour, Reason: "test",
	})

	err := engine.RemoveSuppression("sup-rm")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}

	active := engine.ListSuppressions()
	for _, s := range active {
		if s.ID == "sup-rm" {
			t.Error("suppression should have been removed")
		}
	}
}

func TestRemoveSuppression_ErrorForUnknown(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})

	err := engine.RemoveSuppression("nonexistent")
	if err == nil {
		t.Fatal("expected error for unknown suppression rule")
	}
}

func TestRunEscalationLoop_RunsUntilContextCancelled(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		engine.RunEscalationLoop(ctx)
		close(done)
	}()

	cancel()
	select {
	case <-done:
		// Success: loop exited
	case <-time.After(30 * time.Second):
		t.Fatal("RunEscalationLoop did not stop on context cancellation")
	}
}

func TestProcessAlert_ConcurrentCalls(t *testing.T) {
	t.Parallel()
	engine := NewUnifiedAlertEngine(UnifiedAlertConfig{})
	ctx := context.Background()

	const goroutines = 20
	var wg sync.WaitGroup
	errCh := make(chan error, goroutines)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			env := makeIncidentEnvelope(
				"inc-concurrent-"+string(rune('A'+i)),
				"fp-concurrent",
				"sev3",
				"backlog_growth",
			)
			_, err := engine.ProcessAlert(ctx, env)
			if err != nil {
				errCh <- err
			}
		}(i)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Fatalf("concurrent ProcessAlert error: %v", err)
	}

	groups := engine.ListGroups()
	if len(groups) == 0 {
		t.Error("expected at least one group after concurrent processing")
	}
}
