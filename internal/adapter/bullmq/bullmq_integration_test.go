// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package bullmqadapter_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	bullmqadapter "github.com/workergraph/workergraph/internal/adapter/bullmq"
)

func redisAddr() string {
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		return addr
	}
	return "localhost:6379"
}

func skipIfNoRedis(t *testing.T) redis.UniversalClient {
	t.Helper()
	if os.Getenv("INTEGRATION") == "" {
		t.Skip("set INTEGRATION=1 and REDIS_ADDR to run integration tests")
	}
	client := redis.NewClient(&redis.Options{Addr: redisAddr()})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("redis not reachable at %s: %v", redisAddr(), err)
	}
	return client
}

func seedBullMQRedis(t *testing.T, client redis.UniversalClient) {
	t.Helper()
	ctx := context.Background()
	pipe := client.Pipeline()

	prefix := "bull"

	// Seed queue meta
	pipe.HSet(ctx, prefix+":emails:meta", "paused", "0", "count", "50")
	pipe.HSet(ctx, prefix+":payments:meta", "paused", "0", "count", "10")

	// Seed wait sorted set (BullMQ v3 style)
	pipe.ZAdd(ctx, prefix+":emails:wait", redis.Z{Score: 1, Member: "1"})
	pipe.ZAdd(ctx, prefix+":emails:wait", redis.Z{Score: 2, Member: "2"})
	pipe.ZAdd(ctx, prefix+":emails:wait", redis.Z{Score: 3, Member: "3"})

	// Seed active sorted set
	pipe.ZAdd(ctx, prefix+":emails:active", redis.Z{Score: 1, Member: "4"})
	pipe.ZAdd(ctx, prefix+":emails:active", redis.Z{Score: 2, Member: "5"})

	// Seed completed sorted set
	for i := 0; i < 20; i++ {
		pipe.ZAdd(ctx, prefix+":emails:completed", redis.Z{Score: float64(i), Member: string(rune('a' + i))})
	}

	// Seed failed sorted set
	pipe.ZAdd(ctx, prefix+":emails:failed", redis.Z{Score: 1, Member: "f1"})
	pipe.ZAdd(ctx, prefix+":emails:failed", redis.Z{Score: 2, Member: "f2"})

	// Seed delayed sorted set
	pipe.ZAdd(ctx, prefix+":emails:delayed",
		redis.Z{Score: float64(time.Now().Add(5 * time.Minute).Unix()), Member: "d1"},
	)

	// Seed payments queue
	pipe.ZAdd(ctx, prefix+":payments:wait", redis.Z{Score: 1, Member: "p1"})
	pipe.ZAdd(ctx, prefix+":payments:completed", redis.Z{Score: 1, Member: "pc1"})

	if _, err := pipe.Exec(ctx); err != nil {
		t.Fatalf("seed bullmq redis: %v", err)
	}

	t.Cleanup(func() {
		keys := []string{
			prefix + ":emails:meta", prefix + ":payments:meta",
			prefix + ":emails:wait", prefix + ":emails:active",
			prefix + ":emails:completed", prefix + ":emails:failed",
			prefix + ":emails:delayed",
			prefix + ":payments:wait", prefix + ":payments:completed",
		}
		client.Del(context.Background(), keys...)
	})
}

func TestIntegration_BullMQRedisPoll(t *testing.T) {
	client := skipIfNoRedis(t)
	defer client.Close()
	seedBullMQRedis(t, client)

	adapter := bullmqadapter.New(bullmqadapter.Config{
		RedisAddr:   redisAddr(),
		QueuePrefix: "bull",
		QueueNames:  []string{"emails", "payments"},
		WorkspaceID: "ws-bullmq-int",
		DemoMode:    false,
	})

	ctx := context.Background()
	envelopes, err := adapter.Poll(ctx, time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}

	// Should get queue snapshots + worker heartbeats for emails and payments
	if len(envelopes) < 2 {
		t.Fatalf("expected at least 2 envelopes, got %d", len(envelopes))
	}

	entityTypes := map[string]int{}
	for _, env := range envelopes {
		entityTypes[env.EntityType]++
		if env.WorkspaceID != "ws-bullmq-int" {
			t.Errorf("wrong workspace: %s", env.WorkspaceID)
		}
	}

	if entityTypes["queue"] < 2 {
		t.Errorf("expected at least 2 queue envelopes, got %d", entityTypes["queue"])
	}

	// Verify emails queue has expected metrics
	for _, env := range envelopes {
		if env.EntityType == "queue" {
			meta := env.SourceMetadata
			if name, ok := meta["name"].(string); ok && name == "emails" {
				if waiting, ok := meta["waiting_count"].(int); ok && waiting < 1 {
					t.Errorf("expected waiting > 0, got %d", waiting)
				}
				if failed, ok := meta["failed_count"].(int); ok && failed < 1 {
					t.Errorf("expected failed > 0, got %d", failed)
				}
				return
			}
		}
	}
}

func TestIntegration_BullMQDiscoverQueues(t *testing.T) {
	client := skipIfNoRedis(t)
	defer client.Close()
	seedBullMQRedis(t, client)

	// Don't provide QueueNames - let it discover from meta keys
	adapter := bullmqadapter.New(bullmqadapter.Config{
		RedisAddr:   redisAddr(),
		QueuePrefix: "bull",
		WorkspaceID: "ws-bullmq-discover",
		DemoMode:    false,
	})

	envelopes, err := adapter.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}

	if len(envelopes) < 2 {
		t.Fatalf("expected at least 2 envelopes from discovered queues, got %d", len(envelopes))
	}
}

func TestIntegration_BullMQHealth(t *testing.T) {
	_ = skipIfNoRedis(t)

	adapter := bullmqadapter.New(bullmqadapter.Config{
		RedisAddr:   redisAddr(),
		WorkspaceID: "ws-bullmq-health",
		DemoMode:    false,
	})

	health, err := adapter.Health(context.Background())
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if !health.Healthy {
		t.Fatalf("expected healthy, got: %s", health.Message)
	}
}
