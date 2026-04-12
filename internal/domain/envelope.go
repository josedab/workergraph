package domain

import "time"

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

type SourceInfo struct {
	Technology     Technology `json:"technology"`
	AdapterVersion string     `json:"adapter_version"`
	Cluster        string     `json:"cluster"`
}

type NormalizedData struct {
	QueueID       string `json:"queue_id"`
	JobID         string `json:"job_id"`
	WorkerID      string `json:"worker_id"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason"`
}
