// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestRequestApproval_CreatesPendingWorkflow(t *testing.T) {
	t.Parallel()
	gates := []ApprovalWebhook{
		{Name: "security", Type: "slack", Timeout: 5 * time.Minute},
		{Name: "ops", Type: "webhook", Timeout: 10 * time.Minute},
	}
	wf := NewApprovalWorkflow(gates)
	approval := wf.RequestApproval("plan-1")

	if approval.PlanID != "plan-1" {
		t.Errorf("expected plan-1, got %s", approval.PlanID)
	}
	if approval.Status != "pending" {
		t.Errorf("expected pending, got %s", approval.Status)
	}
	if len(approval.Gates) != 2 {
		t.Fatalf("expected 2 gates, got %d", len(approval.Gates))
	}
	for _, g := range approval.Gates {
		if g.Status != "pending" {
			t.Errorf("gate %s should be pending, got %s", g.Name, g.Status)
		}
	}
}

func TestRequestApproval_Idempotent(t *testing.T) {
	t.Parallel()
	gates := []ApprovalWebhook{
		{Name: "gate1", Type: "slack"},
	}
	wf := NewApprovalWorkflow(gates)
	a1 := wf.RequestApproval("plan-1")
	a2 := wf.RequestApproval("plan-1")

	// Second call overwrites, both should be valid
	if a1.PlanID != a2.PlanID {
		t.Error("idempotent calls should produce same plan ID")
	}
	if a2.Status != "pending" {
		t.Errorf("expected pending, got %s", a2.Status)
	}
}

func TestApproveGate_SingleGateDoesNotComplete(t *testing.T) {
	t.Parallel()
	gates := []ApprovalWebhook{
		{Name: "gate-a", Type: "slack"},
		{Name: "gate-b", Type: "webhook"},
	}
	wf := NewApprovalWorkflow(gates)
	wf.RequestApproval("plan-1")

	err := wf.ApproveGate("plan-1", "gate-a", "alice")
	if err != nil {
		t.Fatalf("approve gate: %v", err)
	}

	if wf.IsFullyApproved("plan-1") {
		t.Error("workflow should not be approved with only one gate")
	}

	status, ok := wf.GetWorkflowStatus("plan-1")
	if !ok {
		t.Fatal("expected to find workflow")
	}
	if status.Status != "pending" {
		t.Errorf("expected pending, got %s", status.Status)
	}
}

func TestApproveGate_AllGatesApproved(t *testing.T) {
	t.Parallel()
	gates := []ApprovalWebhook{
		{Name: "gate-a", Type: "slack"},
		{Name: "gate-b", Type: "webhook"},
	}
	wf := NewApprovalWorkflow(gates)
	wf.RequestApproval("plan-1")

	wf.ApproveGate("plan-1", "gate-a", "alice")
	wf.ApproveGate("plan-1", "gate-b", "bob")

	if !wf.IsFullyApproved("plan-1") {
		t.Error("workflow should be fully approved")
	}

	status, _ := wf.GetWorkflowStatus("plan-1")
	if status.Status != "approved" {
		t.Errorf("expected approved, got %s", status.Status)
	}
	if status.CompletedAt.IsZero() {
		t.Error("expected CompletedAt to be set")
	}
}

func TestRejectGate_SingleRejectionRejectsWorkflow(t *testing.T) {
	t.Parallel()
	gates := []ApprovalWebhook{
		{Name: "gate-a", Type: "slack"},
		{Name: "gate-b", Type: "webhook"},
	}
	wf := NewApprovalWorkflow(gates)
	wf.RequestApproval("plan-1")

	err := wf.RejectGate("plan-1", "gate-a", "too risky")
	if err != nil {
		t.Fatalf("reject gate: %v", err)
	}

	status, _ := wf.GetWorkflowStatus("plan-1")
	if status.Status != "rejected" {
		t.Errorf("expected rejected, got %s", status.Status)
	}
	if wf.IsFullyApproved("plan-1") {
		t.Error("rejected workflow should not be fully approved")
	}
}

func TestIsFullyApproved_FalseUntilAllDone(t *testing.T) {
	t.Parallel()
	gates := []ApprovalWebhook{
		{Name: "g1", Type: "slack"},
		{Name: "g2", Type: "webhook"},
		{Name: "g3", Type: "slack"},
	}
	wf := NewApprovalWorkflow(gates)
	wf.RequestApproval("plan-x")

	if wf.IsFullyApproved("plan-x") {
		t.Error("should not be approved before any gate")
	}

	wf.ApproveGate("plan-x", "g1", "alice")
	if wf.IsFullyApproved("plan-x") {
		t.Error("should not be approved after 1 of 3 gates")
	}

	wf.ApproveGate("plan-x", "g2", "bob")
	if wf.IsFullyApproved("plan-x") {
		t.Error("should not be approved after 2 of 3 gates")
	}

	wf.ApproveGate("plan-x", "g3", "charlie")
	if !wf.IsFullyApproved("plan-x") {
		t.Error("should be approved after all 3 gates")
	}
}

func TestIsFullyApproved_UnknownPlan(t *testing.T) {
	t.Parallel()
	wf := NewApprovalWorkflow(nil)
	if wf.IsFullyApproved("nonexistent") {
		t.Error("unknown plan should not be fully approved")
	}
}

// Executor tests

func TestKubernetesExecutor_DryRun(t *testing.T) {
	t.Parallel()
	exec := NewKubernetesExecutor(KubernetesConfig{APIServer: "https://k8s", Namespace: "prod"})

	action := Action{Type: "scale_deployment", Target: "my-deploy", Parameters: map[string]interface{}{"replicas": 5}}
	result, err := exec.Execute(context.Background(), action, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.DryRun {
		t.Error("expected dry-run flag")
	}
	if !result.Success {
		t.Error("expected success")
	}
	if !strings.Contains(result.Message, "dry-run") {
		t.Errorf("expected dry-run in message, got %q", result.Message)
	}
}

func TestKubernetesExecutor_ValidatesReplicas(t *testing.T) {
	t.Parallel()
	exec := NewKubernetesExecutor(KubernetesConfig{})

	action := Action{Type: "scale_deployment", Target: "deploy", Parameters: map[string]interface{}{}}
	_, err := exec.Execute(context.Background(), action, false)
	if err == nil {
		t.Fatal("expected error when replicas missing")
	}
	if !strings.Contains(err.Error(), "replicas") {
		t.Errorf("expected replicas error, got %v", err)
	}
}

func TestKubernetesExecutor_UnsupportedAction(t *testing.T) {
	t.Parallel()
	exec := NewKubernetesExecutor(KubernetesConfig{})

	action := Action{Type: "unknown_action", Target: "target"}
	_, err := exec.Execute(context.Background(), action, false)
	if err == nil {
		t.Fatal("expected error for unsupported action")
	}
}

func TestSidekiqExecutor_DryRun(t *testing.T) {
	t.Parallel()
	exec := NewSidekiqExecutor(SidekiqConfig{RedisAddr: "localhost:6379"})

	action := Action{Type: "pause_queue", Target: "default"}
	result, err := exec.Execute(context.Background(), action, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.DryRun || !result.Success {
		t.Error("expected dry-run success")
	}
}

func TestCeleryExecutor_DryRun(t *testing.T) {
	t.Parallel()
	exec := NewCeleryExecutor(CeleryConfig{BrokerURL: "redis://localhost"})

	action := Action{Type: "purge_queue", Target: "celery"}
	result, err := exec.Execute(context.Background(), action, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.DryRun || !result.Success {
		t.Error("expected dry-run success")
	}
}

func TestCeleryExecutor_RateLimitRequiresParam(t *testing.T) {
	t.Parallel()
	exec := NewCeleryExecutor(CeleryConfig{})

	action := Action{Type: "rate_limit", Target: "tasks.send_email", Parameters: map[string]interface{}{}}
	_, err := exec.Execute(context.Background(), action, false)
	if err == nil {
		t.Fatal("expected error when rate parameter missing")
	}
}

func TestBullMQExecutor_DryRun(t *testing.T) {
	t.Parallel()
	exec := NewBullMQExecutor(BullMQConfig{RedisAddr: "localhost:6379"})

	actions := []Action{
		{Type: "pause_queue", Target: "emails"},
		{Type: "resume_queue", Target: "emails"},
		{Type: "drain_queue", Target: "emails"},
		{Type: "clean_jobs", Target: "emails"},
		{Type: "retry_failed", Target: "emails"},
	}
	for _, a := range actions {
		result, err := exec.Execute(context.Background(), a, true)
		if err != nil {
			t.Fatalf("action %s: unexpected error: %v", a.Type, err)
		}
		if !result.DryRun || !result.Success {
			t.Errorf("action %s: expected dry-run success", a.Type)
		}
	}
}

func TestKubernetesExecutor_Rollback(t *testing.T) {
	t.Parallel()
	exec := NewKubernetesExecutor(KubernetesConfig{Namespace: "default"})

	t.Run("scale_deployment with previous_replicas", func(t *testing.T) {
		action := Action{
			Type:       "scale_deployment",
			Target:     "my-deploy",
			Parameters: map[string]interface{}{"previous_replicas": 3},
		}
		result, err := exec.Rollback(context.Background(), action)
		if err != nil {
			t.Fatalf("rollback: %v", err)
		}
		if !result.Success {
			t.Error("expected success")
		}
	})

	t.Run("unsupported action rollback", func(t *testing.T) {
		action := Action{Type: "restart_pods", Target: "deploy"}
		result, err := exec.Rollback(context.Background(), action)
		if err != nil {
			t.Fatalf("rollback: %v", err)
		}
		if !result.Success {
			t.Error("unsupported rollback should still succeed with message")
		}
		if !strings.Contains(result.Message, "not supported") {
			t.Errorf("expected 'not supported' message, got %q", result.Message)
		}
	})
}

func TestSidekiqExecutor_Rollback(t *testing.T) {
	t.Parallel()
	exec := NewSidekiqExecutor(SidekiqConfig{})

	action := Action{Type: "pause_queue", Target: "default"}
	result, err := exec.Rollback(context.Background(), action)
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if !result.Success {
		t.Error("expected success")
	}
	if !strings.Contains(result.Message, "rollback") {
		t.Errorf("expected rollback in message, got %q", result.Message)
	}
}

func TestCeleryExecutor_Rollback(t *testing.T) {
	t.Parallel()
	exec := NewCeleryExecutor(CeleryConfig{})

	action := Action{Type: "revoke_task", Target: "task-123"}
	result, err := exec.Rollback(context.Background(), action)
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if !result.Success {
		t.Error("expected success")
	}
}

func TestBullMQExecutor_Rollback(t *testing.T) {
	t.Parallel()
	exec := NewBullMQExecutor(BullMQConfig{})

	t.Run("pause_queue", func(t *testing.T) {
		action := Action{Type: "pause_queue", Target: "emails"}
		result, _ := exec.Rollback(context.Background(), action)
		if !strings.Contains(result.Message, "resume") {
			t.Errorf("pause rollback should resume, got %q", result.Message)
		}
	})

	t.Run("resume_queue", func(t *testing.T) {
		action := Action{Type: "resume_queue", Target: "emails"}
		result, _ := exec.Rollback(context.Background(), action)
		if !strings.Contains(result.Message, "pause") {
			t.Errorf("resume rollback should pause, got %q", result.Message)
		}
	})

	t.Run("unsupported", func(t *testing.T) {
		action := Action{Type: "clean_jobs", Target: "emails"}
		result, _ := exec.Rollback(context.Background(), action)
		if !strings.Contains(result.Message, "not available") {
			t.Errorf("expected 'not available', got %q", result.Message)
		}
	})
}

func TestExecutorTechnology(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		exec Executor
		want domain.Technology
	}{
		{"kubernetes", NewKubernetesExecutor(KubernetesConfig{}), domain.TechnologyKubernetesJob},
		{"sidekiq", NewSidekiqExecutor(SidekiqConfig{}), domain.TechnologySidekiq},
		{"celery", NewCeleryExecutor(CeleryConfig{}), domain.TechnologyCelery},
		{"bullmq", NewBullMQExecutor(BullMQConfig{}), domain.TechnologyBullMQ},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.exec.Technology(); got != tt.want {
				t.Errorf("expected %s, got %s", tt.want, got)
			}
		})
	}
}
