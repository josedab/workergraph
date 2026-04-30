// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"fmt"
	"strings"
	"time"
)

// ApprovalWebhook defines an external approval gate (Slack or generic webhook).
type ApprovalWebhook struct {
	Name       string        `json:"name" yaml:"name"`
	Type       string        `json:"type" yaml:"type"` // "slack" or "webhook"
	URL        string        `json:"url" yaml:"url"`
	Channel    string        `json:"channel,omitempty" yaml:"channel,omitempty"`
	Timeout    time.Duration `json:"timeout" yaml:"timeout"`
	AutoReject bool          `json:"auto_reject_on_timeout" yaml:"auto_reject_on_timeout"`
}

// ApprovalWorkflow manages multi-gate approval workflows for remediations.
type ApprovalWorkflow struct {
	gates   []ApprovalWebhook
	pending map[string]*WorkflowApproval
}

// WorkflowApproval tracks a multi-gate approval process.
type WorkflowApproval struct {
	PlanID      string       `json:"plan_id"`
	Gates       []GateStatus `json:"gates"`
	RequestedAt time.Time    `json:"requested_at"`
	CompletedAt time.Time    `json:"completed_at,omitempty"`
	Status      string       `json:"status"` // "pending", "approved", "rejected", "timeout"
}

// GateStatus tracks approval status for a single gate.
type GateStatus struct {
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Status     string    `json:"status"` // "pending", "approved", "rejected"
	Approver   string    `json:"approver,omitempty"`
	ApprovedAt time.Time `json:"approved_at,omitempty"`
}

// NewApprovalWorkflow creates an approval workflow with the given gates.
func NewApprovalWorkflow(gates []ApprovalWebhook) *ApprovalWorkflow {
	return &ApprovalWorkflow{
		gates:   gates,
		pending: make(map[string]*WorkflowApproval),
	}
}

// RequestApproval initiates a multi-gate approval workflow for a plan.
func (aw *ApprovalWorkflow) RequestApproval(planID string) *WorkflowApproval {
	gates := make([]GateStatus, len(aw.gates))
	for i, g := range aw.gates {
		gates[i] = GateStatus{
			Name:   g.Name,
			Type:   g.Type,
			Status: "pending",
		}
	}

	approval := &WorkflowApproval{
		PlanID:      planID,
		Gates:       gates,
		RequestedAt: time.Now().UTC(),
		Status:      "pending",
	}
	aw.pending[planID] = approval
	return approval
}

// ApproveGate marks a specific gate as approved.
func (aw *ApprovalWorkflow) ApproveGate(planID, gateName, approver string) error {
	approval, ok := aw.pending[planID]
	if !ok {
		return fmt.Errorf("no pending workflow for plan %s", planID)
	}

	for i := range approval.Gates {
		if strings.EqualFold(approval.Gates[i].Name, gateName) {
			approval.Gates[i].Status = "approved"
			approval.Gates[i].Approver = approver
			approval.Gates[i].ApprovedAt = time.Now().UTC()
			break
		}
	}

	// Check if all gates approved
	allApproved := true
	for _, g := range approval.Gates {
		if g.Status != "approved" {
			allApproved = false
			break
		}
	}
	if allApproved {
		approval.Status = "approved"
		approval.CompletedAt = time.Now().UTC()
	}

	return nil
}

// RejectGate marks a gate as rejected, which rejects the entire workflow.
func (aw *ApprovalWorkflow) RejectGate(planID, gateName, reason string) error {
	approval, ok := aw.pending[planID]
	if !ok {
		return fmt.Errorf("no pending workflow for plan %s", planID)
	}

	for i := range approval.Gates {
		if strings.EqualFold(approval.Gates[i].Name, gateName) {
			approval.Gates[i].Status = "rejected"
			break
		}
	}
	approval.Status = "rejected"
	approval.CompletedAt = time.Now().UTC()
	return nil
}

// IsFullyApproved returns true if all gates have approved.
func (aw *ApprovalWorkflow) IsFullyApproved(planID string) bool {
	approval, ok := aw.pending[planID]
	if !ok {
		return false
	}
	return approval.Status == "approved"
}

// GetWorkflowStatus returns the current workflow status.
func (aw *ApprovalWorkflow) GetWorkflowStatus(planID string) (*WorkflowApproval, bool) {
	approval, ok := aw.pending[planID]
	return approval, ok
}
