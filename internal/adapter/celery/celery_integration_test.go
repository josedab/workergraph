// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package celeryadapter_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	celeryadapter "github.com/workergraph/workergraph/internal/adapter/celery"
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

func seedCeleryRedis(t *testing.T, client redis.UniversalClient) {
	t.Helper()
	ctx := context.Background()
	pipe := client.Pipeline()

	// Seed default celery queue
	task1, _ := json.Marshal(map[string]interface{}{
		"body":         "eyJ0YXNrIjogInByb2Nlc3NfZG9jdW1lbnQifQ==",
		"content-type": "application/json",
		"headers":      map[string]interface{}{"id": "task-001", "task": "process_document"},
	})
	pipe.RPush(ctx, "celery", string(task1))
	pipe.RPush(ctx, "celery", string(task1))

	// Seed custom queue via kombu bindings
	pipe.SAdd(ctx, "_kombu.binding.notifications", "notifications\x06\x16\x06\x16notifications")
	pipe.RPush(ctx, "notifications", string(task1))

	// Seed task results
	resultSuccess, _ := json.Marshal(map[string]interface{}{
		"status":    "SUCCESS",
		"result":    "ok",
		"task_id":   "task-result-001",
		"traceback": nil,
	})
	pipe.Set(ctx, "celery-task-meta-task-result-001", string(resultSuccess), 0)

	resultFailure, _ := json.Marshal(map[string]interface{}{
		"status":    "FAILURE",
		"result":    nil,
		"task_id":   "task-result-002",
		"traceback": "Traceback: ConnectionError: upstream timeout",
	})
	pipe.Set(ctx, "celery-task-meta-task-result-002", string(resultFailure), 0)

	// Seed unacked hash (active tasks)
	pipe.HSet(ctx, "unacked", "delivery-tag-1", `{"body":"..."}`)
	pipe.HSet(ctx, "unacked", "delivery-tag-2", `{"body":"..."}`)

	if _, err := pipe.Exec(ctx); err != nil {
		t.Fatalf("seed celery redis: %v", err)
	}

	t.Cleanup(func() {
		client.Del(ctx,
			"celery", "notifications",
			"_kombu.binding.notifications",
			"celery-task-meta-task-result-001",
			"celery-task-meta-task-result-002",
			"unacked",
		)
	})
}

func TestIntegration_CeleryRedisPoll(t *testing.T) {
	client := skipIfNoRedis(t)
	defer client.Close()
	seedCeleryRedis(t, client)

	adapter := celeryadapter.New(celeryadapter.Config{
		RedisAddr:   redisAddr(),
		WorkspaceID: "ws-celery-int",
		DemoMode:    false,
	})

	ctx := context.Background()
	envelopes, err := adapter.Poll(ctx, time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}

	// Should get: celery queue + notifications queue + worker + task results
	if len(envelopes) < 3 {
		t.Fatalf("expected at least 3 envelopes, got %d", len(envelopes))
	}

	entityTypes := map[string]int{}
	for _, env := range envelopes {
		entityTypes[env.EntityType]++
		if env.WorkspaceID != "ws-celery-int" {
			t.Errorf("wrong workspace: %s", env.WorkspaceID)
		}
	}

	if entityTypes["queue"] < 1 {
		t.Errorf("expected at least 1 queue envelope, got %d", entityTypes["queue"])
	}
}

func TestIntegration_CeleryHealth(t *testing.T) {
	_ = skipIfNoRedis(t)

	adapter := celeryadapter.New(celeryadapter.Config{
		RedisAddr:   redisAddr(),
		WorkspaceID: "ws-celery-health",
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

func TestIntegration_CelerySentinelConfig(t *testing.T) {
	if os.Getenv("INTEGRATION") == "" {
		t.Skip("set INTEGRATION=1 to run")
	}
	adapter := celeryadapter.New(celeryadapter.Config{
		SentinelAddrs:  []string{"localhost:26379"},
		SentinelMaster: "mymaster",
		WorkspaceID:    "ws-celery-sentinel",
		DemoMode:       false,
	})
	health, err := adapter.Health(context.Background())
	if err != nil {
		t.Fatalf("health should not error: %v", err)
	}
	if health.Healthy {
		t.Log("sentinel is actually available")
	}
}
