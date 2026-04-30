// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package audit provides validation and helper functions for AuditEntry records.
package audit

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// ValidActions enumerates the recognised audit action verbs.
var ValidActions = []string{
	"remediation.created",
	"remediation.approved",
	"remediation.rejected",
	"remediation.executed",
	"policy.created",
	"policy.updated",
	"policy.deleted",
}

// Validate checks that an AuditEntry contains all required fields and that the
// action string is one of the recognised verbs.
func Validate(entry domain.AuditEntry) error {
	var errs []string
	if entry.ID == "" {
		errs = append(errs, "id is required")
	}
	if entry.Action == "" {
		errs = append(errs, "action is required")
	} else if !isValidAction(entry.Action) {
		errs = append(errs, fmt.Sprintf("unknown action %q", entry.Action))
	}
	if entry.Actor == "" {
		errs = append(errs, "actor is required")
	}
	if entry.TargetType == "" {
		errs = append(errs, "target_type is required")
	}
	if entry.TargetID == "" {
		errs = append(errs, "target_id is required")
	}
	if len(errs) > 0 {
		return fmt.Errorf("audit validation: %s", strings.Join(errs, "; "))
	}
	return nil
}

// NewEntry constructs an AuditEntry with the current timestamp. The caller must
// supply at least id, action, actor, targetType, and targetID.
func NewEntry(id, action, actor, targetType, targetID string, detail map[string]interface{}) domain.AuditEntry {
	return domain.AuditEntry{
		ID:         id,
		Action:     action,
		Actor:      actor,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
		CreatedAt:  time.Now().UTC(),
	}
}

func isValidAction(action string) bool {
	for _, a := range ValidActions {
		if a == action {
			return true
		}
	}
	return false
}

// FilterByAction returns entries matching the given action.
func FilterByAction(entries []domain.AuditEntry, action string) []domain.AuditEntry {
	var result []domain.AuditEntry
	for _, e := range entries {
		if e.Action == action {
			result = append(result, e)
		}
	}
	return result
}

// FilterByActor returns entries performed by the given actor.
func FilterByActor(entries []domain.AuditEntry, actor string) []domain.AuditEntry {
	var result []domain.AuditEntry
	for _, e := range entries {
		if e.Actor == actor {
			result = append(result, e)
		}
	}
	return result
}

// ErrInvalidEntry is returned when an AuditEntry fails validation.
var ErrInvalidEntry = errors.New("invalid audit entry")
