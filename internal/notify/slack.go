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

// SlackConfig configures Slack notifications via incoming webhook or Bot API.
type SlackConfig struct {
	WebhookURL string `yaml:"webhook_url" json:"webhook_url"`
	Channel    string `yaml:"channel" json:"channel"`
	BotToken   string `yaml:"bot_token" json:"bot_token"`
	Timeout    time.Duration `yaml:"timeout" json:"timeout"`
}

// SlackSubscriber sends incident notifications to Slack using Block Kit formatting.
type SlackSubscriber struct {
	cfg    SlackConfig
	client *http.Client
}

// NewSlackSubscriber creates a new Slack notification subscriber.
func NewSlackSubscriber(cfg SlackConfig) *SlackSubscriber {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &SlackSubscriber{
		cfg:    cfg,
		client: &http.Client{Timeout: timeout},
	}
}

// Run processes envelopes and sends Slack notifications for incident events.
func (s *SlackSubscriber) Run(ctx context.Context, subscription <-chan domain.Envelope) error {
	if s.cfg.WebhookURL == "" && s.cfg.BotToken == "" {
		return fmt.Errorf("notify: slack webhook_url or bot_token is required")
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
			if err := s.send(ctx, envelope); err != nil {
				slog.Error("slack notification failed", "event_id", envelope.EventID, "error", err)
			}
		}
	}
}

func (s *SlackSubscriber) send(ctx context.Context, envelope domain.Envelope) error {
	severity := extractSeverity(envelope)
	severityEmoji := severityToEmoji(severity)
	incidentType := extractString(envelope.SourceMetadata, "inc_type", envelope.EventType)

	blocks := map[string]interface{}{
		"blocks": []interface{}{
			map[string]interface{}{
				"type": "header",
				"text": map[string]interface{}{
					"type": "plain_text",
					"text": fmt.Sprintf("%s WorkerGraph Incident", severityEmoji),
				},
			},
			map[string]interface{}{
				"type": "section",
				"fields": []interface{}{
					map[string]interface{}{"type": "mrkdwn", "text": fmt.Sprintf("*Severity:*\n%s %s", severityEmoji, severity)},
					map[string]interface{}{"type": "mrkdwn", "text": fmt.Sprintf("*Type:*\n%s", incidentType)},
					map[string]interface{}{"type": "mrkdwn", "text": fmt.Sprintf("*Incident ID:*\n`%s`", envelope.EntityID)},
					map[string]interface{}{"type": "mrkdwn", "text": fmt.Sprintf("*Workspace:*\n%s", envelope.WorkspaceID)},
				},
			},
			map[string]interface{}{
				"type": "context",
				"elements": []interface{}{
					map[string]interface{}{"type": "mrkdwn", "text": fmt.Sprintf("Detected at %s", envelope.OccurredAt.Format(time.RFC3339))},
				},
			},
		},
	}

	if s.cfg.Channel != "" {
		blocks["channel"] = s.cfg.Channel
	}

	body, err := json.Marshal(blocks)
	if err != nil {
		return fmt.Errorf("notify: slack marshal: %w", err)
	}

	var url string
	var headers map[string]string
	if s.cfg.WebhookURL != "" {
		url = s.cfg.WebhookURL
		headers = map[string]string{"Content-Type": "application/json"}
	} else {
		url = "https://slack.com/api/chat.postMessage"
		headers = map[string]string{
			"Content-Type":  "application/json; charset=utf-8",
			"Authorization": "Bearer " + s.cfg.BotToken,
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("notify: slack request: %w", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("notify: slack send: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("notify: slack returned status %d", resp.StatusCode)
	}

	slog.Debug("slack notification sent", "event_id", envelope.EventID, "channel", s.cfg.Channel)
	return nil
}

func severityToEmoji(sev string) string {
	switch sev {
	case "sev1":
		return "🔴"
	case "sev2":
		return "🟠"
	case "sev3":
		return "🟡"
	case "sev4":
		return "🔵"
	default:
		return "⚪"
	}
}

func extractSeverity(envelope domain.Envelope) string {
	if sev, ok := envelope.SourceMetadata["severity"]; ok {
		return fmt.Sprint(sev)
	}
	return "sev5"
}

func extractString(meta map[string]interface{}, key, fallback string) string {
	if v, ok := meta[key]; ok {
		return fmt.Sprint(v)
	}
	return fallback
}
