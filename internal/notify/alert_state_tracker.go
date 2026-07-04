// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"sort"
	"sync"
	"time"
)

// alertStateTracker tracks per-incident alert state (first/last alerted,
// acknowledgement, escalation) independently of fatigue tracking, rule
// matching, and channel dispatch, so escalation semantics can change
// without risking the fatigue/snooze logic in fatigueTracker.
type alertStateTracker struct {
	mu     sync.RWMutex
	states map[string]*AlertState
}

func newAlertStateTracker() *alertStateTracker {
	return &alertStateTracker{states: make(map[string]*AlertState)}
}

// track records that incidentID (with the given fingerprint and severity)
// was alerted, creating new state on first sight or bumping the alert count
// on subsequent alerts. matchedRules mirrors AlertRouter.Route's matched
// rules; only the first rule's ID is recorded as the state's MatchedRule.
func (t *alertStateTracker) track(incidentID, fingerprint, severity string, matchedRules []AdvancedRoutingRule) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	state, ok := t.states[incidentID]
	if !ok {
		ruleID := ""
		if len(matchedRules) > 0 {
			ruleID = matchedRules[0].ID
		}
		t.states[incidentID] = &AlertState{
			IncidentID:   incidentID,
			Fingerprint:  fingerprint,
			Severity:     severity,
			FirstAlerted: now,
			LastAlerted:  now,
			AlertCount:   1,
			MatchedRule:  ruleID,
		}
		return
	}
	state.LastAlerted = now
	state.AlertCount++
}

// acknowledge marks incidentID as acknowledged, reporting whether it was
// known.
func (t *alertStateTracker) acknowledge(incidentID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	state, ok := t.states[incidentID]
	if !ok {
		return false
	}
	state.Acknowledged = true
	return true
}

// list returns a snapshot of all tracked alert states, most recently
// alerted first.
func (t *alertStateTracker) list() []AlertState {
	t.mu.RLock()
	defer t.mu.RUnlock()
	result := make([]AlertState, 0, len(t.states))
	for _, s := range t.states {
		result = append(result, *s)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].LastAlerted.After(result[j].LastAlerted)
	})
	return result
}

// checkEscalations scans tracked alert states and escalates any that are
// unacknowledged, not already escalated or snoozed, and past their matched
// rule's EscalateAfter SLA. findRule resolves a rule by ID (looked up via
// the caller so this tracker doesn't need to own routing rule config).
func (t *alertStateTracker) checkEscalations(findRule func(id string) *AdvancedRoutingRule) []EscalationEvent {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	var escalations []EscalationEvent
	for id, state := range t.states {
		if state.Acknowledged || state.Escalated || state.Snoozed {
			continue
		}

		rule := findRule(state.MatchedRule)
		if rule == nil {
			continue
		}

		if rule.EscalateAfter > 0 && now.Sub(state.FirstAlerted) > rule.EscalateAfter {
			state.Escalated = true
			escalations = append(escalations, EscalationEvent{
				IncidentID:   id,
				Fingerprint:  state.Fingerprint,
				Severity:     state.Severity,
				OriginalRule: rule.ID,
				EscalateTo:   rule.EscalateTo,
				ElapsedTime:  now.Sub(state.FirstAlerted),
				EscalatedAt:  now,
			})
		}
	}
	return escalations
}
