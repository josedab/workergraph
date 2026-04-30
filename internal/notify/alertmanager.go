// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// AlertStatus represents the alert state machine state.
type AlertStatus string

const (
	AlertStatusPending      AlertStatus = "pending"
	AlertStatusFiring       AlertStatus = "firing"
	AlertStatusAcknowledged AlertStatus = "acknowledged"
	AlertStatusSnoozed      AlertStatus = "snoozed"
	AlertStatusResolved     AlertStatus = "resolved"
)

// Alert represents an alerting-layer event with lifecycle tracking.
type Alert struct {
	ID             string      `json:"id"`
	IncidentID     string      `json:"incident_id"`
	WorkspaceID    string      `json:"workspace_id"`
	Severity       string      `json:"severity"`
	Status         AlertStatus `json:"status"`
	DedupKey       string      `json:"dedup_key"`
	FiredAt        time.Time   `json:"fired_at"`
	AcknowledgedAt time.Time   `json:"acknowledged_at,omitempty"`
	SnoozedUntil   time.Time   `json:"snoozed_until,omitempty"`
	ResolvedAt     time.Time   `json:"resolved_at,omitempty"`
	NotifyCount    int         `json:"notify_count"`
	LastNotifiedAt time.Time   `json:"last_notified_at,omitempty"`
	GroupID        string      `json:"group_id,omitempty"`
}

// RoutingRule defines severity-based channel routing.
type RoutingRule struct {
	Severity string   `json:"severity" yaml:"severity"`
	Channels []string `json:"channels" yaml:"channels"`
}

// AlertManagerConfig configures the alert manager.
type AlertManagerConfig struct {
	DedupWindow        time.Duration  `json:"dedup_window" yaml:"dedup_window"`
	DefaultSnooze      time.Duration  `json:"default_snooze" yaml:"default_snooze"`
	RoutingRules       []RoutingRule  `json:"routing_rules" yaml:"routing_rules"`
	MaintenanceWindows []MaintenanceWindow `json:"maintenance_windows" yaml:"maintenance_windows"`
}

// MaintenanceWindow defines a time window during which alerts are auto-muted.
type MaintenanceWindow struct {
	Name      string    `json:"name" yaml:"name"`
	StartTime time.Time `json:"start_time" yaml:"start_time"`
	EndTime   time.Time `json:"end_time" yaml:"end_time"`
	QueueIDs  []string  `json:"queue_ids,omitempty" yaml:"queue_ids,omitempty"`
}

// AlertManager implements the intelligent alerting state machine with
// deduplication, snooze, severity-based routing, and correlation grouping.
type AlertManager struct {
	mu           sync.RWMutex
	alerts       map[string]*Alert
	dedupIndex   map[string]string // dedupKey -> alertID
	cfg          AlertManagerConfig
	channels     map[string]AlertChannel
}

// AlertChannel is the interface for notification delivery.
type AlertChannel interface {
	Name() string
	Send(ctx context.Context, alert *Alert) error
}

// NewAlertManager creates a new alert manager.
func NewAlertManager(cfg AlertManagerConfig) *AlertManager {
	if cfg.DedupWindow <= 0 {
		cfg.DedupWindow = 15 * time.Minute
	}
	if cfg.DefaultSnooze <= 0 {
		cfg.DefaultSnooze = 30 * time.Minute
	}
	if len(cfg.RoutingRules) == 0 {
		cfg.RoutingRules = defaultRoutingRules()
	}
	return &AlertManager{
		alerts:     make(map[string]*Alert),
		dedupIndex: make(map[string]string),
		cfg:        cfg,
		channels:   make(map[string]AlertChannel),
	}
}

func defaultRoutingRules() []RoutingRule {
	return []RoutingRule{
		{Severity: "sev1", Channels: []string{"pagerduty", "slack"}},
		{Severity: "sev2", Channels: []string{"slack"}},
		{Severity: "sev3", Channels: []string{"slack"}},
		{Severity: "sev4", Channels: []string{"webhook"}},
		{Severity: "sev5", Channels: []string{"webhook"}},
	}
}

// RegisterChannel adds a notification channel.
func (am *AlertManager) RegisterChannel(ch AlertChannel) {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.channels[ch.Name()] = ch
}

// ProcessIncident evaluates an incident envelope through the alert state
// machine: dedup → maintenance check → fire/update → route.
func (am *AlertManager) ProcessIncident(ctx context.Context, envelope domain.Envelope) error {
	if !isIncidentEvent(envelope) {
		return nil
	}

	severity := extractSeverity(envelope)
	dedupKey := fmt.Sprintf("%s:%s:%s", envelope.WorkspaceID, envelope.EntityID, severity)
	now := time.Now().UTC()

	am.mu.Lock()

	// Check maintenance windows
	if am.isInMaintenance(envelope, now) {
		am.mu.Unlock()
		slog.Debug("alert suppressed: maintenance window", "dedup_key", dedupKey)
		return nil
	}

	// Deduplication: check if we've seen this alert recently
	if existingID, ok := am.dedupIndex[dedupKey]; ok {
		if existing, ok := am.alerts[existingID]; ok {
			// Update existing alert
			if existing.Status == AlertStatusSnoozed && now.Before(existing.SnoozedUntil) {
				am.mu.Unlock()
				return nil // Still snoozed
			}
			if existing.Status == AlertStatusResolved {
				// Re-fire a resolved alert
				existing.Status = AlertStatusFiring
				existing.FiredAt = now
			}
			// Check dedup window
			if now.Sub(existing.LastNotifiedAt) < am.cfg.DedupWindow {
				existing.NotifyCount++
				am.mu.Unlock()
				return nil // Within dedup window
			}
			existing.LastNotifiedAt = now
			existing.NotifyCount++
			am.mu.Unlock()
			return am.route(ctx, existing)
		}
	}

	// New alert
	alertID := fmt.Sprintf("alert_%d", now.UnixNano())
	alert := &Alert{
		ID:             alertID,
		IncidentID:     envelope.EntityID,
		WorkspaceID:    envelope.WorkspaceID,
		Severity:       severity,
		Status:         AlertStatusFiring,
		DedupKey:       dedupKey,
		FiredAt:        now,
		NotifyCount:    1,
		LastNotifiedAt: now,
	}
	am.alerts[alertID] = alert
	am.dedupIndex[dedupKey] = alertID
	am.mu.Unlock()

	return am.route(ctx, alert)
}

// Acknowledge transitions an alert to acknowledged state.
func (am *AlertManager) Acknowledge(alertID string) error {
	am.mu.Lock()
	defer am.mu.Unlock()
	alert, ok := am.alerts[alertID]
	if !ok {
		return fmt.Errorf("alert %q not found", alertID)
	}
	alert.Status = AlertStatusAcknowledged
	alert.AcknowledgedAt = time.Now().UTC()
	return nil
}

// Snooze puts an alert to sleep for the given duration.
func (am *AlertManager) Snooze(alertID string, duration time.Duration) error {
	am.mu.Lock()
	defer am.mu.Unlock()
	alert, ok := am.alerts[alertID]
	if !ok {
		return fmt.Errorf("alert %q not found", alertID)
	}
	if duration <= 0 {
		duration = am.cfg.DefaultSnooze
	}
	alert.Status = AlertStatusSnoozed
	alert.SnoozedUntil = time.Now().UTC().Add(duration)
	return nil
}

// Resolve marks an alert as resolved.
func (am *AlertManager) Resolve(alertID string) error {
	am.mu.Lock()
	defer am.mu.Unlock()
	alert, ok := am.alerts[alertID]
	if !ok {
		return fmt.Errorf("alert %q not found", alertID)
	}
	alert.Status = AlertStatusResolved
	alert.ResolvedAt = time.Now().UTC()
	return nil
}

// ListAlerts returns all alerts, optionally filtered by status.
func (am *AlertManager) ListAlerts(status AlertStatus) []Alert {
	am.mu.RLock()
	defer am.mu.RUnlock()
	var result []Alert
	for _, a := range am.alerts {
		if status == "" || a.Status == status {
			result = append(result, *a)
		}
	}
	return result
}

// GetAlert returns a specific alert.
func (am *AlertManager) GetAlert(id string) (*Alert, error) {
	am.mu.RLock()
	defer am.mu.RUnlock()
	a, ok := am.alerts[id]
	if !ok {
		return nil, fmt.Errorf("alert %q not found", id)
	}
	return a, nil
}

// AddMaintenanceWindow adds a maintenance window.
func (am *AlertManager) AddMaintenanceWindow(mw MaintenanceWindow) {
	am.mu.Lock()
	defer am.mu.Unlock()
	am.cfg.MaintenanceWindows = append(am.cfg.MaintenanceWindows, mw)
}

func (am *AlertManager) isInMaintenance(envelope domain.Envelope, now time.Time) bool {
	for _, mw := range am.cfg.MaintenanceWindows {
		if now.After(mw.StartTime) && now.Before(mw.EndTime) {
			if len(mw.QueueIDs) == 0 {
				return true // Global maintenance window
			}
			for _, qID := range mw.QueueIDs {
				if qID == envelope.EntityID || qID == envelope.Normalized.QueueID {
					return true
				}
			}
		}
	}
	return false
}

func (am *AlertManager) route(ctx context.Context, alert *Alert) error {
	am.mu.RLock()
	var targetChannels []string
	for _, rule := range am.cfg.RoutingRules {
		if rule.Severity == alert.Severity {
			targetChannels = rule.Channels
			break
		}
	}
	if len(targetChannels) == 0 {
		targetChannels = []string{"webhook"}
	}

	var channelsToSend []AlertChannel
	for _, chName := range targetChannels {
		if ch, ok := am.channels[chName]; ok {
			channelsToSend = append(channelsToSend, ch)
		}
	}
	am.mu.RUnlock()

	var lastErr error
	for _, ch := range channelsToSend {
		if err := ch.Send(ctx, alert); err != nil {
			slog.Error("alert routing failed", "channel", ch.Name(), "alert_id", alert.ID, "error", err)
			lastErr = err
		}
	}
	return lastErr
}

// Run processes envelopes from the event bus and routes alerts.
func (am *AlertManager) Run(ctx context.Context, subscription <-chan domain.Envelope) error {
	// Background: unsnooze expired alerts
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic recovered in alert unsnooze goroutine", "error", r)
			}
		}()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				am.unsnoozeExpired()
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case envelope, ok := <-subscription:
			if !ok {
				return nil
			}
			if err := am.ProcessIncident(ctx, envelope); err != nil {
				slog.Error("alert processing failed", "event_id", envelope.EventID, "error", err)
			}
		}
	}
}

func (am *AlertManager) unsnoozeExpired() {
	am.mu.Lock()
	defer am.mu.Unlock()
	now := time.Now().UTC()
	for _, alert := range am.alerts {
		if alert.Status == AlertStatusSnoozed && now.After(alert.SnoozedUntil) {
			alert.Status = AlertStatusFiring
			slog.Info("alert unsnoozed", "alert_id", alert.ID)
		}
	}
}
