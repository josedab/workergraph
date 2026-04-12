package domain

type QueueStatus string

const (
	QueueStatusHealthy  QueueStatus = "healthy"
	QueueStatusDegraded QueueStatus = "degraded"
	QueueStatusStalled  QueueStatus = "stalled"
	QueueStatusUnknown  QueueStatus = "unknown"
)

type JobStatus string

const (
	JobStatusPending            JobStatus = "pending"
	JobStatusScheduled          JobStatus = "scheduled"
	JobStatusRunning            JobStatus = "running"
	JobStatusBlocked            JobStatus = "blocked"
	JobStatusRetrying           JobStatus = "retrying"
	JobStatusSucceeded          JobStatus = "succeeded"
	JobStatusFailed             JobStatus = "failed"
	JobStatusDeadLettered       JobStatus = "dead_lettered"
	JobStatusCancelled          JobStatus = "cancelled"
	JobStatusUnknownSourceState JobStatus = "unknown_source_state"
)

type AttemptStatus string

const (
	AttemptStatusRunning   AttemptStatus = "running"
	AttemptStatusSucceeded AttemptStatus = "succeeded"
	AttemptStatusFailed    AttemptStatus = "failed"
	AttemptStatusRetrying  AttemptStatus = "retrying"
)

type WorkerStatus string

const (
	WorkerStatusIdle     WorkerStatus = "idle"
	WorkerStatusBusy     WorkerStatus = "busy"
	WorkerStatusDraining WorkerStatus = "draining"
	WorkerStatusOffline  WorkerStatus = "offline"
	WorkerStatusUnknown  WorkerStatus = "unknown"
)

type WorkerPoolStatus string

const (
	WorkerPoolStatusHealthy  WorkerPoolStatus = "healthy"
	WorkerPoolStatusDegraded WorkerPoolStatus = "degraded"
	WorkerPoolStatusScaling  WorkerPoolStatus = "scaling"
	WorkerPoolStatusOffline  WorkerPoolStatus = "offline"
)

type IncidentType string

const (
	IncidentTypeBacklogGrowth     IncidentType = "backlog_growth"
	IncidentTypeRetryStorm        IncidentType = "retry_storm"
	IncidentTypeStalledQueue      IncidentType = "stalled_queue"
	IncidentTypeHeartbeatGap      IncidentType = "heartbeat_gap"
	IncidentTypeDeadLetterSurge   IncidentType = "dead_letter_surge"
	IncidentTypeDeployCorrelation IncidentType = "deploy_correlation"
	IncidentTypeDependencyFailure IncidentType = "dependency_failure"
)

type IncidentSeverity string

const (
	IncidentSeveritySEV1 IncidentSeverity = "sev1"
	IncidentSeveritySEV2 IncidentSeverity = "sev2"
	IncidentSeveritySEV3 IncidentSeverity = "sev3"
	IncidentSeveritySEV4 IncidentSeverity = "sev4"
	IncidentSeveritySEV5 IncidentSeverity = "sev5"
)

type IncidentStatus string

const (
	IncidentStatusActive        IncidentStatus = "active"
	IncidentStatusInvestigating IncidentStatus = "investigating"
	IncidentStatusMitigating    IncidentStatus = "mitigating"
	IncidentStatusResolved      IncidentStatus = "resolved"
)

type RiskLevel string

const (
	RiskLevelLow      RiskLevel = "low"
	RiskLevelMedium   RiskLevel = "medium"
	RiskLevelHigh     RiskLevel = "high"
	RiskLevelCritical RiskLevel = "critical"
)

type ApprovalMode string

const (
	ApprovalModeAutoApprove     ApprovalMode = "auto_approve"
	ApprovalModeRequireOperator ApprovalMode = "require_operator"
	ApprovalModeRequireOwner    ApprovalMode = "require_owner"
	ApprovalModeRequireAdmin    ApprovalMode = "require_admin"
)

type Role string

const (
	RoleViewer         Role = "viewer"
	RoleOperator       Role = "operator"
	RoleApprover       Role = "approver"
	RoleAdmin          Role = "admin"
	RoleAdapterManager Role = "adapter_manager"
)

type Technology string

const (
	TechnologySidekiq       Technology = "sidekiq"
	TechnologyCelery        Technology = "celery"
	TechnologyBullMQ        Technology = "bullmq"
	TechnologyTemporal      Technology = "temporal"
	TechnologySQS           Technology = "sqs"
	TechnologyKafka         Technology = "kafka"
	TechnologyKubernetesJob Technology = "kubernetes_job"
	TechnologyGeneric       Technology = "generic"
)
