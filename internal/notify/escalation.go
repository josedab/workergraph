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

// EscalationLevel represents a level in an escalation chain.
type EscalationLevel struct {
	Level       int           `json:"level" yaml:"level"` // 1=L1, 2=L2, 3=L3
	Name        string        `json:"name" yaml:"name"`
	Channels    []string      `json:"channels" yaml:"channels"`
	SLADuration time.Duration `json:"sla_duration" yaml:"sla_duration"`
	AutoEscalate bool         `json:"auto_escalate" yaml:"auto_escalate"`
}

// EscalationChain defines a multi-level escalation policy.
type EscalationChain struct {
	ID          string            `json:"id" yaml:"id"`
	Name        string            `json:"name" yaml:"name"`
	Severity    []string          `json:"severity" yaml:"severity"`
	Levels      []EscalationLevel `json:"levels" yaml:"levels"`
	RepeatAfter time.Duration     `json:"repeat_after" yaml:"repeat_after"`
}

// SuppressionConfig defines alert suppression rules.
type SuppressionConfig struct {
	ID            string        `json:"id" yaml:"id"`
	Name          string        `json:"name" yaml:"name"`
	MatchSeverity []string      `json:"match_severity" yaml:"match_severity"`
	MatchTypes    []string      `json:"match_types" yaml:"match_types"`
	MatchQueues   []string      `json:"match_queues" yaml:"match_queues"`
	Duration      time.Duration `json:"duration" yaml:"duration"`
	Reason        string        `json:"reason" yaml:"reason"`
	CreatedBy     string        `json:"created_by" yaml:"created_by"`
	CreatedAt     time.Time     `json:"created_at"`
	ExpiresAt     time.Time     `json:"expires_at"`
}

// OnCallRotation represents an on-call rotation schedule.
type OnCallRotation struct {
	ID           string            `json:"id" yaml:"id"`
	Name         string            `json:"name" yaml:"name"`
	Provider     string            `json:"provider" yaml:"provider"` // "pagerduty", "opsgenie", "manual"
	ScheduleID   string            `json:"schedule_id" yaml:"schedule_id"`
	CurrentOnCall []OnCallPerson   `json:"current_on_call"`
	LastSynced   time.Time         `json:"last_synced"`
}

// OnCallPerson represents a person currently on call.
type OnCallPerson struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone,omitempty"`
	SlackID string `json:"slack_id,omitempty"`
	Level   int    `json:"level"`
}

// AlertGroup represents a group of deduplicated alerts.
type AlertGroup struct {
	ID              string       `json:"id"`
	GroupKey         string       `json:"group_key"`
	CorrelationID   string       `json:"correlation_id,omitempty"`
	Severity        string       `json:"severity"`
	Alerts          []AlertEntry `json:"alerts"`
	Count           int          `json:"count"`
	FirstSeenAt     time.Time    `json:"first_seen_at"`
	LastSeenAt      time.Time    `json:"last_seen_at"`
	Acknowledged    bool         `json:"acknowledged"`
	AcknowledgedBy  string       `json:"acknowledged_by,omitempty"`
	AcknowledgedAt  time.Time    `json:"acknowledged_at,omitempty"`
	CurrentLevel    int          `json:"current_level"`
	LastEscalatedAt time.Time    `json:"last_escalated_at,omitempty"`
	Resolved        bool         `json:"resolved"`
}

// AlertEntry is a single alert within a group.
type AlertEntry struct {
	IncidentID  string    `json:"incident_id"`
	Fingerprint string    `json:"fingerprint"`
	IncType     string    `json:"inc_type"`
	QueueIDs    []string  `json:"queue_ids"`
	ReceivedAt  time.Time `json:"received_at"`
}

// UnifiedAlertEngine provides de-duplication, grouping, escalation chains,
// suppression rules, and on-call rotation integration.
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
			ID:           fmt.Sprintf("ag_%d_%d", time.Now().Unix(), uae.groupSeq),
			GroupKey:      groupKey,
			CorrelationID: correlationID,
			Severity:      severity,
			Alerts:        make([]AlertEntry, 0),
			FirstSeenAt:  time.Now().UTC(),
			CurrentLevel: 1,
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
					GroupID:      group.ID,
					GroupKey:     group.GroupKey,
					Severity:     group.Severity,
					FromLevel:    currentLevel,
					ToLevel:      nextLevel,
					ToChannels:   nextLevelConfig.Channels,
					SLABreached:  level.SLADuration,
					ElapsedTime:  sinceFirst,
					EscalatedAt:  now,
					AlertCount:   group.Count,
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

func severityLevel(sev string) int {
	switch sev {
	case "sev1":
		return 5
	case "sev2":
		return 4
	case "sev3":
		return 3
	case "sev4":
		return 2
	case "sev5":
		return 1
	default:
		return 0
	}
}

func extractQueueIDs(envelope domain.Envelope) []string {
	if qids, ok := envelope.SourceMetadata["queue_ids"]; ok {
		if arr, ok := qids.([]string); ok {
			return arr
		}
	}
	if qid := envelope.Normalized.QueueID; qid != "" {
		return []string{qid}
	}
	return nil
}

func defaultEscalationChains() []EscalationChain {
	return []EscalationChain{
		{
			ID:       "critical",
			Name:     "Critical Incidents",
			Severity: []string{"sev1"},
			Levels: []EscalationLevel{
				{Level: 1, Name: "L1 - On-Call Engineer", Channels: []string{"pagerduty", "slack"}, SLADuration: 5 * time.Minute, AutoEscalate: true},
				{Level: 2, Name: "L2 - Team Lead", Channels: []string{"pagerduty", "slack", "phone"}, SLADuration: 15 * time.Minute, AutoEscalate: true},
				{Level: 3, Name: "L3 - Engineering Manager", Channels: []string{"pagerduty", "slack", "phone", "email"}, SLADuration: 30 * time.Minute, AutoEscalate: true},
			},
			RepeatAfter: time.Hour,
		},
		{
			ID:       "high",
			Name:     "High Severity",
			Severity: []string{"sev2"},
			Levels: []EscalationLevel{
				{Level: 1, Name: "L1 - On-Call Engineer", Channels: []string{"slack"}, SLADuration: 15 * time.Minute, AutoEscalate: true},
				{Level: 2, Name: "L2 - Team Lead", Channels: []string{"pagerduty", "slack"}, SLADuration: 30 * time.Minute, AutoEscalate: true},
			},
			RepeatAfter: 2 * time.Hour,
		},
		{
			ID:       "medium",
			Name:     "Medium Severity",
			Severity: []string{"sev3", "sev4"},
			Levels: []EscalationLevel{
				{Level: 1, Name: "L1 - Team Channel", Channels: []string{"slack"}, SLADuration: time.Hour, AutoEscalate: true},
				{Level: 2, Name: "L2 - On-Call Engineer", Channels: []string{"slack", "email"}, SLADuration: 4 * time.Hour, AutoEscalate: false},
			},
			RepeatAfter: 8 * time.Hour,
		},
	}
}

// AlertProcessResult contains the result of processing an alert.
type AlertProcessResult struct {
	GroupID       string              `json:"group_id"`
	GroupKey      string              `json:"group_key"`
	IsDuplicate   bool               `json:"is_duplicate"`
	AlertCount    int                `json:"alert_count"`
	CurrentLevel  int                `json:"current_level"`
	Suppressed    bool               `json:"suppressed"`
	Reason        string             `json:"reason,omitempty"`
	RoutingResult *AlertRoutingResult `json:"routing_result,omitempty"`
}

// GroupEscalation represents an escalation event for an alert group.
type GroupEscalation struct {
	GroupID     string        `json:"group_id"`
	GroupKey    string        `json:"group_key"`
	Severity    string        `json:"severity"`
	FromLevel   int           `json:"from_level"`
	ToLevel     int           `json:"to_level"`
	ToChannels  []string      `json:"to_channels"`
	SLABreached time.Duration `json:"sla_breached"`
	ElapsedTime time.Duration `json:"elapsed_time"`
	EscalatedAt time.Time     `json:"escalated_at"`
	AlertCount  int           `json:"alert_count"`
}
