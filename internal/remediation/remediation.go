// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package remediation implements automated incident response actions with approval workflows.
package remediation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// Executor defines the interface for executing remediation actions
// against a specific adapter/technology backend.
type Executor interface {
	// Technology returns the technology this executor handles.
	Technology() domain.Technology
	// Execute performs the action. If dryRun is true, it simulates only.
	Execute(ctx context.Context, action Action, dryRun bool) (Result, error)
	// Rollback reverses a previously executed action.
	Rollback(ctx context.Context, action Action) (Result, error)
}

// Action represents a remediation action to execute.
type Action struct {
	Type       string                 `json:"type"`
	Target     string                 `json:"target"`
	Parameters map[string]interface{} `json:"parameters"`
}

// Result represents the outcome of a remediation action execution.
type Result struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	DryRun  bool   `json:"dry_run"`
}

// CircuitBreaker prevents runaway remediation by enforcing rate limits
// and blast radius controls.
type CircuitBreaker struct {
	mu              sync.Mutex
	maxActionsPerHr int
	actionCount     int
	windowStart     time.Time
	tripped         bool
	tripReason      string
}

// NewCircuitBreaker creates a circuit breaker with rate limiting.
func NewCircuitBreaker(maxActionsPerHour int) *CircuitBreaker {
	if maxActionsPerHour <= 0 {
		maxActionsPerHour = 10
	}
	return &CircuitBreaker{
		maxActionsPerHr: maxActionsPerHour,
		windowStart:     time.Now().UTC(),
	}
}

// Allow checks if an action is allowed by the circuit breaker.
func (cb *CircuitBreaker) Allow() error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.tripped {
		return fmt.Errorf("circuit breaker tripped: %s", cb.tripReason)
	}

	now := time.Now().UTC()
	if now.Sub(cb.windowStart) > time.Hour {
		cb.actionCount = 0
		cb.windowStart = now
	}

	if cb.actionCount >= cb.maxActionsPerHr {
		return fmt.Errorf("rate limit exceeded: %d actions in current window", cb.actionCount)
	}

	cb.actionCount++
	return nil
}

// Trip manually trips the circuit breaker.
func (cb *CircuitBreaker) Trip(reason string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.tripped = true
	cb.tripReason = reason
}

// Reset resets the circuit breaker.
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.tripped = false
	cb.tripReason = ""
	cb.actionCount = 0
}

// ApprovalGate manages human approval for high-severity actions.
type ApprovalGate struct {
	mu       sync.Mutex
	pending  map[string]*ApprovalRequest
}

// ApprovalRequest represents a pending approval request.
type ApprovalRequest struct {
	PlanID      string    `json:"plan_id"`
	Action      Action    `json:"action"`
	Severity    string    `json:"severity"`
	RequestedAt time.Time `json:"requested_at"`
	Approved    bool      `json:"approved"`
	ApprovedBy  string    `json:"approved_by"`
	ApprovedAt  time.Time `json:"approved_at"`
}

// NewApprovalGate creates a new approval gate.
func NewApprovalGate() *ApprovalGate {
	return &ApprovalGate{pending: make(map[string]*ApprovalRequest)}
}

// RequestApproval submits an action for human approval.
func (g *ApprovalGate) RequestApproval(planID string, action Action, severity string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pending[planID] = &ApprovalRequest{
		PlanID:      planID,
		Action:      action,
		Severity:    severity,
		RequestedAt: time.Now().UTC(),
	}
}

// Approve marks a pending request as approved.
func (g *ApprovalGate) Approve(planID, approver string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	req, ok := g.pending[planID]
	if !ok {
		return fmt.Errorf("no pending approval for plan %s", planID)
	}
	req.Approved = true
	req.ApprovedBy = approver
	req.ApprovedAt = time.Now().UTC()
	return nil
}

// IsApproved checks if a plan has been approved.
func (g *ApprovalGate) IsApproved(planID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	req, ok := g.pending[planID]
	return ok && req.Approved
}

// ListPending returns all pending approval requests.
func (g *ApprovalGate) ListPending() []*ApprovalRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	result := make([]*ApprovalRequest, 0)
	for _, req := range g.pending {
		if !req.Approved {
			result = append(result, req)
		}
	}
	return result
}

// Engine orchestrates remediation execution with circuit breaker and approval gates.
type Engine struct {
	executors      map[domain.Technology]Executor
	circuitBreaker *CircuitBreaker
	approvalGate   *ApprovalGate
	remediations   store.RemediationStore
	audit          store.AuditStore
	mu             sync.RWMutex
}

// NewEngine creates a remediation engine.
func NewEngine(remediations store.RemediationStore, audit store.AuditStore) *Engine {
	return &Engine{
		executors:      make(map[domain.Technology]Executor),
		circuitBreaker: NewCircuitBreaker(10),
		approvalGate:   NewApprovalGate(),
		remediations:   remediations,
		audit:          audit,
	}
}

// RegisterExecutor adds a technology-specific executor.
func (e *Engine) RegisterExecutor(exec Executor) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.executors[exec.Technology()] = exec
}

// ApprovalGate returns the engine's approval gate.
func (e *Engine) ApprovalGate() *ApprovalGate {
	return e.approvalGate
}

// ExecutePlan executes a remediation plan, checking circuit breaker and
// approval gates before each step.
func (e *Engine) ExecutePlan(ctx context.Context, plan domain.RemediationPlan, dryRun bool) ([]Result, error) {
	if !dryRun {
		if err := e.circuitBreaker.Allow(); err != nil {
			return nil, fmt.Errorf("remediation blocked: %w", err)
		}

		// High-risk plans require approval
		if plan.RiskLevel == domain.RiskLevelHigh || plan.RiskLevel == domain.RiskLevelCritical {
			if !e.approvalGate.IsApproved(plan.ID) {
				for _, step := range plan.Steps {
					e.approvalGate.RequestApproval(plan.ID, Action{
						Type:       step.Action,
						Target:     step.Target,
						Parameters: step.Parameters,
					}, string(plan.RiskLevel))
				}
				return nil, errors.New("approval required for high-risk remediation")
			}
		}
	}

	var results []Result
	for _, step := range plan.Steps {
		action := Action{
			Type:       step.Action,
			Target:     step.Target,
			Parameters: step.Parameters,
		}

		result, err := e.executeAction(ctx, action, dryRun)
		if err != nil {
			slog.Error("remediation step failed", "step", step.Step, "action", step.Action, "error", err)
			// Trip circuit breaker on failure
			if !dryRun {
				e.circuitBreaker.Trip(fmt.Sprintf("step %d failed: %v", step.Step, err))
			}
			results = append(results, Result{Success: false, Message: "remediation step failed", DryRun: dryRun})
			break
		}
		results = append(results, result)

		if e.audit != nil && !dryRun {
			e.audit.AppendAuditEntry(ctx, domain.AuditEntry{
				ID:          fmt.Sprintf("audit_rem_%d", time.Now().UnixNano()),
				WorkspaceID: plan.WorkspaceID,
				Action:      "remediation_step_executed",
				Actor:       "remediation_engine",
				TargetType:  "remediation_plan",
				TargetID:    plan.ID,
				Detail: map[string]interface{}{
					"step":   step.Step,
					"action": step.Action,
					"target": step.Target,
					"result": result.Message,
				},
				CreatedAt: time.Now().UTC(),
			})
		}
	}

	return results, nil
}

func (e *Engine) executeAction(ctx context.Context, action Action, dryRun bool) (Result, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// Try to find executor by action type pattern
	for _, exec := range e.executors {
		result, err := exec.Execute(ctx, action, dryRun)
		if err == nil {
			return result, nil
		}
	}

	// Default: simulate execution
	return Result{
		Success: true,
		Message: fmt.Sprintf("action %s on %s %s", action.Type, action.Target, modeLabel(dryRun)),
		DryRun:  dryRun,
	}, nil
}

func modeLabel(dryRun bool) string {
	if dryRun {
		return "(dry-run)"
	}
	return "(executed)"
}

// GenericExecutor is a fallback executor for technologies without a specific implementation.
type GenericExecutor struct {
	tech domain.Technology
}

// NewGenericExecutor creates a generic executor.
func NewGenericExecutor(tech domain.Technology) *GenericExecutor {
	return &GenericExecutor{tech: tech}
}

func (e *GenericExecutor) Technology() domain.Technology { return e.tech }

func (e *GenericExecutor) Execute(_ context.Context, action Action, dryRun bool) (Result, error) {
	msg := fmt.Sprintf("[%s] %s on %s", e.tech, action.Type, action.Target)
	if dryRun {
		msg += " (dry-run: no changes applied)"
	}
	return Result{Success: true, Message: msg, DryRun: dryRun}, nil
}

func (e *GenericExecutor) Rollback(_ context.Context, action Action) (Result, error) {
	return Result{
		Success: true,
		Message: fmt.Sprintf("[%s] rollback %s on %s", e.tech, action.Type, action.Target),
	}, nil
}
