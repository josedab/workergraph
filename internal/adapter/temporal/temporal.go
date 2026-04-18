package temporaladapter

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config configures the Temporal adapter.
type Config struct {
	HostPort     string        `yaml:"host_port"`
	Namespace    string        `yaml:"namespace"`
	PollInterval time.Duration `yaml:"poll_interval"`
	WorkspaceID  string        `yaml:"workspace_id"`
	DemoMode     bool          `yaml:"demo_mode"`
}

// TemporalAdapter polls Temporal for workflow and activity status,
// mapping Workflow → Queue, Activity → Job, Worker → Worker.
type TemporalAdapter struct {
	cfg Config
	seq uint64
}

// New creates a new Temporal adapter.
func New(cfg Config) *TemporalAdapter {
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "temporal"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 15 * time.Second
	}
	return &TemporalAdapter{cfg: cfg}
}

func (a *TemporalAdapter) Name() string { return "temporal" }
func (a *TemporalAdapter) Kind() string { return string(domain.TechnologyTemporal) }

func (a *TemporalAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if a.cfg.DemoMode {
		return a.demoPoll(ctx, since)
	}
	return a.livePoll(ctx, since)
}

func (a *TemporalAdapter) livePoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	// Production: use Temporal Go SDK to list workflows/activities
	// temporalclient.Dial, client.ListWorkflow, etc.
	// For now, return empty when not in demo mode
	return nil, nil
}

func (a *TemporalAdapter) demoPoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()

	workflows := []string{"OrderProcessing", "PaymentFlow", "ShippingPipeline"}
	var envelopes []domain.Envelope

	for i, wf := range workflows {
		queueID := fmt.Sprintf("%s:%s:wf-%s", a.cfg.WorkspaceID, a.cfg.Namespace, wf)
		backlog := 5 + int(seq%8) + i*3
		status := string(domain.QueueStatusHealthy)
		if backlog > 15 {
			status = string(domain.QueueStatusDegraded)
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("temporal-wf-%s-%d", wf, seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyTemporal, AdapterVersion: "demo", Cluster: a.cfg.HostPort},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":          wf,
				"environment":   "demo",
				"status":        status,
				"backlog_depth": backlog,
				"workflow_type": wf,
				"namespace":     a.cfg.Namespace,
			},
		})

		// Activity as job
		activityID := fmt.Sprintf("%s:activity-%d", queueID, seq)
		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("temporal-activity-%s-%d", wf, seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyTemporal, AdapterVersion: "demo"},
			EntityType:  "job",
			EntityID:    activityID,
			EventType:   "job.enqueued",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, JobID: activityID},
			SourceMetadata: map[string]interface{}{
				"job_type":       fmt.Sprintf("%sActivity", wf),
				"correlation_id": fmt.Sprintf("temporal-%d", seq),
			},
		})
	}

	// Worker heartbeat
	workerID := fmt.Sprintf("%s:%s:worker-%d", a.cfg.WorkspaceID, a.cfg.Namespace, (seq%4)+1)
	envelopes = append(envelopes, domain.Envelope{
		EventID:     fmt.Sprintf("temporal-worker-%d", seq),
		WorkspaceID: a.cfg.WorkspaceID,
		Source:      domain.SourceInfo{Technology: domain.TechnologyTemporal, AdapterVersion: "demo"},
		EntityType:  "worker",
		EntityID:    workerID,
		EventType:   "worker.heartbeat",
		OccurredAt:  now,
		Normalized:  domain.NormalizedData{WorkerID: workerID, Status: string(domain.WorkerStatusBusy)},
		SourceMetadata: map[string]interface{}{
			"pool_id":   "temporal-workers",
			"host":      "temporal-worker.local",
			"region":    "us-east-1",
			"occupancy": 0.75,
		},
	})

	return envelopes, nil
}

func (a *TemporalAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) error {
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

func (a *TemporalAdapter) Health(_ context.Context) (adapter.HealthStatus, error) {
	msg := "temporal demo adapter"
	if !a.cfg.DemoMode {
		msg = fmt.Sprintf("temporal adapter targeting %s", a.cfg.HostPort)
	}
	return adapter.HealthStatus{Healthy: true, Message: msg, LastCheckAt: time.Now().UTC()}, nil
}
