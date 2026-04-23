package celeryadapter

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config holds the connection and polling settings for the Celery adapter.
type Config struct {
	BrokerURL     string
	ResultBackend string
	PollInterval  time.Duration
	WorkspaceID   string
}

// CeleryAdapter polls Celery task state and emits normalized envelopes.
type CeleryAdapter struct {
	cfg Config
	seq uint64
}

// New creates a new CeleryAdapter with the given configuration.
func New(cfg Config) *CeleryAdapter {
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "demo-celery"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 20 * time.Second
	}
	return &CeleryAdapter{cfg: cfg}
}

func (a *CeleryAdapter) Name() string { return "celery" }
func (a *CeleryAdapter) Kind() string { return string(domain.TechnologyCelery) }

func (a *CeleryAdapter) Poll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()
	queueID := fmt.Sprintf("%s:celery:default", a.cfg.WorkspaceID)
	workerID := fmt.Sprintf("%s:celery:worker-%d", a.cfg.WorkspaceID, (seq%4)+1)
	jobID := fmt.Sprintf("%s:celery:task-%d", a.cfg.WorkspaceID, seq)
	attemptID := fmt.Sprintf("%s:celery:attempt-%d", a.cfg.WorkspaceID, seq)
	workerStatus := string(domain.WorkerStatusIdle)
	if seq%5 == 0 {
		workerStatus = string(domain.WorkerStatusOffline)
	}
	return []domain.Envelope{
		{
			EventID:     fmt.Sprintf("celery-queue-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: string(domain.QueueStatusDegraded)},
			SourceMetadata: map[string]interface{}{
				"name":                "celery",
				"environment":         "demo",
				"service":             "celery-worker",
				"status":              string(domain.QueueStatusDegraded),
				"backlog_depth":       14 + int(seq%5),
				"retry_rate":          0.35,
				"drain_eta_seconds":   75,
				"risk_score":          88.0,
				"owner_id":            "data-platform",
				"dead_lettered_count": 2,
			},
		},
		{
			EventID:        fmt.Sprintf("celery-worker-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "worker",
			EntityID:       workerID,
			EventType:      "worker.heartbeat",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{WorkerID: workerID, Status: workerStatus},
			SourceMetadata: map[string]interface{}{"pool_id": "celery-workers", "host": "celery-worker.local", "region": "local", "occupancy": 0.41},
		},
		{
			EventID:        fmt.Sprintf("celery-job-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "job",
			EntityID:       jobID,
			EventType:      "job.failed",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{QueueID: queueID, JobID: jobID, FailureReason: "upstream timeout"},
			SourceMetadata: map[string]interface{}{"job_type": "process_document", "correlation_id": fmt.Sprintf("celery-%d", seq), "payload_classification": "customer"},
		},
		{
			EventID:     fmt.Sprintf("celery-attempt-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyCelery, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "attempt",
			EntityID:    attemptID,
			EventType:   "attempt.failed",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{JobID: jobID, WorkerID: workerID, FailureReason: "temporary upstream timeout"},
			SourceMetadata: map[string]interface{}{
				"number":         int((seq % 3) + 1),
				"started_at":     now.Add(-15 * time.Second).Format(time.RFC3339),
				"failure_reason": "temporary upstream timeout",
			},
		},
	}, nil
}

func (a *CeleryAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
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
	return done, nil
}

func (a *CeleryAdapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
	select {
	case <-ctx.Done():
		return adapter.HealthStatus{}, ctx.Err()
	default:
	}
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("celery demo adapter connected to %s", a.cfg.BrokerURL), LastCheckAt: time.Now().UTC()}, nil
}
