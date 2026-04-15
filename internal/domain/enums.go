package domain

type QueueStatus string

const (
	QueueStatusHealthy  QueueStatus = "healthy"
	QueueStatusDegraded QueueStatus = "degraded"
	QueueStatusStalled  QueueStatus = "stalled"
	QueueStatusUnknown  QueueStatus = "unknown"
)

func (s QueueStatus) Valid() bool {
	switch s {
	case QueueStatusHealthy, QueueStatusDegraded, QueueStatusStalled, QueueStatusUnknown, "":
		return true
	}
	return false
}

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

func (s JobStatus) Valid() bool {
	switch s {
	case JobStatusPending, JobStatusScheduled, JobStatusRunning, JobStatusBlocked,
		JobStatusRetrying, JobStatusSucceeded, JobStatusFailed, JobStatusDeadLettered,
		JobStatusCancelled, JobStatusUnknownSourceState, "":
		return true
	}
	return false
}

type AttemptStatus string

const (
	AttemptStatusRunning   AttemptStatus = "running"
	AttemptStatusSucceeded AttemptStatus = "succeeded"
	AttemptStatusFailed    AttemptStatus = "failed"
	AttemptStatusRetrying  AttemptStatus = "retrying"
)

func (s AttemptStatus) Valid() bool {
	switch s {
	case AttemptStatusRunning, AttemptStatusSucceeded, AttemptStatusFailed, AttemptStatusRetrying, "":
		return true
	}
	return false
}

type WorkerStatus string

const (
	WorkerStatusIdle     WorkerStatus = "idle"
	WorkerStatusBusy     WorkerStatus = "busy"
	WorkerStatusDraining WorkerStatus = "draining"
	WorkerStatusOffline  WorkerStatus = "offline"
	WorkerStatusUnknown  WorkerStatus = "unknown"
)

func (s WorkerStatus) Valid() bool {
	switch s {
	case WorkerStatusIdle, WorkerStatusBusy, WorkerStatusDraining, WorkerStatusOffline, WorkerStatusUnknown, "":
		return true
	}
	return false
}

type WorkerPoolStatus string

const (
	WorkerPoolStatusHealthy  WorkerPoolStatus = "healthy"
	WorkerPoolStatusDegraded WorkerPoolStatus = "degraded"
	WorkerPoolStatusScaling  WorkerPoolStatus = "scaling"
	WorkerPoolStatusOffline  WorkerPoolStatus = "offline"
)

func (s WorkerPoolStatus) Valid() bool {
	switch s {
	case WorkerPoolStatusHealthy, WorkerPoolStatusDegraded, WorkerPoolStatusScaling, WorkerPoolStatusOffline, "":
		return true
	}
	return false
}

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

func (t IncidentType) Valid() bool {
	switch t {
	case IncidentTypeBacklogGrowth, IncidentTypeRetryStorm, IncidentTypeStalledQueue,
		IncidentTypeHeartbeatGap, IncidentTypeDeadLetterSurge, IncidentTypeDeployCorrelation,
		IncidentTypeDependencyFailure, "":
		return true
	}
	return false
}

type IncidentSeverity string

const (
	IncidentSeveritySEV1 IncidentSeverity = "sev1"
	IncidentSeveritySEV2 IncidentSeverity = "sev2"
	IncidentSeveritySEV3 IncidentSeverity = "sev3"
	IncidentSeveritySEV4 IncidentSeverity = "sev4"
	IncidentSeveritySEV5 IncidentSeverity = "sev5"
)

func (s IncidentSeverity) Valid() bool {
	switch s {
	case IncidentSeveritySEV1, IncidentSeveritySEV2, IncidentSeveritySEV3,
		IncidentSeveritySEV4, IncidentSeveritySEV5, "":
		return true
	}
	return false
}

type IncidentStatus string

const (
	IncidentStatusActive        IncidentStatus = "active"
	IncidentStatusInvestigating IncidentStatus = "investigating"
	IncidentStatusMitigating    IncidentStatus = "mitigating"
	IncidentStatusResolved      IncidentStatus = "resolved"
)

func (s IncidentStatus) Valid() bool {
	switch s {
	case IncidentStatusActive, IncidentStatusInvestigating, IncidentStatusMitigating,
		IncidentStatusResolved, "":
		return true
	}
	return false
}

type RiskLevel string

const (
	RiskLevelLow      RiskLevel = "low"
	RiskLevelMedium   RiskLevel = "medium"
	RiskLevelHigh     RiskLevel = "high"
	RiskLevelCritical RiskLevel = "critical"
)

func (r RiskLevel) Valid() bool {
	switch r {
	case RiskLevelLow, RiskLevelMedium, RiskLevelHigh, RiskLevelCritical, "":
		return true
	}
	return false
}

type ApprovalMode string

const (
	ApprovalModeAutoApprove     ApprovalMode = "auto_approve"
	ApprovalModeRequireOperator ApprovalMode = "require_operator"
	ApprovalModeRequireOwner    ApprovalMode = "require_owner"
	ApprovalModeRequireAdmin    ApprovalMode = "require_admin"
)

func (a ApprovalMode) Valid() bool {
	switch a {
	case ApprovalModeAutoApprove, ApprovalModeRequireOperator, ApprovalModeRequireOwner,
		ApprovalModeRequireAdmin, "":
		return true
	}
	return false
}

type Role string

const (
	RoleViewer         Role = "viewer"
	RoleOperator       Role = "operator"
	RoleApprover       Role = "approver"
	RoleAdmin          Role = "admin"
	RoleAdapterManager Role = "adapter_manager"
)

func (r Role) Valid() bool {
	switch r {
	case RoleViewer, RoleOperator, RoleApprover, RoleAdmin, RoleAdapterManager, "":
		return true
	}
	return false
}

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

func (t Technology) Valid() bool {
	switch t {
	case TechnologySidekiq, TechnologyCelery, TechnologyBullMQ, TechnologyTemporal,
		TechnologySQS, TechnologyKafka, TechnologyKubernetesJob, TechnologyGeneric, "":
		return true
	}
	return false
}
