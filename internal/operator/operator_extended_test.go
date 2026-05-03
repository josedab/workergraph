// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package operator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReconciler_Run_CallsReconcileAllAtInterval(t *testing.T) {
	t.Parallel()
	r := NewReconciler(50 * time.Millisecond)
	var count int32

	r.RegisterHandler(KindWorkerGraph, func(ctx context.Context, cr *CustomResource) error {
		atomic.AddInt32(&count, 1)
		return nil
	})
	r.Apply(&CustomResource{Kind: KindWorkerGraph, Name: "wg-run", Spec: &WorkerGraphSpec{}})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()

	require.Eventually(t, func() bool {
		return atomic.LoadInt32(&count) >= 2
	}, 5*time.Second, time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != context.Canceled {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not exit")
	}

	c := atomic.LoadInt32(&count)
	if c < 2 {
		t.Errorf("expected handler called >= 2 times, got %d", c)
	}
}

func TestReconciler_Run_ExitsOnContextCancellation(t *testing.T) {
	t.Parallel()
	r := NewReconciler(time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not exit after cancel")
	}
}

func TestReconciler_ReconcileAll_InvokesHandlersPerKind(t *testing.T) {
	t.Parallel()
	r := NewReconciler(time.Hour)

	var wgCalled, qmCalled bool
	r.RegisterHandler(KindWorkerGraph, func(ctx context.Context, cr *CustomResource) error {
		wgCalled = true
		return nil
	})
	r.RegisterHandler(KindQueueMonitor, func(ctx context.Context, cr *CustomResource) error {
		qmCalled = true
		return nil
	})

	r.Apply(&CustomResource{Kind: KindWorkerGraph, Name: "wg-1", Spec: &WorkerGraphSpec{}})
	r.Apply(&CustomResource{Kind: KindQueueMonitor, Name: "qm-1", Spec: &QueueMonitorSpec{}})

	r.reconcileAll(context.Background())

	if !wgCalled {
		t.Error("WorkerGraph handler not called")
	}
	if !qmCalled {
		t.Error("QueueMonitor handler not called")
	}
}

func TestReconciler_HandlerError_DoesNotBlockOthers(t *testing.T) {
	t.Parallel()
	r := NewReconciler(time.Hour)

	var secondCalled bool
	r.RegisterHandler(KindWorkerGraph, func(ctx context.Context, cr *CustomResource) error {
		return errors.New("handler error")
	})
	r.RegisterHandler(KindQueueMonitor, func(ctx context.Context, cr *CustomResource) error {
		secondCalled = true
		return nil
	})

	r.Apply(&CustomResource{Kind: KindWorkerGraph, Name: "wg-err", Spec: &WorkerGraphSpec{}})
	r.Apply(&CustomResource{Kind: KindQueueMonitor, Name: "qm-ok", Spec: &QueueMonitorSpec{}})

	r.reconcileAll(context.Background())

	if !secondCalled {
		t.Error("second handler should still be called despite first handler error")
	}

	// Error status on failed resource
	cr, _ := r.Get(KindWorkerGraph, "default", "wg-err")
	if cr.Status.Phase != "Error" {
		t.Errorf("expected Error phase, got %q", cr.Status.Phase)
	}
}

func TestDefaultQueueMonitorHandler_ValidSpec(t *testing.T) {
	t.Parallel()
	handler := DefaultQueueMonitorHandler()
	cr := &CustomResource{
		Kind: KindQueueMonitor,
		Name: "qm-valid",
		Spec: &QueueMonitorSpec{
			Thresholds: MonitorThresholds{MaxBacklog: 1000},
			AlertPolicy: "sev2",
		},
	}
	if err := handler(context.Background(), cr); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestDefaultQueueMonitorHandler_InvalidSpec(t *testing.T) {
	t.Parallel()
	handler := DefaultQueueMonitorHandler()
	cr := &CustomResource{
		Kind: KindQueueMonitor,
		Name: "qm-bad",
		Spec: "not a QueueMonitorSpec",
	}
	if err := handler(context.Background(), cr); err == nil {
		t.Error("expected error for invalid spec type")
	}
}

func TestDefaultPlaybookPolicyHandler_ValidSpec(t *testing.T) {
	t.Parallel()
	handler := DefaultPlaybookPolicyHandler()
	cr := &CustomResource{
		Kind: KindPlaybookPolicy,
		Name: "pp-valid",
		Spec: &PlaybookPolicySpec{
			PlaybookRef:  "pause-queue",
			ApprovalMode: "auto_approve",
		},
	}
	if err := handler(context.Background(), cr); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestDefaultPlaybookPolicyHandler_InvalidSpec(t *testing.T) {
	t.Parallel()
	handler := DefaultPlaybookPolicyHandler()
	cr := &CustomResource{
		Kind: KindPlaybookPolicy,
		Name: "pp-bad",
		Spec: "not a spec",
	}
	if err := handler(context.Background(), cr); err == nil {
		t.Error("expected error for invalid spec type")
	}
}

func TestRegisterHandler_ReplacesExisting(t *testing.T) {
	t.Parallel()
	r := NewReconciler(time.Hour)

	var firstCalled, secondCalled bool
	r.RegisterHandler(KindWorkerGraph, func(ctx context.Context, cr *CustomResource) error {
		firstCalled = true
		return nil
	})
	r.RegisterHandler(KindWorkerGraph, func(ctx context.Context, cr *CustomResource) error {
		secondCalled = true
		return nil
	})

	r.Apply(&CustomResource{Kind: KindWorkerGraph, Name: "wg-replace", Spec: &WorkerGraphSpec{}})
	r.reconcileAll(context.Background())

	if firstCalled {
		t.Error("first handler should have been replaced")
	}
	if !secondCalled {
		t.Error("second handler should have been called")
	}
}

func TestApply_DuplicateName_Updates(t *testing.T) {
	t.Parallel()
	r := NewReconciler(time.Hour)

	r.Apply(&CustomResource{Kind: KindWorkerGraph, Name: "wg-dup", Spec: &WorkerGraphSpec{WorkspaceID: "ws-1"}})
	r.Apply(&CustomResource{Kind: KindWorkerGraph, Name: "wg-dup", Spec: &WorkerGraphSpec{WorkspaceID: "ws-2"}})

	resources := r.List(KindWorkerGraph)
	if len(resources) != 1 {
		t.Errorf("expected 1 resource, got %d", len(resources))
	}
	spec := resources[0].Spec.(*WorkerGraphSpec)
	if spec.WorkspaceID != "ws-2" {
		t.Errorf("expected updated workspace ws-2, got %q", spec.WorkspaceID)
	}
}

func TestList_EmptyForUnregisteredKind(t *testing.T) {
	t.Parallel()
	r := NewReconciler(time.Hour)
	result := r.List(CRDKind("NonExistent"))
	if result != nil && len(result) != 0 {
		t.Errorf("expected empty/nil for unregistered kind, got %d", len(result))
	}
}

func TestDefaultWorkerGraphHandler_UnknownAdapterType(t *testing.T) {
	t.Parallel()
	handler := DefaultWorkerGraphHandler()
	cr := &CustomResource{
		Kind: KindWorkerGraph,
		Name: "wg-bad-type",
		Spec: &WorkerGraphSpec{
			Adapters: []AdapterSpec{{Name: "custom", Type: "unknown_type"}},
		},
	}
	if err := handler(context.Background(), cr); err == nil {
		t.Error("expected error for unknown adapter type")
	}
}

func TestNewReconciler_DefaultInterval(t *testing.T) {
	t.Parallel()
	r := NewReconciler(0)
	if r.interval != 30*time.Second {
		t.Errorf("expected 30s default, got %v", r.interval)
	}
}
