// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package operator

import (
	"context"
	"testing"
	"time"
)

func TestReconcilerApplyAndGet(t *testing.T) {
	r := NewReconciler(1 * time.Second)
	cr := &CustomResource{
		Kind:      KindWorkerGraph,
		Name:      "test-wg",
		Namespace: "default",
		Spec: &WorkerGraphSpec{
			WorkspaceID: "test-ws",
			Adapters: []AdapterSpec{
				{Name: "sidekiq", Type: "sidekiq", RedisAddr: "localhost:6379"},
			},
		},
	}
	if err := r.Apply(cr); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	got, ok := r.Get(KindWorkerGraph, "default", "test-wg")
	if !ok {
		t.Fatal("Get returned not found")
	}
	if got.Name != "test-wg" {
		t.Errorf("expected name test-wg, got %s", got.Name)
	}
	if got.Status.Phase != "Pending" {
		t.Errorf("expected phase Pending, got %s", got.Status.Phase)
	}
}

func TestReconcilerDelete(t *testing.T) {
	r := NewReconciler(1 * time.Second)
	cr := &CustomResource{Kind: KindQueueMonitor, Name: "qm-1", Namespace: "prod"}
	r.Apply(cr)
	if !r.Delete(KindQueueMonitor, "prod", "qm-1") {
		t.Error("Delete returned false for existing resource")
	}
	if _, ok := r.Get(KindQueueMonitor, "prod", "qm-1"); ok {
		t.Error("resource still exists after delete")
	}
}

func TestReconcilerList(t *testing.T) {
	r := NewReconciler(1 * time.Second)
	r.Apply(&CustomResource{Kind: KindWorkerGraph, Name: "wg-1"})
	r.Apply(&CustomResource{Kind: KindWorkerGraph, Name: "wg-2"})
	r.Apply(&CustomResource{Kind: KindQueueMonitor, Name: "qm-1"})

	wgs := r.List(KindWorkerGraph)
	if len(wgs) != 2 {
		t.Errorf("expected 2 WorkerGraph resources, got %d", len(wgs))
	}
	qms := r.List(KindQueueMonitor)
	if len(qms) != 1 {
		t.Errorf("expected 1 QueueMonitor resource, got %d", len(qms))
	}
}

func TestReconcileHandler(t *testing.T) {
	r := NewReconciler(1 * time.Second)
	called := false
	r.RegisterHandler(KindWorkerGraph, func(ctx context.Context, cr *CustomResource) error {
		called = true
		return nil
	})

	cr := &CustomResource{
		Kind: KindWorkerGraph,
		Name: "test-wg",
		Spec: &WorkerGraphSpec{WorkspaceID: "ws-1"},
	}
	r.Apply(cr)
	r.reconcileAll(context.Background())

	if !called {
		t.Error("handler was not called")
	}
	got, _ := r.Get(KindWorkerGraph, "default", "test-wg")
	if got.Status.Phase != "Ready" {
		t.Errorf("expected phase Ready, got %s", got.Status.Phase)
	}
}

func TestDefaultWorkerGraphHandler(t *testing.T) {
	handler := DefaultWorkerGraphHandler()
	cr := &CustomResource{
		Kind: KindWorkerGraph,
		Name: "valid-wg",
		Spec: &WorkerGraphSpec{
			Adapters: []AdapterSpec{
				{Name: "sk", Type: "sidekiq"},
			},
		},
	}
	if err := handler(context.Background(), cr); err != nil {
		t.Errorf("valid spec failed: %v", err)
	}

	crBad := &CustomResource{
		Kind: KindWorkerGraph,
		Name: "bad-wg",
		Spec: &WorkerGraphSpec{
			Adapters: []AdapterSpec{
				{Name: "", Type: "sidekiq"},
			},
		},
	}
	if err := handler(context.Background(), crBad); err == nil {
		t.Error("expected error for empty adapter name")
	}
}

func TestApplyValidation(t *testing.T) {
	r := NewReconciler(1 * time.Second)
	if err := r.Apply(&CustomResource{Kind: KindWorkerGraph}); err == nil {
		t.Error("expected error for empty name")
	}
	if err := r.Apply(&CustomResource{Name: "test"}); err == nil {
		t.Error("expected error for empty kind")
	}
}
