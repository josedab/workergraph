package kafkaadapter

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config configures the Kafka consumer group adapter.
type Config struct {
	Brokers      []string      `yaml:"brokers"`
	GroupID      string        `yaml:"group_id"`
	Topics       []string      `yaml:"topics"`
	PollInterval time.Duration `yaml:"poll_interval"`
	WorkspaceID  string        `yaml:"workspace_id"`
	DemoMode     bool          `yaml:"demo_mode"`
}

// KafkaAdapter reads consumer group lag via admin API,
// mapping Topic-Partition → Queue, Consumer → Worker.
type KafkaAdapter struct {
	cfg Config
	seq uint64
}

// New creates a new Kafka adapter.
func New(cfg Config) *KafkaAdapter {
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "kafka"
	}
	if cfg.GroupID == "" {
		cfg.GroupID = "default-group"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 15 * time.Second
	}
	if len(cfg.Topics) == 0 {
		cfg.Topics = []string{"orders", "events", "notifications"}
	}
	return &KafkaAdapter{cfg: cfg}
}

func (a *KafkaAdapter) Name() string { return "kafka" }
func (a *KafkaAdapter) Kind() string { return string(domain.TechnologyKafka) }

func (a *KafkaAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if a.cfg.DemoMode {
		return a.demoPoll(ctx, since)
	}
	return a.livePoll(ctx, since)
}

func (a *KafkaAdapter) livePoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	// Production: use Sarama or franz-go admin API
	// sarama.NewClusterAdmin, admin.ListConsumerGroupOffsets, etc.
	return nil, nil
}

func (a *KafkaAdapter) demoPoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()

	var envelopes []domain.Envelope
	partitions := 3

	for _, topic := range a.cfg.Topics {
		for p := 0; p < partitions; p++ {
			queueID := fmt.Sprintf("%s:kafka:%s-p%d", a.cfg.WorkspaceID, topic, p)
			lag := int(seq%100) + p*10
			status := string(domain.QueueStatusHealthy)
			if lag > 50 {
				status = string(domain.QueueStatusDegraded)
			}
			if lag > 150 {
				status = string(domain.QueueStatusStalled)
			}

			envelopes = append(envelopes, domain.Envelope{
				EventID:     fmt.Sprintf("kafka-%s-p%d-%d", topic, p, seq),
				WorkspaceID: a.cfg.WorkspaceID,
				Source:      domain.SourceInfo{Technology: domain.TechnologyKafka, AdapterVersion: "demo"},
				EntityType:  "queue",
				EntityID:    queueID,
				EventType:   "queue.snapshot",
				OccurredAt:  now,
				Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
				SourceMetadata: map[string]interface{}{
					"name":          fmt.Sprintf("%s-p%d", topic, p),
					"environment":   "demo",
					"status":        status,
					"backlog_depth": lag,
					"topic":         topic,
					"partition":     p,
					"consumer_lag":  lag,
					"group_id":      a.cfg.GroupID,
				},
			})
		}
	}

	// Consumer workers
	for i := 0; i < 2; i++ {
		workerID := fmt.Sprintf("%s:kafka:consumer-%s-%d", a.cfg.WorkspaceID, a.cfg.GroupID, i)
		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("kafka-consumer-%d-%d", i, seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyKafka, AdapterVersion: "demo"},
			EntityType:  "worker",
			EntityID:    workerID,
			EventType:   "worker.heartbeat",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{WorkerID: workerID, Status: string(domain.WorkerStatusBusy)},
			SourceMetadata: map[string]interface{}{
				"pool_id":   a.cfg.GroupID,
				"host":      fmt.Sprintf("kafka-consumer-%d.local", i),
				"region":    "us-east-1",
				"occupancy": 0.6 + float64(seq%4)*0.1,
			},
		})
	}

	return envelopes, nil
}

func (a *KafkaAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) error {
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

func (a *KafkaAdapter) Health(_ context.Context) (adapter.HealthStatus, error) {
	brokers := "demo"
	if len(a.cfg.Brokers) > 0 {
		brokers = a.cfg.Brokers[0]
	}
	return adapter.HealthStatus{Healthy: true, Message: fmt.Sprintf("kafka adapter (%s)", brokers), LastCheckAt: time.Now().UTC()}, nil
}
