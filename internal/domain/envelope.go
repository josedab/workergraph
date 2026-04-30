// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain

import "time"

// Envelope wraps a normalized event from any adapter for unified processing.
type Envelope struct {
	EventID        string                 `json:"event_id"`
	WorkspaceID    string                 `json:"workspace_id"`
	Source         SourceInfo             `json:"source"`
	EntityType     string                 `json:"entity_type"`
	EntityID       string                 `json:"entity_id"`
	EventType      string                 `json:"event_type"`
	OccurredAt     time.Time              `json:"occurred_at"`
	Normalized     NormalizedData         `json:"normalized"`
	SourceMetadata map[string]interface{} `json:"source_metadata"`
}

// SourceInfo identifies the technology and adapter that produced an envelope.
type SourceInfo struct {
	Technology     Technology `json:"technology"`
	AdapterVersion string     `json:"adapter_version"`
	Cluster        string     `json:"cluster"`
}

// NormalizedData contains adapter-agnostic fields extracted from a raw event.
type NormalizedData struct {
	QueueID       string `json:"queue_id"`
	JobID         string `json:"job_id"`
	WorkerID      string `json:"worker_id"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason"`
}
