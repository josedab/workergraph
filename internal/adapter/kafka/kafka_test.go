// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package kafkaadapter

import (
	"context"
	"testing"
	"time"
)

func TestKafkaAdapter_DemoPoll(t *testing.T) {
	a := New(Config{DemoMode: true, WorkspaceID: "test-kafka", Topics: []string{"orders", "events"}})
	envelopes, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 2 topics * 3 partitions + 2 workers = 8
	if len(envelopes) < 8 {
		t.Fatalf("expected at least 8 envelopes, got %d", len(envelopes))
	}

	var hasQueue, hasWorker bool
	for _, e := range envelopes {
		if e.EntityType == "queue" {
			hasQueue = true
		}
		if e.EntityType == "worker" {
			hasWorker = true
		}
	}
	if !hasQueue || !hasWorker {
		t.Errorf("expected both queue and worker envelopes; got queue=%v worker=%v", hasQueue, hasWorker)
	}
}

func TestKafkaAdapter_Name(t *testing.T) {
	a := New(Config{})
	if a.Name() != "kafka" {
		t.Errorf("expected 'kafka', got %s", a.Name())
	}
	if a.Kind() != "kafka" {
		t.Errorf("expected 'kafka', got %s", a.Kind())
	}
}

func TestKafkaAdapter_Health(t *testing.T) {
	a := New(Config{DemoMode: true})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Error("expected healthy status")
	}
}
