package sidekiqadapter_test

import (
	"context"
	"testing"
	"time"

	sidekiqadapter "github.com/workergraph/workergraph/internal/adapter/sidekiq"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestSidekiqAdapterPollHealthAndIdentity(t *testing.T) {
	adapter := sidekiqadapter.New(sidekiqadapter.Config{
		RedisAddr:   "localhost:6379",
		Namespace:   "payments",
		WorkspaceID: "ws-sidekiq",
		DemoMode:    true,
	})

	if got := adapter.Name(); got != "sidekiq" {
		t.Fatalf("unexpected adapter name: %s", got)
	}
	if got := adapter.Kind(); got != string(domain.TechnologySidekiq) {
		t.Fatalf("unexpected adapter kind: %s", got)
	}

	events, err := adapter.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if len(events) != 4 {
		t.Fatalf("expected 4 envelopes, got %d", len(events))
	}

	seen := map[string]bool{}
	for _, event := range events {
		seen[event.EntityType] = true
		if event.WorkspaceID != "ws-sidekiq" {
			t.Fatalf("unexpected workspace id in envelope: %+v", event)
		}
		if event.Source.Technology != domain.TechnologySidekiq {
			t.Fatalf("unexpected technology in envelope: %+v", event)
		}
	}

	for _, entityType := range []string{"queue", "job", "attempt", "worker"} {
		if !seen[entityType] {
			t.Fatalf("expected envelope for %s", entityType)
		}
	}

	health, err := adapter.Health(context.Background())
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if !health.Healthy {
		t.Fatalf("expected healthy status, got %+v", health)
	}
	if health.Message == "" || health.LastCheckAt.IsZero() {
		t.Fatalf("unexpected health payload: %+v", health)
	}
}
