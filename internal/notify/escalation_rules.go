// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// EscalationLevel represents a single tier in an escalation chain. Each level
// defines which notification channels are used, a target SLA duration, and
// whether alerts automatically escalate to the next level when the SLA is breached.
type EscalationLevel struct {
	Level        int           `json:"level" yaml:"level"` // 1=L1, 2=L2, 3=L3
	Name         string        `json:"name" yaml:"name"`
	Channels     []string      `json:"channels" yaml:"channels"`
	SLADuration  time.Duration `json:"sla_duration" yaml:"sla_duration"`
	AutoEscalate bool          `json:"auto_escalate" yaml:"auto_escalate"`
}

// EscalationChain defines a multi-level escalation policy that maps severity
// levels to an ordered sequence of EscalationLevel tiers. When an alert is not
// acknowledged within the SLA of the current level and AutoEscalate is true,
// the engine advances to the next level. After all levels are exhausted, the
// chain repeats after RepeatAfter elapses.
type EscalationChain struct {
	ID          string            `json:"id" yaml:"id"`
	Name        string            `json:"name" yaml:"name"`
	Severity    []string          `json:"severity" yaml:"severity"`
	Levels      []EscalationLevel `json:"levels" yaml:"levels"`
	RepeatAfter time.Duration     `json:"repeat_after" yaml:"repeat_after"`
}

// SuppressionConfig defines alert suppression rules. Alerts matching any
// combination of MatchSeverity, MatchTypes, and MatchQueues are silenced for
// the specified Duration. Suppression rules are evaluated before grouping and
// escalation, so suppressed alerts never trigger notifications.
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

// OnCallRotation represents an on-call rotation schedule sourced from an
// external provider (PagerDuty, OpsGenie) or configured manually. The engine
// periodically syncs the CurrentOnCall list so escalation notifications reach
// the right person at each level.
type OnCallRotation struct {
	ID            string         `json:"id" yaml:"id"`
	Name          string         `json:"name" yaml:"name"`
	Provider      string         `json:"provider" yaml:"provider"` // "pagerduty", "opsgenie", "manual"
	ScheduleID    string         `json:"schedule_id" yaml:"schedule_id"`
	CurrentOnCall []OnCallPerson `json:"current_on_call"`
	LastSynced    time.Time      `json:"last_synced"`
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
