// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package sqsadapter implements the WorkerGraph adapter for AWS SQS queues.
package sqsadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config configures the SQS adapter.
type Config struct {
	Region       string        `yaml:"region"`
	QueueURLs    []string      `yaml:"queue_urls"`
	PollInterval time.Duration `yaml:"poll_interval"`
	WorkspaceID  string        `yaml:"workspace_id"`
	DemoMode     bool          `yaml:"demo_mode"`
	Endpoint     string        `yaml:"endpoint"`
}

// SQSAdapter polls AWS SQS for queue attributes,
// mapping SQS Queue → WG Queue.
type SQSAdapter struct {
	cfg    Config
	seq    uint64
	client *http.Client
}

// New creates a new SQS adapter.
func New(cfg Config) *SQSAdapter {
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "sqs"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 15 * time.Second
	}
	return &SQSAdapter{
		cfg:    cfg,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (a *SQSAdapter) Name() string { return "sqs" }
func (a *SQSAdapter) Kind() string { return string(domain.TechnologySQS) }

func (a *SQSAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if a.cfg.DemoMode {
		return a.demoPoll(ctx, since)
	}
	return a.livePoll(ctx, since)
}

// sqsQueueAttributes represents the response from SQS GetQueueAttributes.
type sqsQueueAttributes struct {
	ApproximateNumberOfMessages           int `json:"ApproximateNumberOfMessages"`
	ApproximateNumberOfMessagesNotVisible  int `json:"ApproximateNumberOfMessagesNotVisible"`
	ApproximateNumberOfMessagesDelayed     int `json:"ApproximateNumberOfMessagesDelayed"`
}

func (a *SQSAdapter) livePoll(ctx context.Context, _ time.Time) ([]domain.Envelope, error) {
	now := time.Now().UTC()
	var envelopes []domain.Envelope

	for _, queueURL := range a.cfg.QueueURLs {
		attrs, err := a.getQueueAttributes(ctx, queueURL)
		if err != nil {
			slog.Warn("sqs: failed to get queue attributes", "queue_url", queueURL, "error", err)
			continue
		}

		queueName := extractQueueName(queueURL)
		queueID := fmt.Sprintf("%s:sqs:%s", a.cfg.WorkspaceID, queueName)

		depth := attrs.ApproximateNumberOfMessages
		inFlight := attrs.ApproximateNumberOfMessagesNotVisible
		delayed := attrs.ApproximateNumberOfMessagesDelayed

		status := string(domain.QueueStatusHealthy)
		if depth > 25 {
			status = string(domain.QueueStatusDegraded)
		}
		if depth > 100 {
			status = string(domain.QueueStatusStalled)
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("sqs-%s-%d", queueName, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySQS, AdapterVersion: "live", Cluster: a.cfg.Region},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":          queueName,
				"environment":   "production",
				"status":        status,
				"backlog_depth": depth,
				"in_flight":     inFlight,
				"delayed":       delayed,
				"region":        a.cfg.Region,
				"queue_url":     queueURL,
			},
		})
	}

	return envelopes, nil
}

func (a *SQSAdapter) getQueueAttributes(ctx context.Context, queueURL string) (*sqsQueueAttributes, error) {
	// Build SQS GetQueueAttributes request
	endpoint := queueURL
	if a.cfg.Endpoint != "" {
		endpoint = a.cfg.Endpoint
	}

	reqURL := fmt.Sprintf("%s?Action=GetQueueAttributes&AttributeName.1=ApproximateNumberOfMessages&AttributeName.2=ApproximateNumberOfMessagesNotVisible&AttributeName.3=ApproximateNumberOfMessagesDelayed&Version=2012-11-05", endpoint)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("sqs: create request: %w", err)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sqs: request failed for %s: %w", queueURL, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("sqs: read response: %w", err)
	}

	// Try JSON response first (for local/mock SQS endpoints)
	var attrs sqsQueueAttributes
	if err := json.Unmarshal(body, &attrs); err == nil {
		return &attrs, nil
	}

	// Parse XML response from real SQS
	return parseXMLAttributes(string(body)), nil
}

func parseXMLAttributes(body string) *sqsQueueAttributes {
	attrs := &sqsQueueAttributes{}
	if v := extractXMLValue(body, "ApproximateNumberOfMessages"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			slog.Warn("sqs: failed to parse ApproximateNumberOfMessages", "value", v, "error", err)
		} else {
			attrs.ApproximateNumberOfMessages = n
		}
	}
	if v := extractXMLValue(body, "ApproximateNumberOfMessagesNotVisible"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			slog.Warn("sqs: failed to parse ApproximateNumberOfMessagesNotVisible", "value", v, "error", err)
		} else {
			attrs.ApproximateNumberOfMessagesNotVisible = n
		}
	}
	if v := extractXMLValue(body, "ApproximateNumberOfMessagesDelayed"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			slog.Warn("sqs: failed to parse ApproximateNumberOfMessagesDelayed", "value", v, "error", err)
		} else {
			attrs.ApproximateNumberOfMessagesDelayed = n
		}
	}
	return attrs
}

func extractXMLValue(xml, name string) string {
	// Simple XML extraction: find <Name>X</Name><Value>Y</Value> pattern
	nameTag := "<Name>" + name + "</Name>"
	idx := strings.Index(xml, nameTag)
	if idx < 0 {
		return ""
	}
	valueStart := strings.Index(xml[idx:], "<Value>")
	if valueStart < 0 {
		return ""
	}
	valueEnd := strings.Index(xml[idx+valueStart:], "</Value>")
	if valueEnd < 0 {
		return ""
	}
	return xml[idx+valueStart+7 : idx+valueStart+valueEnd]
}

func extractQueueName(queueURL string) string {
	parts := strings.Split(queueURL, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return queueURL
}

func (a *SQSAdapter) demoPoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()

	queues := []struct {
		name       string
		depth      int
		inFlight   int
		dlqDepth   int
	}{
		{"orders-queue", 12 + int(seq%20), 3 + int(seq%5), int(seq % 3)},
		{"notifications-queue", 5 + int(seq%10), 1, 0},
		{"analytics-queue", 30 + int(seq%50), 8 + int(seq%10), int(seq % 5)},
	}

	var envelopes []domain.Envelope
	for _, q := range queues {
		queueID := fmt.Sprintf("%s:sqs:%s", a.cfg.WorkspaceID, q.name)
		status := string(domain.QueueStatusHealthy)
		if q.depth > 25 {
			status = string(domain.QueueStatusDegraded)
		}
		if q.depth > 60 {
			status = string(domain.QueueStatusStalled)
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("sqs-%s-%d", q.name, seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySQS, AdapterVersion: "demo", Cluster: a.cfg.Region},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":                q.name,
				"environment":         "demo",
				"status":              status,
				"backlog_depth":       q.depth,
				"in_flight":           q.inFlight,
				"dead_lettered_count": q.dlqDepth,
				"region":              a.cfg.Region,
			},
		})

		// DLQ as separate queue if non-zero
		if q.dlqDepth > 0 {
			dlqID := fmt.Sprintf("%s:sqs:%s-dlq", a.cfg.WorkspaceID, q.name)
			envelopes = append(envelopes, domain.Envelope{
				EventID:     fmt.Sprintf("sqs-%s-dlq-%d", q.name, seq),
				WorkspaceID: a.cfg.WorkspaceID,
				Source:      domain.SourceInfo{Technology: domain.TechnologySQS, AdapterVersion: "demo"},
				EntityType:  "queue",
				EntityID:    dlqID,
				EventType:   "queue.snapshot",
				OccurredAt:  now,
				Normalized:  domain.NormalizedData{QueueID: dlqID, Status: string(domain.QueueStatusDegraded)},
				SourceMetadata: map[string]interface{}{
					"name":                q.name + "-dlq",
					"environment":         "demo",
					"status":              string(domain.QueueStatusDegraded),
					"backlog_depth":       q.dlqDepth,
					"dead_lettered_count": q.dlqDepth,
				},
			})
		}
	}

	return envelopes, nil
}

func (a *SQSAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(a.cfg.PollInterval)
		defer ticker.Stop()
		var since time.Time
		for {
			events, err := a.Poll(ctx, since)
			since = time.Now().UTC()
			if err == nil {
				for _, e := range events {
					select {
					case <-ctx.Done():
						return
					case sink <- e:
					}
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return done, nil
}

func (a *SQSAdapter) Health(_ context.Context) (adapter.HealthStatus, error) {
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("sqs adapter (%s)", a.cfg.Region), LastCheckAt: time.Now().UTC()}, nil
}
