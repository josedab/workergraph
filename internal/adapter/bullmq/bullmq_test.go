package bullmqadapter_test

import (
	"context"
	"testing"
	"time"

	bullmqadapter "github.com/workergraph/workergraph/internal/adapter/bullmq"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestNew_Defaults(t *testing.T) {
	a := bullmqadapter.New(bullmqadapter.Config{})
	if a.Name() != "bullmq" {
		t.Fatalf("expected name bullmq, got %s", a.Name())
	}
	if a.Kind() != string(domain.TechnologyBullMQ) {
		t.Fatalf("expected kind %s, got %s", domain.TechnologyBullMQ, a.Kind())
	}
}

func TestPoll_ReturnsEnvelopes(t *testing.T) {
	a := bullmqadapter.New(bullmqadapter.Config{RedisAddr: "localhost:6379", WorkspaceID: "test-ws"})
	ctx := context.Background()

	envelopes, err := a.Poll(ctx, time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envelopes) != 4 {
		t.Fatalf("expected 4 envelopes, got %d", len(envelopes))
	}
	for _, env := range envelopes {
		if env.WorkspaceID != "test-ws" {
			t.Errorf("expected workspace test-ws, got %s", env.WorkspaceID)
		}
		if env.Source.Technology != domain.TechnologyBullMQ {
			t.Errorf("expected technology %s, got %s", domain.TechnologyBullMQ, env.Source.Technology)
		}
	}
}

func TestPoll_SequenceIncrement(t *testing.T) {
	a := bullmqadapter.New(bullmqadapter.Config{WorkspaceID: "test-ws"})
	ctx := context.Background()

	first, _ := a.Poll(ctx, time.Time{})
	second, _ := a.Poll(ctx, time.Time{})

	if first[0].EventID == second[0].EventID {
		t.Error("expected different event IDs across polls")
	}
}

func TestStream_DeliversEnvelopes(t *testing.T) {
	a := bullmqadapter.New(bullmqadapter.Config{PollInterval: 50 * time.Millisecond, WorkspaceID: "test-ws"})
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	sink := make(chan domain.Envelope, 100)
	if err := a.Stream(ctx, sink); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	<-ctx.Done()
	if len(sink) == 0 {
		t.Error("expected at least one envelope from stream")
	}
}

func TestHealth_ReportsHealthy(t *testing.T) {
	a := bullmqadapter.New(bullmqadapter.Config{RedisAddr: "localhost:6379"})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Error("expected healthy status")
	}
}

func TestHealth_CancelledContext(t *testing.T) {
	a := bullmqadapter.New(bullmqadapter.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := a.Health(ctx)
	if err == nil {
		t.Error("expected error for cancelled context")
	}
}
