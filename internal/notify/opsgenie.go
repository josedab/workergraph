// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// OpsGenieConfig configures OpsGenie incident notifications via Alerts API v2.
type OpsGenieConfig struct {
	APIKey  string        `yaml:"api_key" json:"api_key"`
	APIURL  string        `yaml:"api_url" json:"api_url"`
	Timeout time.Duration `yaml:"timeout" json:"timeout"`
}

// OpsGenieSubscriber sends incident notifications to OpsGenie.
type OpsGenieSubscriber struct {
	cfg    OpsGenieConfig
	client *http.Client
}

// NewOpsGenieSubscriber creates a new OpsGenie notification subscriber.
func NewOpsGenieSubscriber(cfg OpsGenieConfig) *OpsGenieSubscriber {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if cfg.APIURL == "" {
		cfg.APIURL = "https://api.opsgenie.com"
	}
	return &OpsGenieSubscriber{
		cfg:    cfg,
		client: &http.Client{Timeout: timeout},
	}
}

// Name returns the channel name.
func (o *OpsGenieSubscriber) Name() string { return "opsgenie" }

// Send sends an alert to OpsGenie.
func (o *OpsGenieSubscriber) Send(ctx context.Context, envelope domain.Envelope) error {
	return o.send(ctx, envelope)
}

// Run processes envelopes and sends OpsGenie alerts for incident events.
func (o *OpsGenieSubscriber) Run(ctx context.Context, subscription <-chan domain.Envelope) error {
	if o.cfg.APIKey == "" {
		return fmt.Errorf("notify: opsgenie api_key is required")
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case envelope, ok := <-subscription:
			if !ok {
				return nil
			}
			if !isIncidentEvent(envelope) {
				continue
			}
			if err := o.send(ctx, envelope); err != nil {
				slog.Error("opsgenie notification failed", "event_id", envelope.EventID, "error", err)
			}
		}
	}
}

func (o *OpsGenieSubscriber) send(ctx context.Context, envelope domain.Envelope) error {
	severity := extractSeverity(envelope)
	incidentType := extractString(envelope.SourceMetadata, "inc_type", envelope.EventType)
	priority := mapToOpsGeniePriority(severity)

	alert := map[string]interface{}{
		"message":     fmt.Sprintf("[WorkerGraph] %s: %s (%s)", severity, incidentType, envelope.EntityID),
		"alias":       fmt.Sprintf("workergraph-%s-%s", envelope.WorkspaceID, envelope.EntityID),
		"description": fmt.Sprintf("WorkerGraph detected a %s incident in workspace %s", incidentType, envelope.WorkspaceID),
		"priority":    priority,
		"source":      "workergraph",
		"tags":        []string{"workergraph", severity, incidentType},
		"details": map[string]string{
			"incident_id":  envelope.EntityID,
			"workspace_id": envelope.WorkspaceID,
			"event_type":   envelope.EventType,
			"severity":     severity,
		},
	}

	body, err := json.Marshal(alert)
	if err != nil {
		return fmt.Errorf("notify: opsgenie marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.cfg.APIURL+"/v2/alerts", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("notify: opsgenie request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "GenieKey "+o.cfg.APIKey)

	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("notify: opsgenie send: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("notify: opsgenie returned status %d", resp.StatusCode)
	}

	slog.Debug("opsgenie notification sent", "event_id", envelope.EventID, "priority", priority)
	return nil
}

func mapToOpsGeniePriority(sev string) string {
	switch sev {
	case "sev1":
		return "P1"
	case "sev2":
		return "P2"
	case "sev3":
		return "P3"
	case "sev4":
		return "P4"
	default:
		return "P5"
	}
}

// OnCallSchedule represents an on-call rotation schedule.
type OnCallSchedule struct {
	ID          string                `json:"id" yaml:"id"`
	Name        string                `json:"name" yaml:"name"`
	TeamID      string                `json:"team_id" yaml:"team_id"`
	Timezone    string                `json:"timezone" yaml:"timezone"`
	Rotations   []ScheduleRotationSlot `json:"rotations" yaml:"rotations"`
}

// ScheduleRotationSlot defines a single rotation slot within a schedule.
type ScheduleRotationSlot struct {
	Name       string   `json:"name" yaml:"name"`
	StartHour  int      `json:"start_hour" yaml:"start_hour"`
	EndHour    int      `json:"end_hour" yaml:"end_hour"`
	DaysOfWeek []string `json:"days_of_week" yaml:"days_of_week"`
	Members    []string `json:"members" yaml:"members"`
}

// OnCallResolver determines who is currently on-call for routing decisions.
type OnCallResolver struct {
	schedules map[string]*OnCallSchedule
}

// NewOnCallResolver creates a new on-call resolver.
func NewOnCallResolver() *OnCallResolver {
	return &OnCallResolver{
		schedules: make(map[string]*OnCallSchedule),
	}
}

// AddSchedule registers an on-call schedule.
func (r *OnCallResolver) AddSchedule(schedule OnCallSchedule) {
	r.schedules[schedule.TeamID] = &schedule
}

// ResolveOnCall returns the on-call members for a team at the given time.
func (r *OnCallResolver) ResolveOnCall(teamID string, at time.Time) []string {
	schedule, ok := r.schedules[teamID]
	if !ok {
		return nil
	}
	hour := at.Hour()
	weekday := at.Weekday().String()

	for _, rotation := range schedule.Rotations {
		if len(rotation.DaysOfWeek) > 0 && !containsStr(rotation.DaysOfWeek, weekday) {
			continue
		}
		if rotation.StartHour <= rotation.EndHour {
			if hour >= rotation.StartHour && hour < rotation.EndHour {
				return rotation.Members
			}
		} else {
			// Overnight rotation (e.g. 22:00 - 06:00)
			if hour >= rotation.StartHour || hour < rotation.EndHour {
				return rotation.Members
			}
		}
	}
	// Default to first rotation's members
	if len(schedule.Rotations) > 0 {
		return schedule.Rotations[0].Members
	}
	return nil
}

// OwnerMatcher resolves alert routing targets based on queue/incident ownership.
type OwnerMatcher struct {
	owners map[string]OwnerMapping
}

// OwnerMapping maps a team to their alert channels.
type OwnerMapping struct {
	TeamID       string `json:"team_id"`
	SlackChannel string `json:"slack_channel"`
	PagerDutyKey string `json:"pagerduty_key"`
	OpsGenieTeam string `json:"opsgenie_team"`
}

// NewOwnerMatcher creates a new owner-based routing matcher.
func NewOwnerMatcher() *OwnerMatcher {
	return &OwnerMatcher{owners: make(map[string]OwnerMapping)}
}

// Register adds an owner mapping.
func (m *OwnerMatcher) Register(ownerID string, mapping OwnerMapping) {
	m.owners[ownerID] = mapping
}

// ResolveChannels returns the notification channels for a given owner.
func (m *OwnerMatcher) ResolveChannels(ownerID string) []string {
	owner, ok := m.owners[ownerID]
	if !ok {
		return nil
	}
	var channels []string
	if owner.SlackChannel != "" {
		channels = append(channels, "slack")
	}
	if owner.PagerDutyKey != "" {
		channels = append(channels, "pagerduty")
	}
	if owner.OpsGenieTeam != "" {
		channels = append(channels, "opsgenie")
	}
	return channels
}
