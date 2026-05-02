// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// TeamResolver auto-resolves team ownership for alert routing based on
// queue patterns, service names, and ownership mappings.
type TeamResolver struct {
	mu       sync.RWMutex
	mappings []TeamMapping
}

// TeamMapping maps queue/service patterns to team ownership.
type TeamMapping struct {
	Pattern    string `json:"pattern" yaml:"pattern"`
	Team       string `json:"team" yaml:"team"`
	Channel    string `json:"channel" yaml:"channel"`
	EscPolicy  string `json:"escalation_policy" yaml:"escalation_policy"`
	Priority   int    `json:"priority" yaml:"priority"`
}

// NewTeamResolver creates a team resolver with the given mappings.
func NewTeamResolver(mappings []TeamMapping) *TeamResolver {
	return &TeamResolver{mappings: mappings}
}

// Resolve finds the best matching team for a given queue/service identifier.
func (tr *TeamResolver) Resolve(queueID, service string) *TeamMapping {
	tr.mu.RLock()
	defer tr.mu.RUnlock()

	var best *TeamMapping
	bestPriority := -1

	for i := range tr.mappings {
		m := &tr.mappings[i]
		matched := false
		if m.Pattern != "" {
			if strings.Contains(queueID, m.Pattern) || strings.Contains(service, m.Pattern) {
				matched = true
			}
			// Simple glob matching: prefix*
			if strings.HasSuffix(m.Pattern, "*") {
				prefix := strings.TrimSuffix(m.Pattern, "*")
				if strings.HasPrefix(queueID, prefix) || strings.HasPrefix(service, prefix) {
					matched = true
				}
			}
		}
		if matched && (best == nil || m.Priority > bestPriority) {
			best = m
			bestPriority = m.Priority
		}
	}
	return best
}

// AddMapping adds a new team mapping.
func (tr *TeamResolver) AddMapping(mapping TeamMapping) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.mappings = append(tr.mappings, mapping)
}

// NotificationDeduplicator prevents duplicate notifications within configurable
// time windows based on fingerprint or content hash.
type NotificationDeduplicator struct {
	mu      sync.Mutex
	seen    map[string]*dedupEntry
	window  time.Duration
}

type dedupEntry struct {
	firstSeen  time.Time
	lastSeen   time.Time
	count      int
	suppressed int
}

// NewNotificationDeduplicator creates a deduplicator with the given time window.
func NewNotificationDeduplicator(window time.Duration) *NotificationDeduplicator {
	if window <= 0 {
		window = 5 * time.Minute
	}
	return &NotificationDeduplicator{
		seen:   make(map[string]*dedupEntry),
		window: window,
	}
}

// ShouldNotify returns true if a notification with the given key should be sent.
// Duplicate notifications within the window are suppressed.
func (d *NotificationDeduplicator) ShouldNotify(key string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now()
	entry, exists := d.seen[key]

	if !exists {
		d.seen[key] = &dedupEntry{
			firstSeen: now,
			lastSeen:  now,
			count:     1,
		}
		return true
	}

	if now.Sub(entry.lastSeen) > d.window {
		// Window expired, reset and allow
		entry.firstSeen = now
		entry.lastSeen = now
		entry.count = 1
		entry.suppressed = 0
		return true
	}

	entry.lastSeen = now
	entry.count++
	entry.suppressed++
	return false
}

// Stats returns deduplication statistics.
func (d *NotificationDeduplicator) Stats() DedupStats {
	d.mu.Lock()
	defer d.mu.Unlock()

	stats := DedupStats{ActiveKeys: len(d.seen)}
	for _, e := range d.seen {
		stats.TotalSeen += e.count
		stats.TotalSuppressed += e.suppressed
	}
	return stats
}

// DedupStats contains deduplication statistics.
type DedupStats struct {
	ActiveKeys      int `json:"active_keys"`
	TotalSeen       int `json:"total_seen"`
	TotalSuppressed int `json:"total_suppressed"`
}

// Cleanup removes expired entries from the deduplicator.
func (d *NotificationDeduplicator) Cleanup() int {
	d.mu.Lock()
	defer d.mu.Unlock()

	cutoff := time.Now().Add(-d.window)
	removed := 0
	for key, entry := range d.seen {
		if entry.lastSeen.Before(cutoff) {
			delete(d.seen, key)
			removed++
		}
	}
	return removed
}

// OnCallIntegration integrates with PagerDuty/OpsGenie on-call schedules.
type OnCallIntegration struct {
	mu        sync.RWMutex
	schedules map[string]*OnCallSchedule
}

// NewOnCallIntegration creates an on-call integration manager.
func NewOnCallIntegration() *OnCallIntegration {
	return &OnCallIntegration{
		schedules: make(map[string]*OnCallSchedule),
	}
}

// SetSchedule updates the on-call schedule for a team.
func (oc *OnCallIntegration) SetSchedule(schedule OnCallSchedule) {
	oc.mu.Lock()
	defer oc.mu.Unlock()
	oc.schedules[schedule.TeamID] = &schedule
}

// GetOnCall returns the current on-call person for a team.
func (oc *OnCallIntegration) GetOnCall(teamID string) *OnCallPerson {
	oc.mu.RLock()
	defer oc.mu.RUnlock()
	sched, ok := oc.schedules[teamID]
	if !ok || len(sched.Rotations) == 0 {
		return nil
	}
	// Return the first rotation slot's person
	return &OnCallPerson{
		Name: sched.Rotations[0].Name,
	}
}

// ProgressiveEscalation manages SLA-tracked alert escalation with
// "never suppress sev1" safeguards.
type ProgressiveEscalation struct {
	mu      sync.Mutex
	active  map[string]*EscalationTracker
	slaByLevel map[int]time.Duration
}

// EscalationTracker tracks the escalation state of a single alert group.
type EscalationTracker struct {
	GroupKey     string    `json:"group_key"`
	Severity     string    `json:"severity"`
	CurrentLevel int       `json:"current_level"`
	CreatedAt    time.Time `json:"created_at"`
	EscalatedAt  time.Time `json:"escalated_at"`
	AckedAt      time.Time `json:"acked_at,omitempty"`
	AckedBy      string    `json:"acked_by,omitempty"`
	SLADeadline  time.Time `json:"sla_deadline"`
	SLABreached  bool      `json:"sla_breached"`
}

// NewProgressiveEscalation creates an escalation manager with default SLAs.
func NewProgressiveEscalation() *ProgressiveEscalation {
	return &ProgressiveEscalation{
		active: make(map[string]*EscalationTracker),
		slaByLevel: map[int]time.Duration{
			1: 5 * time.Minute,   // L1: 5 min SLA
			2: 15 * time.Minute,  // L2: 15 min SLA
			3: 30 * time.Minute,  // L3: 30 min SLA
		},
	}
}

// Track begins tracking escalation for an alert group.
func (pe *ProgressiveEscalation) Track(groupKey, severity string) *EscalationTracker {
	pe.mu.Lock()
	defer pe.mu.Unlock()

	if existing, ok := pe.active[groupKey]; ok {
		return existing
	}

	sla := pe.slaByLevel[1]
	now := time.Now().UTC()
	tracker := &EscalationTracker{
		GroupKey:     groupKey,
		Severity:     severity,
		CurrentLevel: 1,
		CreatedAt:    now,
		EscalatedAt:  now,
		SLADeadline:  now.Add(sla),
	}
	pe.active[groupKey] = tracker
	return tracker
}

// CheckEscalations reviews all active trackers and escalates those past SLA.
func (pe *ProgressiveEscalation) CheckEscalations() []ProgressiveEscalationEvent {
	pe.mu.Lock()
	defer pe.mu.Unlock()

	now := time.Now().UTC()
	var events []ProgressiveEscalationEvent

	for _, tracker := range pe.active {
		if !tracker.AckedAt.IsZero() {
			continue // Already acknowledged
		}

		// Never suppress sev1 alerts
		if tracker.Severity == "sev1" || tracker.Severity == "critical" {
			if now.After(tracker.SLADeadline) && !tracker.SLABreached {
				tracker.SLABreached = true
				events = append(events, ProgressiveEscalationEvent{
					GroupKey: tracker.GroupKey,
					Type:     "sla_breach",
					Level:    tracker.CurrentLevel,
					Message:  fmt.Sprintf("SLA breached for sev1 alert %s (level %d)", tracker.GroupKey, tracker.CurrentLevel),
				})
			}
		}

		if now.After(tracker.SLADeadline) {
			tracker.CurrentLevel++
			sla, ok := pe.slaByLevel[tracker.CurrentLevel]
			if !ok {
				sla = 60 * time.Minute
			}
			tracker.EscalatedAt = now
			tracker.SLADeadline = now.Add(sla)

			events = append(events, ProgressiveEscalationEvent{
				GroupKey: tracker.GroupKey,
				Type:     "escalation",
				Level:    tracker.CurrentLevel,
				Message:  fmt.Sprintf("Alert %s escalated to level %d", tracker.GroupKey, tracker.CurrentLevel),
			})

			slog.Info("progressive escalation",
				"group", tracker.GroupKey,
				"severity", tracker.Severity,
				"level", tracker.CurrentLevel,
			)
		}
	}

	return events
}

// Acknowledge marks an alert group as acknowledged.
func (pe *ProgressiveEscalation) Acknowledge(groupKey, ackedBy string) error {
	pe.mu.Lock()
	defer pe.mu.Unlock()

	tracker, ok := pe.active[groupKey]
	if !ok {
		return fmt.Errorf("no active escalation for %s", groupKey)
	}
	tracker.AckedAt = time.Now().UTC()
	tracker.AckedBy = ackedBy
	return nil
}

// Resolve removes an alert group from active tracking.
func (pe *ProgressiveEscalation) Resolve(groupKey string) {
	pe.mu.Lock()
	defer pe.mu.Unlock()
	delete(pe.active, groupKey)
}

// ProgressiveEscalationEvent describes an escalation action taken.
type ProgressiveEscalationEvent struct {
	GroupKey string `json:"group_key"`
	Type     string `json:"type"` // "escalation", "sla_breach"
	Level    int    `json:"level"`
	Message  string `json:"message"`
}
