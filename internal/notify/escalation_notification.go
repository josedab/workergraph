// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// UnifiedAlertEngine is the central alert processing pipeline. It provides
// de-duplication (grouping by fingerprint or correlation ID), multi-level
// escalation chains with SLA tracking, suppression rules to silence known
// noise, and on-call rotation integration. Alerts flow through suppression
// checks, are grouped, and then routed to the appropriate notification
// channels based on severity and escalation level.
type UnifiedAlertEngine struct {
	mu           sync.RWMutex
	router       *AlertRouter
	chains       []EscalationChain
	suppressions []SuppressionConfig
	rotations    map[string]*OnCallRotation
	groups       map[string]*AlertGroup
	groupSeq     int
}

// UnifiedAlertConfig configures the unified alert engine.
type UnifiedAlertConfig struct {
	Routing      RoutingConfig       `yaml:"routing" json:"routing"`
	Chains       []EscalationChain   `yaml:"chains" json:"chains"`
	Suppressions []SuppressionConfig `yaml:"suppressions" json:"suppressions"`
}

// NewUnifiedAlertEngine creates a unified alerting engine.
func NewUnifiedAlertEngine(cfg UnifiedAlertConfig) *UnifiedAlertEngine {
	if len(cfg.Chains) == 0 {
		cfg.Chains = defaultEscalationChains()
	}

	return &UnifiedAlertEngine{
		router:       NewAlertRouter(cfg.Routing),
		chains:       cfg.Chains,
		suppressions: cfg.Suppressions,
		rotations:    make(map[string]*OnCallRotation),
		groups:       make(map[string]*AlertGroup),
	}
}

// ProcessAlert ingests an alert with de-duplication, grouping, and escalation.
func (uae *UnifiedAlertEngine) ProcessAlert(ctx context.Context, envelope domain.Envelope) (*AlertProcessResult, error) {
	if !isIncidentEvent(envelope) {
		return nil, nil
	}

	severity := extractSeverity(envelope)
	fingerprint := extractString(envelope.SourceMetadata, "fingerprint", envelope.EntityID)
	incType := extractString(envelope.SourceMetadata, "inc_type", envelope.EventType)
	correlationID := extractString(envelope.SourceMetadata, "correlation_id", "")

	// Check suppression rules
	if reason := uae.isSuppressed(severity, incType, envelope.EntityID); reason != "" {
		return &AlertProcessResult{
			Suppressed: true,
			Reason:     reason,
		}, nil
	}

	// Group by fingerprint or correlation ID
	groupKey := fingerprint
	if correlationID != "" {
		groupKey = correlationID
	}

	uae.mu.Lock()
	group, exists := uae.groups[groupKey]
	if !exists {
		uae.groupSeq++
		group = &AlertGroup{
			ID:            fmt.Sprintf("ag_%d_%d", time.Now().Unix(), uae.groupSeq),
			GroupKey:      groupKey,
			CorrelationID: correlationID,
			Severity:      severity,
			Alerts:        make([]AlertEntry, 0),
			FirstSeenAt:   time.Now().UTC(),
			CurrentLevel:  1,
		}
		uae.groups[groupKey] = group
	}

	// Add to group (dedup by incident ID)
	isDuplicate := false
	for _, existing := range group.Alerts {
		if existing.IncidentID == envelope.EntityID {
			isDuplicate = true
			break
		}
	}

	queueIDs := extractQueueIDs(envelope)
	if !isDuplicate {
		group.Alerts = append(group.Alerts, AlertEntry{
			IncidentID:  envelope.EntityID,
			Fingerprint: fingerprint,
			IncType:     incType,
			QueueIDs:    queueIDs,
			ReceivedAt:  time.Now().UTC(),
		})
	}
	group.Count = len(group.Alerts)
	group.LastSeenAt = time.Now().UTC()

	// Upgrade severity if new alert is more severe
	if severityLevel(severity) > severityLevel(group.Severity) {
		group.Severity = severity
	}
	// Copy fields before releasing the mutex to avoid a data race.
	groupID := group.ID
	alertCount := group.Count
	currentLevel := group.CurrentLevel
	uae.mu.Unlock()

	// Route via existing AlertRouter
	result, err := uae.router.Route(ctx, envelope)

	return &AlertProcessResult{
		GroupID:       groupID,
		GroupKey:      groupKey,
		IsDuplicate:   isDuplicate,
		AlertCount:    alertCount,
		CurrentLevel:  currentLevel,
		RoutingResult: result,
	}, err
}

// CheckEscalations scans all alert groups and escalates as needed.
func (uae *UnifiedAlertEngine) CheckEscalations(ctx context.Context) []GroupEscalation {
	uae.mu.Lock()
	defer uae.mu.Unlock()

	now := time.Now()
	var escalations []GroupEscalation

	for _, group := range uae.groups {
		if group.Acknowledged || group.Resolved {
			continue
		}

		chain := uae.findChainForSeverity(group.Severity)
		if chain == nil {
			continue
		}

		currentLevel := group.CurrentLevel
		if currentLevel > len(chain.Levels) {
			continue
		}

		level := chain.Levels[currentLevel-1]
		if !level.AutoEscalate {
			continue
		}

		// Check if SLA has been breached
		sinceFirst := now.Sub(group.FirstSeenAt)
		if sinceFirst > level.SLADuration {
			// Escalate to next level
			nextLevel := currentLevel + 1
			if nextLevel <= len(chain.Levels) {
				group.CurrentLevel = nextLevel
				group.LastEscalatedAt = now
				nextLevelConfig := chain.Levels[nextLevel-1]

				escalations = append(escalations, GroupEscalation{
					GroupID:     group.ID,
					GroupKey:    group.GroupKey,
					Severity:    group.Severity,
					FromLevel:   currentLevel,
					ToLevel:     nextLevel,
					ToChannels:  nextLevelConfig.Channels,
					SLABreached: level.SLADuration,
					ElapsedTime: sinceFirst,
					EscalatedAt: now,
					AlertCount:  group.Count,
				})

				slog.Warn("alert group escalated",
					"group_id", group.ID,
					"severity", group.Severity,
					"from_level", currentLevel,
					"to_level", nextLevel,
					"elapsed", sinceFirst,
				)
			}
		}
	}

	return escalations
}

// AcknowledgeGroup acknowledges all alerts in a group.
func (uae *UnifiedAlertEngine) AcknowledgeGroup(groupID, acknowledgedBy string) error {
	uae.mu.Lock()
	defer uae.mu.Unlock()

	for _, group := range uae.groups {
		if group.ID == groupID {
			group.Acknowledged = true
			group.AcknowledgedBy = acknowledgedBy
			group.AcknowledgedAt = time.Now().UTC()
			return nil
		}
	}
	return fmt.Errorf("alert group %s not found", groupID)
}

// ResolveGroup marks a group as resolved.
func (uae *UnifiedAlertEngine) ResolveGroup(groupID string) error {
	uae.mu.Lock()
	defer uae.mu.Unlock()

	for _, group := range uae.groups {
		if group.ID == groupID {
			group.Resolved = true
			return nil
		}
	}
	return fmt.Errorf("alert group %s not found", groupID)
}

// AddSuppression adds a new suppression rule.
func (uae *UnifiedAlertEngine) AddSuppression(rule SuppressionConfig) {
	uae.mu.Lock()
	defer uae.mu.Unlock()

	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = time.Now().UTC()
	}
	if rule.Duration > 0 && rule.ExpiresAt.IsZero() {
		rule.ExpiresAt = rule.CreatedAt.Add(rule.Duration)
	}
	uae.suppressions = append(uae.suppressions, rule)
}

// RemoveSuppression removes a suppression rule by ID.
func (uae *UnifiedAlertEngine) RemoveSuppression(ruleID string) error {
	uae.mu.Lock()
	defer uae.mu.Unlock()

	for i, s := range uae.suppressions {
		if s.ID == ruleID {
			uae.suppressions = append(uae.suppressions[:i], uae.suppressions[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("suppression rule %s not found", ruleID)
}

// ListSuppressions returns active suppression rules.
func (uae *UnifiedAlertEngine) ListSuppressions() []SuppressionConfig {
	uae.mu.RLock()
	defer uae.mu.RUnlock()

	now := time.Now()
	var active []SuppressionConfig
	for _, s := range uae.suppressions {
		if !s.ExpiresAt.IsZero() && now.After(s.ExpiresAt) {
			continue
		}
		active = append(active, s)
	}
	return active
}

// RegisterRotation registers an on-call rotation.
func (uae *UnifiedAlertEngine) RegisterRotation(rotation OnCallRotation) {
	uae.mu.Lock()
	defer uae.mu.Unlock()
	uae.rotations[rotation.ID] = &rotation
}

// SyncRotation updates the current on-call from an external provider.
func (uae *UnifiedAlertEngine) SyncRotation(rotationID string, onCall []OnCallPerson) error {
	uae.mu.Lock()
	defer uae.mu.Unlock()

	rot, ok := uae.rotations[rotationID]
	if !ok {
		return fmt.Errorf("rotation %s not found", rotationID)
	}
	rot.CurrentOnCall = onCall
	rot.LastSynced = time.Now().UTC()
	return nil
}

// GetCurrentOnCall returns who is currently on call for a rotation.
func (uae *UnifiedAlertEngine) GetCurrentOnCall(rotationID string) ([]OnCallPerson, error) {
	uae.mu.RLock()
	defer uae.mu.RUnlock()

	rot, ok := uae.rotations[rotationID]
	if !ok {
		return nil, fmt.Errorf("rotation %s not found", rotationID)
	}
	result := make([]OnCallPerson, len(rot.CurrentOnCall))
	copy(result, rot.CurrentOnCall)
	return result, nil
}

// ListRotations returns all registered rotations.
func (uae *UnifiedAlertEngine) ListRotations() []OnCallRotation {
	uae.mu.RLock()
	defer uae.mu.RUnlock()

	result := make([]OnCallRotation, 0, len(uae.rotations))
	for _, r := range uae.rotations {
		result = append(result, *r)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// ListGroups returns all alert groups sorted by last seen time.
func (uae *UnifiedAlertEngine) ListGroups() []AlertGroup {
	uae.mu.RLock()
	defer uae.mu.RUnlock()

	result := make([]AlertGroup, 0, len(uae.groups))
	for _, g := range uae.groups {
		result = append(result, *g)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].LastSeenAt.After(result[j].LastSeenAt)
	})
	return result
}

// RunEscalationLoop periodically checks and escalates alert groups.
func (uae *UnifiedAlertEngine) RunEscalationLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			escalations := uae.CheckEscalations(ctx)
			for _, esc := range escalations {
				slog.Warn("group escalation",
					"group_id", esc.GroupID,
					"from_level", esc.FromLevel,
					"to_level", esc.ToLevel,
					"channels", esc.ToChannels,
				)
			}
		}
	}
}

func (uae *UnifiedAlertEngine) isSuppressed(severity, incType, entityID string) string {
	uae.mu.RLock()
	defer uae.mu.RUnlock()

	now := time.Now()
	for _, s := range uae.suppressions {
		if !s.ExpiresAt.IsZero() && now.After(s.ExpiresAt) {
			continue
		}
		if len(s.MatchSeverity) > 0 && !containsStr(s.MatchSeverity, severity) {
			continue
		}
		if len(s.MatchTypes) > 0 && !containsStr(s.MatchTypes, incType) {
			continue
		}
		if len(s.MatchQueues) > 0 {
			matched := false
			for _, q := range s.MatchQueues {
				if strings.Contains(entityID, q) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		return fmt.Sprintf("suppressed by rule %q: %s", s.Name, s.Reason)
	}
	return ""
}

func (uae *UnifiedAlertEngine) findChainForSeverity(severity string) *EscalationChain {
	for i := range uae.chains {
		for _, s := range uae.chains[i].Severity {
			if s == severity {
				return &uae.chains[i]
			}
		}
	}
	return nil
}
