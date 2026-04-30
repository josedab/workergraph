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

// PagerDutyConfig configures PagerDuty incident notifications via Events API v2.
type PagerDutyConfig struct {
	RoutingKey string        `yaml:"routing_key" json:"routing_key"`
	Timeout    time.Duration `yaml:"timeout" json:"timeout"`
}

// PagerDutySubscriber sends incident notifications to PagerDuty using Events API v2.
type PagerDutySubscriber struct {
	cfg    PagerDutyConfig
	client *http.Client
}

const pagerDutyEventsURL = "https://events.pagerduty.com/v2/enqueue"

// NewPagerDutySubscriber creates a new PagerDuty notification subscriber.
func NewPagerDutySubscriber(cfg PagerDutyConfig) *PagerDutySubscriber {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &PagerDutySubscriber{
		cfg:    cfg,
		client: &http.Client{Timeout: timeout},
	}
}

// Run processes envelopes and sends PagerDuty events for incident lifecycle changes.
func (p *PagerDutySubscriber) Run(ctx context.Context, subscription <-chan domain.Envelope) error {
	if p.cfg.RoutingKey == "" {
		return fmt.Errorf("notify: pagerduty routing_key is required")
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
			if err := p.send(ctx, envelope); err != nil {
				slog.Error("pagerduty notification failed", "event_id", envelope.EventID, "error", err)
			}
		}
	}
}

func (p *PagerDutySubscriber) send(ctx context.Context, envelope domain.Envelope) error {
	severity := extractSeverity(envelope)
	action := "trigger"

	// Auto-resolve when incident status is resolved
	if status, ok := envelope.SourceMetadata["status"]; ok {
		if fmt.Sprint(status) == string(domain.IncidentStatusResolved) {
			action = "resolve"
		}
	}

	pdSeverity := mapToPagerDutySeverity(severity)
	dedupKey := fmt.Sprintf("workergraph-%s-%s", envelope.WorkspaceID, envelope.EntityID)
	incidentType := extractString(envelope.SourceMetadata, "inc_type", envelope.EventType)

	event := map[string]interface{}{
		"routing_key":  p.cfg.RoutingKey,
		"event_action": action,
		"dedup_key":    dedupKey,
		"payload": map[string]interface{}{
			"summary":   fmt.Sprintf("[WorkerGraph] %s incident: %s (%s)", severity, incidentType, envelope.EntityID),
			"source":    "workergraph",
			"severity":  pdSeverity,
			"timestamp": envelope.OccurredAt.Format(time.RFC3339),
			"component": envelope.WorkspaceID,
			"group":     incidentType,
			"custom_details": map[string]interface{}{
				"incident_id":  envelope.EntityID,
				"workspace_id": envelope.WorkspaceID,
				"event_type":   envelope.EventType,
				"metadata":     envelope.SourceMetadata,
			},
		},
	}

	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("notify: pagerduty marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pagerDutyEventsURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("notify: pagerduty request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("notify: pagerduty send: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("notify: pagerduty returned status %d", resp.StatusCode)
	}

	slog.Debug("pagerduty notification sent", "event_id", envelope.EventID, "action", action, "dedup_key", dedupKey)
	return nil
}

func mapToPagerDutySeverity(sev string) string {
	switch sev {
	case "sev1":
		return "critical"
	case "sev2":
		return "error"
	case "sev3":
		return "warning"
	default:
		return "info"
	}
}
