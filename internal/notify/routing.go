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

// RoutingRule maps incident attributes to notification channels with escalation.
type AdvancedRoutingRule struct {
	ID             string            `yaml:"id" json:"id"`
	Name           string            `yaml:"name" json:"name"`
	Severity       []string          `yaml:"severity" json:"severity"`
	IncidentTypes  []string          `yaml:"incident_types" json:"incident_types"`
	QueuePatterns  []string          `yaml:"queue_patterns" json:"queue_patterns"`
	TeamOwners     []string          `yaml:"team_owners" json:"team_owners"`
	Channels       []string          `yaml:"channels" json:"channels"`
	EscalationSLA  time.Duration     `yaml:"escalation_sla" json:"escalation_sla"`
	EscalateAfter  time.Duration     `yaml:"escalate_after" json:"escalate_after"`
	EscalateTo     []string          `yaml:"escalate_to" json:"escalate_to"`
	SnoozeDuration time.Duration     `yaml:"snooze_duration" json:"snooze_duration"`
	Labels         map[string]string `yaml:"labels" json:"labels"`
}

// AlertState tracks per-alert routing state for escalation and fatigue detection.
type AlertState struct {
	IncidentID   string
	Fingerprint  string
	Severity     string
	FirstAlerted time.Time
	LastAlerted  time.Time
	AlertCount   int
	Acknowledged bool
	Escalated    bool
	Snoozed      bool
	SnoozeUntil  time.Time
	MatchedRule  string
}

// FatigueMetrics tracks alert frequency for fatigue detection.
type FatigueMetrics struct {
	Fingerprint    string    `json:"fingerprint"`
	AlertCount     int       `json:"alert_count"`
	WindowStart    time.Time `json:"window_start"`
	IsFlapping     bool      `json:"is_flapping"`
	SnoozeUntil    time.Time `json:"snooze_until,omitempty"`
	ResolveCount   int       `json:"resolve_count"`
	TriggerCount   int       `json:"trigger_count"`
}

// RoutingConfig configures the alert routing engine.
type RoutingConfig struct {
	Rules              []AdvancedRoutingRule `yaml:"rules" json:"rules"`
	FatigueWindow      time.Duration `yaml:"fatigue_window" json:"fatigue_window"`
	FatigueThreshold   int           `yaml:"fatigue_threshold" json:"fatigue_threshold"`
	FlappingThreshold  int           `yaml:"flapping_threshold" json:"flapping_threshold"`
	AutoSnoozeDuration time.Duration `yaml:"auto_snooze_duration" json:"auto_snooze_duration"`
	EscalationCheck    time.Duration `yaml:"escalation_check" json:"escalation_check"`
}

// AlertRouter is a context-aware alert routing engine that correlates alert
// frequency, team ownership, and incident severity to route alerts intelligently.
type AlertRouter struct {
	mu             sync.RWMutex
	cfg            RoutingConfig
	fatigue        *fatigueTracker
	alerts         *alertStateTracker
	channelSenders map[string]ChannelSender
}

// ChannelSender is a notification channel that can send alerts.
type ChannelSender interface {
	Send(ctx context.Context, envelope domain.Envelope) error
	Name() string
}

// NewAlertRouter creates a new alert routing engine.
func NewAlertRouter(cfg RoutingConfig) *AlertRouter {
	if cfg.FatigueWindow <= 0 {
		cfg.FatigueWindow = 15 * time.Minute
	}
	if cfg.FatigueThreshold <= 0 {
		cfg.FatigueThreshold = 10
	}
	if cfg.FlappingThreshold <= 0 {
		cfg.FlappingThreshold = 5
	}
	if cfg.AutoSnoozeDuration <= 0 {
		cfg.AutoSnoozeDuration = 30 * time.Minute
	}
	if cfg.EscalationCheck <= 0 {
		cfg.EscalationCheck = 1 * time.Minute
	}
	return &AlertRouter{
		cfg:            cfg,
		fatigue:        newFatigueTracker(cfg.FatigueWindow, cfg.FlappingThreshold, cfg.AutoSnoozeDuration),
		alerts:         newAlertStateTracker(),
		channelSenders: make(map[string]ChannelSender),
	}
}

// RegisterChannel registers a notification channel sender.
func (ar *AlertRouter) RegisterChannel(name string, sender ChannelSender) {
	ar.mu.Lock()
	defer ar.mu.Unlock()
	ar.channelSenders[name] = sender
}

// Route determines the appropriate channels for an alert and sends it.
func (ar *AlertRouter) Route(ctx context.Context, envelope domain.Envelope) (*AlertRoutingResult, error) {
	if !isIncidentEvent(envelope) {
		return nil, nil
	}

	severity := extractSeverity(envelope)
	fingerprint := extractString(envelope.SourceMetadata, "fingerprint", envelope.EntityID)
	incType := extractString(envelope.SourceMetadata, "inc_type", envelope.EventType)

	// Check fatigue / snooze
	if ar.fatigue.isSnoozed(fingerprint) {
		slog.Debug("alert snoozed", "fingerprint", fingerprint)
		return &AlertRoutingResult{
			Snoozed: true,
			Reason:  "alert snoozed due to flapping detection",
		}, nil
	}

	// Track fatigue
	ar.fatigue.track(fingerprint, severity)

	// Check for flapping and auto-snooze
	if ar.fatigue.isFlapping(fingerprint) {
		ar.fatigue.autoSnooze(fingerprint)
		slog.Warn("auto-snoozed flapping alert", "fingerprint", fingerprint)
		return &AlertRoutingResult{
			Snoozed: true,
			Reason:  "auto-snoozed: alert is flapping",
		}, nil
	}

	// Match routing rules
	matchedRules := ar.matchRules(severity, incType, envelope)
	if len(matchedRules) == 0 {
		matchedRules = ar.defaultRouting(severity)
	}

	// Collect unique channels
	channels := make(map[string]bool)
	for _, rule := range matchedRules {
		for _, ch := range rule.Channels {
			channels[ch] = true
		}
	}

	// Send to matched channels
	result := &AlertRoutingResult{
		MatchedRules: make([]string, 0, len(matchedRules)),
		Channels:     make([]string, 0, len(channels)),
	}

	for _, rule := range matchedRules {
		result.MatchedRules = append(result.MatchedRules, rule.ID)
	}

	var sendErrors []string
	for ch := range channels {
		result.Channels = append(result.Channels, ch)
		ar.mu.RLock()
		sender, ok := ar.channelSenders[ch]
		ar.mu.RUnlock()
		if !ok {
			slog.Warn("no sender for channel", "channel", ch)
			continue
		}
		if err := sender.Send(ctx, envelope); err != nil {
			sendErrors = append(sendErrors, fmt.Sprintf("%s: %v", ch, err))
		}
	}

	sort.Strings(result.Channels)
	sort.Strings(result.MatchedRules)

	// Track alert state for escalation
	ar.alerts.track(envelope.EntityID, fingerprint, severity, matchedRules)

	if len(sendErrors) > 0 {
		return result, fmt.Errorf("routing: partial send failures: %s", strings.Join(sendErrors, "; "))
	}
	return result, nil
}

// CheckEscalations scans alert states and escalates unacknowledged alerts past SLA.
func (ar *AlertRouter) CheckEscalations(ctx context.Context) []EscalationEvent {
	return ar.alerts.checkEscalations(ar.findRuleByID)
}

// AcknowledgeAlert marks an alert as acknowledged, preventing escalation.
func (ar *AlertRouter) AcknowledgeAlert(incidentID string) bool {
	return ar.alerts.acknowledge(incidentID)
}

// SnoozeAlert manually snoozes an alert fingerprint for the given duration.
func (ar *AlertRouter) SnoozeAlert(fingerprint string, duration time.Duration) {
	ar.fatigue.snooze(fingerprint, duration)
}

// GetFatigueMetrics returns fatigue metrics for a fingerprint.
func (ar *AlertRouter) GetFatigueMetrics(fingerprint string) (*FatigueMetrics, bool) {
	return ar.fatigue.get(fingerprint)
}

// ListAlertStates returns all tracked alert states.
func (ar *AlertRouter) ListAlertStates() []AlertState {
	return ar.alerts.list()
}

// RunEscalationLoop periodically checks for alerts needing escalation.
func (ar *AlertRouter) RunEscalationLoop(ctx context.Context) {
	ticker := time.NewTicker(ar.cfg.EscalationCheck)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			escalations := ar.CheckEscalations(ctx)
			for _, esc := range escalations {
				slog.Warn("alert escalated",
					"incident_id", esc.IncidentID,
					"severity", esc.Severity,
					"elapsed", esc.ElapsedTime,
					"escalate_to", esc.EscalateTo,
				)
			}
		}
	}
}

func (ar *AlertRouter) matchRules(severity, incType string, envelope domain.Envelope) []AdvancedRoutingRule {
	ar.mu.RLock()
	defer ar.mu.RUnlock()

	var matched []AdvancedRoutingRule
	for _, rule := range ar.cfg.Rules {
		if ar.ruleMatches(rule, severity, incType, envelope) {
			matched = append(matched, rule)
		}
	}
	return matched
}

func (ar *AlertRouter) ruleMatches(rule AdvancedRoutingRule, severity, incType string, envelope domain.Envelope) bool {
	if len(rule.Severity) > 0 && !containsStr(rule.Severity, severity) {
		return false
	}
	if len(rule.IncidentTypes) > 0 && !containsStr(rule.IncidentTypes, incType) {
		return false
	}
	if len(rule.TeamOwners) > 0 {
		owner := extractString(envelope.SourceMetadata, "owner", "")
		if owner == "" || !containsStr(rule.TeamOwners, owner) {
			return false
		}
	}
	if len(rule.QueuePatterns) > 0 {
		queueID := envelope.EntityID
		if qid, ok := envelope.SourceMetadata["queue_id"]; ok {
			queueID = fmt.Sprint(qid)
		}
		matched := false
		for _, pattern := range rule.QueuePatterns {
			if strings.Contains(queueID, pattern) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func (ar *AlertRouter) defaultRouting(severity string) []AdvancedRoutingRule {
	channels := []string{"slack"}
	if severity == "sev1" || severity == "sev2" {
		channels = append(channels, "pagerduty")
	}
	return []AdvancedRoutingRule{{
		ID:       "_default",
		Name:     "Default Routing",
		Channels: channels,
	}}
}

func (ar *AlertRouter) findRuleByID(id string) *AdvancedRoutingRule {
	for i := range ar.cfg.Rules {
		if ar.cfg.Rules[i].ID == id {
			return &ar.cfg.Rules[i]
		}
	}
	return nil
}

func containsStr(slice []string, val string) bool {
	for _, s := range slice {
		if s == val {
			return true
		}
	}
	return false
}

// AlertRoutingResult contains the result of routing an alert.
type AlertRoutingResult struct {
	MatchedRules []string `json:"matched_rules"`
	Channels     []string `json:"channels"`
	Snoozed      bool     `json:"snoozed"`
	Reason       string   `json:"reason,omitempty"`
}

// EscalationEvent represents an alert that was escalated.
type EscalationEvent struct {
	IncidentID   string        `json:"incident_id"`
	Fingerprint  string        `json:"fingerprint"`
	Severity     string        `json:"severity"`
	OriginalRule string        `json:"original_rule"`
	EscalateTo   []string      `json:"escalate_to"`
	ElapsedTime  time.Duration `json:"elapsed_time"`
	EscalatedAt  time.Time     `json:"escalated_at"`
}
