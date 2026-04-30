// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain_test

import (
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestEnvelope_ZeroValue(t *testing.T) {
	t.Parallel()
	var e domain.Envelope
	if e.EventID != "" {
		t.Error("expected EventID to default to empty")
	}
	if !e.OccurredAt.IsZero() {
		t.Error("expected OccurredAt to be zero time")
	}
	if e.SourceMetadata != nil {
		t.Error("expected SourceMetadata to default to nil")
	}
}

func TestEnvelope_FieldAssignment(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	e := domain.Envelope{
		EventID:     "evt-123",
		WorkspaceID: "ws-1",
		EntityType:  "queue",
		EntityID:    "q-1",
		EventType:   "snapshot",
		OccurredAt:  now,
		Source: domain.SourceInfo{
			Technology:     domain.TechnologySidekiq,
			AdapterVersion: "1.0",
			Cluster:        "prod",
		},
		Normalized: domain.NormalizedData{
			QueueID: "q-1",
			Status:  "healthy",
		},
	}
	if e.Source.Technology != domain.TechnologySidekiq {
		t.Error("expected Technology to be sidekiq")
	}
	if e.Normalized.QueueID != "q-1" {
		t.Error("expected Normalized.QueueID to be q-1")
	}
}

func TestSourceInfo_ZeroValue(t *testing.T) {
	t.Parallel()
	var s domain.SourceInfo
	if s.Technology != "" {
		t.Error("expected Technology to default to empty")
	}
}

func TestNormalizedData_ZeroValue(t *testing.T) {
	t.Parallel()
	var n domain.NormalizedData
	if n.QueueID != "" {
		t.Error("expected QueueID to default to empty")
	}
}
