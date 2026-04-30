// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain_test

import (
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestQueueStatus_StringValues(t *testing.T) {
	t.Parallel()
	if string(domain.QueueStatusHealthy) != "healthy" {
		t.Error("QueueStatusHealthy should be 'healthy'")
	}
	if string(domain.QueueStatusDegraded) != "degraded" {
		t.Error("QueueStatusDegraded should be 'degraded'")
	}
}

func TestQueueStatus_Valid(t *testing.T) {
	t.Parallel()
	if !domain.QueueStatusHealthy.Valid() {
		t.Error("QueueStatusHealthy should be valid")
	}
	if domain.QueueStatus("invalid").Valid() {
		t.Error("'invalid' QueueStatus should not be valid")
	}
	if !domain.QueueStatus("").Valid() {
		t.Error("empty QueueStatus should be valid")
	}
}

func TestJobStatus_Valid(t *testing.T) {
	t.Parallel()
	if !domain.JobStatusPending.Valid() {
		t.Error("JobStatusPending should be valid")
	}
	if !domain.JobStatusFailed.Valid() {
		t.Error("JobStatusFailed should be valid")
	}
	if domain.JobStatus("bogus").Valid() {
		t.Error("'bogus' JobStatus should not be valid")
	}
}

func TestIncidentSeverity_Valid(t *testing.T) {
	t.Parallel()
	if !domain.IncidentSeveritySEV1.Valid() {
		t.Error("IncidentSeveritySEV1 should be valid")
	}
	if string(domain.IncidentSeveritySEV1) != "sev1" {
		t.Error("IncidentSeveritySEV1 should be 'sev1'")
	}
}

func TestRole_Level(t *testing.T) {
	t.Parallel()
	if domain.RoleViewer.Level() != 1 {
		t.Errorf("RoleViewer level should be 1, got %d", domain.RoleViewer.Level())
	}
	if domain.RoleAdmin.Level() != 3 {
		t.Errorf("RoleAdmin level should be 3, got %d", domain.RoleAdmin.Level())
	}
	if domain.Role("unknown").Level() != 0 {
		t.Errorf("unknown role level should be 0, got %d", domain.Role("unknown").Level())
	}
}

func TestTechnology_Valid(t *testing.T) {
	t.Parallel()
	if !domain.TechnologySidekiq.Valid() {
		t.Error("TechnologySidekiq should be valid")
	}
	if string(domain.TechnologySidekiq) != "sidekiq" {
		t.Error("TechnologySidekiq should be 'sidekiq'")
	}
	if domain.Technology("unknown_tech").Valid() {
		t.Error("'unknown_tech' Technology should not be valid")
	}
}

func TestRiskLevel_Valid(t *testing.T) {
	t.Parallel()
	if !domain.RiskLevelCritical.Valid() {
		t.Error("RiskLevelCritical should be valid")
	}
	if string(domain.RiskLevelCritical) != "critical" {
		t.Error("RiskLevelCritical should be 'critical'")
	}
}
