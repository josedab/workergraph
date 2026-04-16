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

// WebhookConfig configures the webhook notification subscriber.
type WebhookConfig struct {
	URL     string            `yaml:"url" json:"url"`
	Headers map[string]string `yaml:"headers" json:"headers"`
	Timeout time.Duration     `yaml:"timeout" json:"timeout"`
}

// WebhookSubscriber listens on an event bus subscription channel and POSTs
// incident-related events to a configurable webhook URL.
type WebhookSubscriber struct {
	cfg    WebhookConfig
	client *http.Client
}

// WebhookPayload is the JSON body sent to the webhook endpoint.
type WebhookPayload struct {
	EventType string          `json:"event_type"`
	Timestamp time.Time       `json:"timestamp"`
	Incident  domain.Incident `json:"incident"`
}

// NewWebhookSubscriber creates a new webhook subscriber with the given config.
func NewWebhookSubscriber(cfg WebhookConfig) *WebhookSubscriber {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &WebhookSubscriber{
		cfg:    cfg,
		client: &http.Client{Timeout: timeout},
	}
}

// Run processes envelopes from the subscription channel and sends webhook
// notifications for incident events. It blocks until the context is cancelled
// or the channel is closed.
func (w *WebhookSubscriber) Run(ctx context.Context, subscription <-chan domain.Envelope) error {
	if w.cfg.URL == "" {
		return fmt.Errorf("notify: webhook URL is required")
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
			if err := w.send(ctx, envelope); err != nil {
				slog.Error("webhook notification failed", "event_id", envelope.EventID, "url", w.cfg.URL, "error", err)
			}
		}
	}
}

func isIncidentEvent(envelope domain.Envelope) bool {
	return envelope.EntityType == "incident"
}

func (w *WebhookSubscriber) send(ctx context.Context, envelope domain.Envelope) error {
	payload := WebhookPayload{
		EventType: envelope.EventType,
		Timestamp: envelope.OccurredAt,
		Incident: domain.Incident{
			ID:          envelope.EntityID,
			WorkspaceID: envelope.WorkspaceID,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("notify: marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("notify: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "WorkerGraph-Webhook/1.0")
	for k, v := range w.cfg.Headers {
		req.Header.Set(k, v)
	}

	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("notify: send webhook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("notify: webhook returned status %d", resp.StatusCode)
	}

	slog.Debug("webhook notification sent", "event_id", envelope.EventID, "url", w.cfg.URL, "status", resp.StatusCode)
	return nil
}
