// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package domain defines the core entity types and value objects used throughout WorkerGraph.
package domain

import "time"

// Queue represents a background job queue tracked by WorkerGraph. It contains
// metadata, health signals (risk score, retry rate, backlog depth), ownership,
// and source-system metadata ingested through adapters.
type Queue struct {
	ID              string                 `json:"id"`
	WorkspaceID     string                 `json:"workspace_id"`
	Name            string                 `json:"name"`
	Technology      Technology             `json:"technology"`
	Environment     string                 `json:"environment"`
	Status          QueueStatus            `json:"status"`
	RiskScore       float64                `json:"risk_score"`
	BacklogDepth    int                    `json:"backlog_depth"`
	RetryRate       float64                `json:"retry_rate"`
	DrainETASeconds int                    `json:"drain_eta_seconds"`
	OwnerID         string                 `json:"owner_id"`
	PolicyIDs       []string               `json:"policy_ids"`
	SourceMetadata  map[string]interface{} `json:"source_metadata"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
}

// Job represents a unit of work submitted to a queue. It tracks lifecycle
// status, correlation context, and payload classification for audit purposes.
type Job struct {
	ID                    string    `json:"id"`
	WorkspaceID           string    `json:"workspace_id"`
	QueueID               string    `json:"queue_id"`
	JobType               string    `json:"job_type"`
	Status                JobStatus `json:"status"`
	CorrelationID         string    `json:"correlation_id"`
	PayloadClassification string    `json:"payload_classification"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// Attempt represents a single execution attempt of a Job by a Worker. Each job
// may have multiple attempts due to retries or transient failures.
type Attempt struct {
	ID            string        `json:"id"`
	WorkspaceID   string        `json:"workspace_id"`
	JobID         string        `json:"job_id"`
	WorkerID      string        `json:"worker_id"`
	Number        int           `json:"number"`
	Status        AttemptStatus `json:"status"`
	StartedAt     time.Time     `json:"started_at"`
	EndedAt       time.Time     `json:"ended_at"`
	FailureReason string        `json:"failure_reason"`
	Dependency    string        `json:"dependency"`
}

// Worker represents an individual worker process that executes jobs. It
// belongs to a WorkerPool and reports occupancy and heartbeat signals.
type Worker struct {
	ID              string       `json:"id"`
	WorkspaceID     string       `json:"workspace_id"`
	PoolID          string       `json:"pool_id"`
	Technology      Technology   `json:"technology"`
	Host            string       `json:"host"`
	Region          string       `json:"region"`
	Status          WorkerStatus `json:"status"`
	Occupancy       float64      `json:"occupancy"`
	LastHeartbeatAt time.Time    `json:"last_heartbeat_at"`
}

// WorkerPool represents a logical group of workers that share the same
// technology, service identity, and scaling configuration.
type WorkerPool struct {
	ID              string           `json:"id"`
	WorkspaceID     string           `json:"workspace_id"`
	Service         string           `json:"service"`
	Technology      Technology       `json:"technology"`
	Environment     string           `json:"environment"`
	Region          string           `json:"region"`
	DesiredCapacity int              `json:"desired_capacity"`
	ActualCapacity  int              `json:"actual_capacity"`
	Status          WorkerPoolStatus `json:"status"`
}

// Dependency represents an external service or resource that queues and workers
// depend on, such as a database or third-party API. It tracks health and latency.
type Dependency struct {
	ID           string  `json:"id"`
	WorkspaceID  string  `json:"workspace_id"`
	Name         string  `json:"name"`
	DepType      string  `json:"dep_type"`
	Owner        string  `json:"owner"`
	HealthStatus string  `json:"health_status"`
	ErrorRate    float64 `json:"error_rate"`
	P95LatencyMs float64 `json:"p95_latency_ms"`
}

// Incident represents a detected operational issue such as a retry storm,
// backlog growth, or stalled queue. It aggregates findings and tracks severity.
type Incident struct {
	ID          string           `json:"id"`
	WorkspaceID string           `json:"workspace_id"`
	IncType     IncidentType     `json:"inc_type"`
	Severity    IncidentSeverity `json:"severity"`
	Status      IncidentStatus   `json:"status"`
	QueueIDs    []string         `json:"queue_ids"`
	FirstSeenAt time.Time        `json:"first_seen_at"`
	ResolvedAt  time.Time        `json:"resolved_at"`
	Findings    []Finding        `json:"findings"`
	Fingerprint string           `json:"fingerprint,omitempty"`
	ClusterID   string           `json:"cluster_id,omitempty"`
}

// IncidentCluster groups related incidents by fingerprint within a time window.
type IncidentCluster struct {
	ID          string           `json:"id"`
	Fingerprint string           `json:"fingerprint"`
	RootCause   string           `json:"root_cause"`
	Severity    IncidentSeverity `json:"severity"`
	Status      IncidentStatus   `json:"status"`
	IncidentIDs []string         `json:"incident_ids"`
	Count       int              `json:"count"`
	FirstSeenAt time.Time        `json:"first_seen_at"`
	LastSeenAt  time.Time        `json:"last_seen_at"`
}

// SuppressionRule tracks operator feedback for fingerprint-based suppression.
type SuppressionRule struct {
	ID          string    `json:"id"`
	Fingerprint string    `json:"fingerprint"`
	Action      string    `json:"action"`
	CreatedBy   string    `json:"created_by"`
	ExpiresAt   time.Time `json:"expires_at,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// Finding represents a single piece of evidence within an Incident, including
// a human-readable summary, a confidence score, and references to raw evidence.
type Finding struct {
	Summary      string   `json:"summary"`
	Confidence   float64  `json:"confidence"`
	EvidenceRefs []string `json:"evidence_refs"`
}

// Policy defines a governance rule that controls how remediation actions are
// approved and executed for a given scope (e.g., queue-level pause policies).
type Policy struct {
	ID           string                 `json:"id"`
	WorkspaceID  string                 `json:"workspace_id"`
	ActionType   string                 `json:"action_type"`
	Scope        string                 `json:"scope"`
	ApprovalMode ApprovalMode           `json:"approval_mode"`
	Conditions   map[string]interface{} `json:"conditions"`
	MaxBatchSize int                    `json:"max_batch_size"`
}

// RemediationPlan represents a structured plan of corrective actions for an
// incident, including ordered steps, rollback instructions, and approval gates.
type RemediationPlan struct {
	ID                string            `json:"id"`
	WorkspaceID       string            `json:"workspace_id"`
	IncidentID        string            `json:"incident_id"`
	RiskLevel         RiskLevel         `json:"risk_level"`
	Status            string            `json:"status"`
	Summary           string            `json:"summary"`
	RequiredApprovals []string          `json:"required_approvals"`
	Steps             []RemediationStep `json:"steps"`
	Rollback          []string          `json:"rollback"`
	Evidence          []string          `json:"evidence"`
	CreatedBy         string            `json:"created_by"`
	CreatedAt         time.Time         `json:"created_at"`
}

// RemediationStep represents a single ordered action within a RemediationPlan,
// including the action type, target entity, and expected outcome.
type RemediationStep struct {
	Step           int                    `json:"step"`
	Action         string                 `json:"action"`
	Target         string                 `json:"target"`
	ExpectedEffect string                 `json:"expected_effect"`
	Parameters     map[string]interface{} `json:"parameters"`
}

// Deployment represents a recorded service deployment, used for correlating
// incidents with recent deploys and tracking deployment confidence.
type Deployment struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Service     string    `json:"service"`
	SHA         string    `json:"sha"`
	Environment string    `json:"environment"`
	DeployedAt  time.Time `json:"deployed_at"`
	Confidence  float64   `json:"confidence"`
	Source      string    `json:"source,omitempty"`
	Status      string    `json:"status,omitempty"`
	Actor       string    `json:"actor,omitempty"`
	Description string    `json:"description,omitempty"`
}

// Owner represents a team or individual responsible for a set of queues.
// It provides contact information and links to runbooks and service catalogs.
type Owner struct {
	ID                string `json:"id"`
	WorkspaceID       string `json:"workspace_id"`
	TeamName          string `json:"team_name"`
	SlackChannel      string `json:"slack_channel"`
	ServiceCatalogRef string `json:"service_catalog_ref"`
	RunbookURL        string `json:"runbook_url"`
}

// MaintenanceWindow defines a scheduled maintenance period during which
// alerts and incident creation are suppressed for specified queues.
type MaintenanceWindow struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspace_id"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	StartTime      time.Time `json:"start_time"`
	EndTime        time.Time `json:"end_time"`
	QueueIDs       []string  `json:"queue_ids"`
	Environments   []string  `json:"environments"`
	Recurrence     string    `json:"recurrence"`
	SuppressAlerts bool      `json:"suppress_alerts"`
	ScaleDownPct   int       `json:"scale_down_pct"`
	CreatedBy      string    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// IsActive returns true if the maintenance window is currently active.
func (mw MaintenanceWindow) IsActive(now time.Time) bool {
	return !now.Before(mw.StartTime) && now.Before(mw.EndTime)
}

// CoversQueue returns true if the window applies to the given queue and environment.
func (mw MaintenanceWindow) CoversQueue(queueID, environment string) bool {
	queueMatch := len(mw.QueueIDs) == 0
	for _, id := range mw.QueueIDs {
		if id == queueID {
			queueMatch = true
			break
		}
	}
	envMatch := len(mw.Environments) == 0
	for _, env := range mw.Environments {
		if env == environment {
			envMatch = true
			break
		}
	}
	return queueMatch && envMatch
}

// AuditEntry records an action taken within WorkerGraph, such as creating or
// approving a remediation plan, for compliance and operational traceability.
type AuditEntry struct {
	ID          string                 `json:"id"`
	WorkspaceID string                 `json:"workspace_id"`
	Action      string                 `json:"action"`
	Actor       string                 `json:"actor"`
	TargetType  string                 `json:"target_type"`
	TargetID    string                 `json:"target_id"`
	Detail      map[string]interface{} `json:"detail"`
	CreatedAt   time.Time              `json:"created_at"`
}
