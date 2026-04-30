// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain_test

import (
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestSLO_ZeroValue(t *testing.T) {
	t.Parallel()
	var s domain.SLO
	if s.ID != "" {
		t.Error("expected ID to default to empty")
	}
	if s.Target != 0 {
		t.Error("expected Target to default to 0")
	}
}

func TestSLI_ZeroValue(t *testing.T) {
	t.Parallel()
	var sli domain.SLI
	if sli.Compliant {
		t.Error("expected Compliant to default to false")
	}
}

func TestErrorBudget_ZeroValue(t *testing.T) {
	t.Parallel()
	var eb domain.ErrorBudget
	if eb.BurnRate != 0 {
		t.Error("expected BurnRate to default to 0")
	}
}

func TestSLOStatus_Green(t *testing.T) {
	t.Parallel()
	status := domain.SLOStatus(0.8, 1.0)
	if status != "green" {
		t.Errorf("expected 'green', got %q", status)
	}
}

func TestSLOStatus_Yellow(t *testing.T) {
	t.Parallel()
	status := domain.SLOStatus(0.3, 1.0)
	if status != "yellow" {
		t.Errorf("expected 'yellow', got %q", status)
	}
}

func TestSLOStatus_Red(t *testing.T) {
	t.Parallel()
	status := domain.SLOStatus(0.1, 1.0)
	if status != "red" {
		t.Errorf("expected 'red', got %q", status)
	}
}

func TestSLOStatus_ZeroTotal(t *testing.T) {
	t.Parallel()
	status := domain.SLOStatus(0.5, 0)
	if status != "unknown" {
		t.Errorf("expected 'unknown' for zero total, got %q", status)
	}
}
