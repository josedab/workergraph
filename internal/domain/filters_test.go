// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain_test

import (
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestQueueFilters_ZeroValue(t *testing.T) {
	t.Parallel()
	var f domain.QueueFilters
	if f.Limit != 0 {
		t.Error("expected Limit to default to 0")
	}
	if f.WorkspaceID != "" {
		t.Error("expected WorkspaceID to default to empty")
	}
}

func TestJobFilters_ZeroValue(t *testing.T) {
	t.Parallel()
	var f domain.JobFilters
	if f.QueueID != "" {
		t.Error("expected QueueID to default to empty")
	}
}

func TestWorkerFilters_ZeroValue(t *testing.T) {
	t.Parallel()
	var f domain.WorkerFilters
	if f.PoolID != "" {
		t.Error("expected PoolID to default to empty")
	}
}

func TestIncidentFilters_ZeroValue(t *testing.T) {
	t.Parallel()
	var f domain.IncidentFilters
	if f.Status != "" {
		t.Error("expected Status to default to empty")
	}
}

func TestSortField_FieldAssignment(t *testing.T) {
	t.Parallel()
	sf := domain.SortField{Field: "name", Direction: "asc"}
	if sf.Field != "name" {
		t.Error("expected Field to be 'name'")
	}
	if sf.Direction != "asc" {
		t.Error("expected Direction to be 'asc'")
	}
}

func TestGraphQuery_ZeroValue(t *testing.T) {
	t.Parallel()
	var gq domain.GraphQuery
	if gq.Entity != "" {
		t.Error("expected Entity to default to empty")
	}
	if gq.Filters != nil {
		t.Error("expected Filters to default to nil")
	}
}
