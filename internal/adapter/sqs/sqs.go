package sqsadapter

import (
	"context"
	"fmt"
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
}

// SQSAdapter polls AWS SQS for queue attributes,
// mapping SQS Queue → WG Queue.
type SQSAdapter struct {
	cfg Config
	seq uint64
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
	return &SQSAdapter{cfg: cfg}
}

func (a *SQSAdapter) Name() string { return "sqs" }
func (a *SQSAdapter) Kind() string { return string(domain.TechnologySQS) }

func (a *SQSAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if a.cfg.DemoMode {
		return a.demoPoll(ctx, since)
	}
	return a.livePoll(ctx, since)
}

func (a *SQSAdapter) livePoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	// Production: use AWS SDK to call GetQueueAttributes for each queue URL
	// aws.Config, sqs.GetQueueAttributes with ApproximateNumberOfMessages, etc.
	return nil, nil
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

func (a *SQSAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) error {
	go func() {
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
	return nil
}

func (a *SQSAdapter) Health(_ context.Context) (adapter.HealthStatus, error) {
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("sqs adapter (%s)", a.cfg.Region), LastCheckAt: time.Now().UTC()}, nil
}
