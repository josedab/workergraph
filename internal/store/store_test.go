// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package store

import (
	"testing"
)

// Compile-time interface checks ensure the store interfaces are well-defined.
var (
	_ QueueStore             = (QueueStore)(nil)
	_ JobStore               = (JobStore)(nil)
	_ AttemptStore           = (AttemptStore)(nil)
	_ WorkerStore            = (WorkerStore)(nil)
	_ WorkerPoolStore        = (WorkerPoolStore)(nil)
	_ IncidentStore          = (IncidentStore)(nil)
	_ PolicyStore            = (PolicyStore)(nil)
	_ RemediationStore       = (RemediationStore)(nil)
	_ DeploymentStore        = (DeploymentStore)(nil)
	_ OwnerStore             = (OwnerStore)(nil)
	_ AuditStore             = (AuditStore)(nil)
	_ MaintenanceWindowStore = (MaintenanceWindowStore)(nil)
	_ GraphStore             = (GraphStore)(nil)
	_ SLOStore               = (SLOStore)(nil)
)

func TestErrNotFound_IsNotNil(t *testing.T) {
	t.Parallel()
	if ErrNotFound == nil {
		t.Error("expected ErrNotFound to be non-nil")
	}
	if ErrNotFound.Error() != "store: not found" {
		t.Errorf("unexpected error message: %q", ErrNotFound.Error())
	}
}

func TestErrEmptyID_IsNotNil(t *testing.T) {
	t.Parallel()
	if ErrEmptyID == nil {
		t.Error("expected ErrEmptyID to be non-nil")
	}
	if ErrEmptyID.Error() != "store: entity ID must not be empty" {
		t.Errorf("unexpected error message: %q", ErrEmptyID.Error())
	}
}
