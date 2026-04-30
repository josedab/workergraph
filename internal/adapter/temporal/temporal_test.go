// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package temporaladapter

import (
	"context"
	"testing"
	"time"
)

func TestTemporalAdapter_DemoPoll(t *testing.T) {
	a := New(Config{DemoMode: true, WorkspaceID: "test-temporal"})
	envelopes, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(envelopes) == 0 {
		t.Fatal("expected envelopes from demo poll")
	}

	var hasQueue, hasJob, hasWorker bool
	for _, e := range envelopes {
		switch e.EntityType {
		case "queue":
			hasQueue = true
		case "job":
			hasJob = true
		case "worker":
			hasWorker = true
		}
	}
	if !hasQueue || !hasJob || !hasWorker {
		t.Errorf("expected queue, job, and worker envelopes; got queue=%v job=%v worker=%v", hasQueue, hasJob, hasWorker)
	}
}

func TestTemporalAdapter_Name(t *testing.T) {
	a := New(Config{})
	if a.Name() != "temporal" {
		t.Errorf("expected 'temporal', got %s", a.Name())
	}
	if a.Kind() != "temporal" {
		t.Errorf("expected 'temporal', got %s", a.Kind())
	}
}

func TestTemporalAdapter_Health(t *testing.T) {
	a := New(Config{DemoMode: true})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Error("expected healthy status")
	}
}
