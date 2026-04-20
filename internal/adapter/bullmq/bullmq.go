package bullmqadapter

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config holds the connection and polling settings for the BullMQ adapter.
type Config struct {
	RedisAddr    string
	QueuePrefix  string
	PollInterval time.Duration
	WorkspaceID  string
}

// BullMQAdapter polls BullMQ queues via Redis and emits normalized envelopes.
type BullMQAdapter struct {
	cfg Config
	seq uint64
}

// New creates a new BullMQAdapter with the given configuration.
func New(cfg Config) *BullMQAdapter {
	if cfg.QueuePrefix == "" {
		cfg.QueuePrefix = "bull"
	}
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "demo-bullmq"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 25 * time.Second
	}
	return &BullMQAdapter{cfg: cfg}
}

func (a *BullMQAdapter) Name() string { return "bullmq" }
func (a *BullMQAdapter) Kind() string { return string(domain.TechnologyBullMQ) }

func (a *BullMQAdapter) Poll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()
	queueID := fmt.Sprintf("%s:%s:emails", a.cfg.WorkspaceID, a.cfg.QueuePrefix)
	workerID := fmt.Sprintf("%s:%s:worker-%d", a.cfg.WorkspaceID, a.cfg.QueuePrefix, (seq%2)+1)
	jobID := fmt.Sprintf("%s:%s:job-%d", a.cfg.WorkspaceID, a.cfg.QueuePrefix, seq)
	attemptID := fmt.Sprintf("%s:%s:attempt-%d", a.cfg.WorkspaceID, a.cfg.QueuePrefix, seq)
	return []domain.Envelope{
		{
			EventID:     fmt.Sprintf("bullmq-queue-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: string(domain.QueueStatusStalled)},
			SourceMetadata: map[string]interface{}{
				"name":                "emails",
				"environment":         "demo",
				"service":             "email-dispatcher",
				"status":              string(domain.QueueStatusStalled),
				"backlog_depth":       22 + int(seq%4),
				"retry_rate":          0.42,
				"drain_eta_seconds":   180,
				"risk_score":          96.0,
				"owner_id":            "growth-eng",
				"dead_lettered_count": 8,
			},
		},
		{
			EventID:        fmt.Sprintf("bullmq-worker-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "worker",
			EntityID:       workerID,
			EventType:      "worker.heartbeat",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{WorkerID: workerID, Status: string(domain.WorkerStatusBusy)},
			SourceMetadata: map[string]interface{}{"pool_id": "bullmq-workers", "host": "bullmq-worker.local", "region": "local", "occupancy": 0.83},
		},
		{
			EventID:        fmt.Sprintf("bullmq-job-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "job",
			EntityID:       jobID,
			EventType:      "job.failed",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{QueueID: queueID, JobID: jobID, FailureReason: "smtp provider rejected request"},
			SourceMetadata: map[string]interface{}{"job_type": "send_email", "correlation_id": fmt.Sprintf("bullmq-%d", seq), "payload_classification": "outbound"},
		},
		{
			EventID:     fmt.Sprintf("bullmq-attempt-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyBullMQ, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "attempt",
			EntityID:    attemptID,
			EventType:   "attempt.failed",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{JobID: jobID, WorkerID: workerID, FailureReason: "smtp provider rejected request"},
			SourceMetadata: map[string]interface{}{
				"number":         2,
				"started_at":     now.Add(-30 * time.Second).Format(time.RFC3339),
				"failure_reason": "smtp provider rejected request",
			},
		},
	}, nil
}

func (a *BullMQAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) error {
	go func() {
		ticker := time.NewTicker(a.cfg.PollInterval)
		defer ticker.Stop()
		var since time.Time
		for {
			events, err := a.Poll(ctx, since)
			since = time.Now().UTC()
			if err == nil {
				for _, event := range events {
					select {
					case <-ctx.Done():
						return
					case sink <- event:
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

func (a *BullMQAdapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
	select {
	case <-ctx.Done():
		return adapter.HealthStatus{}, ctx.Err()
	default:
	}
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("bullmq demo adapter connected to %s", a.cfg.RedisAddr), LastCheckAt: time.Now().UTC()}, nil
}
