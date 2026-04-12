package sidekiqadapter

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

type Config struct {
	RedisAddr    string
	Namespace    string
	PollInterval time.Duration
	WorkspaceID  string
}

type SidekiqAdapter struct {
	cfg Config
	seq uint64
}

func New(cfg Config) *SidekiqAdapter {
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "demo-sidekiq"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 15 * time.Second
	}
	return &SidekiqAdapter{cfg: cfg}
}

func (a *SidekiqAdapter) Name() string { return "sidekiq" }
func (a *SidekiqAdapter) Kind() string { return string(domain.TechnologySidekiq) }

func (a *SidekiqAdapter) Poll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()
	queueID := fmt.Sprintf("%s:%s:default", a.cfg.WorkspaceID, a.cfg.Namespace)
	workerID := fmt.Sprintf("%s:%s:worker-%d", a.cfg.WorkspaceID, a.cfg.Namespace, (seq%3)+1)
	jobID := fmt.Sprintf("%s:%s:job-%d", a.cfg.WorkspaceID, a.cfg.Namespace, seq)
	attemptID := fmt.Sprintf("%s:%s:attempt-%d", a.cfg.WorkspaceID, a.cfg.Namespace, seq)
	backlog := 18 + int(seq%6)
	risk := 82.0 + float64(seq%10)
	status := string(domain.QueueStatusDegraded)
	if seq%4 == 0 {
		status = string(domain.QueueStatusStalled)
	}
	return []domain.Envelope{
		{
			EventID:     fmt.Sprintf("sidekiq-queue-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":                "default",
				"environment":         "demo",
				"service":             "sidekiq-api",
				"status":              status,
				"backlog_depth":       backlog,
				"retry_rate":          0.28,
				"drain_eta_seconds":   90,
				"risk_score":          risk,
				"owner_id":            "platform",
				"dead_lettered_count": int(seq % 7),
			},
		},
		{
			EventID:        fmt.Sprintf("sidekiq-worker-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "worker",
			EntityID:       workerID,
			EventType:      "worker.heartbeat",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{WorkerID: workerID, Status: string(domain.WorkerStatusBusy)},
			SourceMetadata: map[string]interface{}{"pool_id": "sidekiq-workers", "host": "sidekiq-worker.local", "region": "local", "occupancy": 0.66},
		},
		{
			EventID:        fmt.Sprintf("sidekiq-job-%d", seq),
			WorkspaceID:    a.cfg.WorkspaceID,
			Source:         domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "local"},
			EntityType:     "job",
			EntityID:       jobID,
			EventType:      "job.enqueued",
			OccurredAt:     now,
			Normalized:     domain.NormalizedData{QueueID: queueID, JobID: jobID},
			SourceMetadata: map[string]interface{}{"job_type": "HardJob", "correlation_id": fmt.Sprintf("sidekiq-%d", seq), "payload_classification": "internal"},
		},
		{
			EventID:     fmt.Sprintf("sidekiq-attempt-%d", seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologySidekiq, AdapterVersion: "demo", Cluster: "local"},
			EntityType:  "attempt",
			EntityID:    attemptID,
			EventType:   "attempt.started",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{JobID: jobID, WorkerID: workerID},
			SourceMetadata: map[string]interface{}{
				"number":     1,
				"started_at": now.Format(time.RFC3339),
			},
		},
	}, nil
}

func (a *SidekiqAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) error {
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

func (a *SidekiqAdapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
	select {
	case <-ctx.Done():
		return adapter.HealthStatus{}, ctx.Err()
	default:
	}
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("sidekiq demo adapter connected to %s", a.cfg.RedisAddr), LastCheckAt: time.Now().UTC()}, nil
}
