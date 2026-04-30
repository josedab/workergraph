// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package policy provides validation and helper functions for Policy entities.
package policy

import (
	"fmt"
	"strings"

	"github.com/workergraph/workergraph/internal/domain"
)

// Validate checks that a Policy contains all required fields and valid values.
func Validate(p domain.Policy) error {
	var errs []string
	if p.ID == "" {
		errs = append(errs, "id is required")
	}
	if p.ActionType == "" {
		errs = append(errs, "action_type is required")
	}
	if p.Scope == "" {
		errs = append(errs, "scope is required")
	}
	if !p.ApprovalMode.Valid() {
		errs = append(errs, fmt.Sprintf("invalid approval_mode %q", p.ApprovalMode))
	}
	if p.MaxBatchSize < 0 {
		errs = append(errs, "max_batch_size must be non-negative")
	}
	if len(errs) > 0 {
		return fmt.Errorf("policy validation: %s", strings.Join(errs, "; "))
	}
	return nil
}

// Matches returns true if the policy applies to the given action type and scope.
func Matches(p domain.Policy, actionType, scope string) bool {
	if p.ActionType != actionType {
		return false
	}
	if p.Scope == "*" {
		return true
	}
	return p.Scope == scope
}

// RequiresApproval returns true if the policy requires human approval.
func RequiresApproval(p domain.Policy) bool {
	return p.ApprovalMode != domain.ApprovalModeAutoApprove && p.ApprovalMode != ""
}

// FilterByActionType returns policies matching the given action type.
func FilterByActionType(policies []domain.Policy, actionType string) []domain.Policy {
	var result []domain.Policy
	for _, p := range policies {
		if p.ActionType == actionType {
			result = append(result, p)
		}
	}
	return result
}

// FindMatching returns the first policy matching the action type and scope.
func FindMatching(policies []domain.Policy, actionType, scope string) (domain.Policy, bool) {
	for _, p := range policies {
		if Matches(p, actionType, scope) {
			return p, true
		}
	}
	return domain.Policy{}, false
}
