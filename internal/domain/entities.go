package domain

import "time"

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
}

type Finding struct {
	Summary      string   `json:"summary"`
	Confidence   float64  `json:"confidence"`
	EvidenceRefs []string `json:"evidence_refs"`
}

type Policy struct {
	ID           string                 `json:"id"`
	WorkspaceID  string                 `json:"workspace_id"`
	ActionType   string                 `json:"action_type"`
	Scope        string                 `json:"scope"`
	ApprovalMode ApprovalMode           `json:"approval_mode"`
	Conditions   map[string]interface{} `json:"conditions"`
	MaxBatchSize int                    `json:"max_batch_size"`
}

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

type RemediationStep struct {
	Step           int                    `json:"step"`
	Action         string                 `json:"action"`
	Target         string                 `json:"target"`
	ExpectedEffect string                 `json:"expected_effect"`
	Parameters     map[string]interface{} `json:"parameters"`
}

type Deployment struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Service     string    `json:"service"`
	SHA         string    `json:"sha"`
	Environment string    `json:"environment"`
	DeployedAt  time.Time `json:"deployed_at"`
	Confidence  float64   `json:"confidence"`
}

type Owner struct {
	ID                string `json:"id"`
	WorkspaceID       string `json:"workspace_id"`
	TeamName          string `json:"team_name"`
	SlackChannel      string `json:"slack_channel"`
	ServiceCatalogRef string `json:"service_catalog_ref"`
	RunbookURL        string `json:"runbook_url"`
}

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
