// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain

// QueueStatus represents the operational health state of a queue.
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

// JobStatus represents the lifecycle state of a job within a queue.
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

// AttemptStatus represents the execution outcome of a single job attempt.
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

// WorkerStatus represents the current operational state of an individual worker process.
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

// WorkerPoolStatus represents the aggregate health of a pool of workers.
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

// IncidentType classifies the category of a detected operational issue.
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

// IncidentSeverity indicates the impact level of an incident, from sev1 (critical) to sev5 (informational).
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

// IncidentStatus tracks the investigation and resolution lifecycle of an incident.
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

// RiskLevel categorizes the overall risk associated with a queue or remediation action.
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

// ApprovalMode defines who must approve a remediation action before execution.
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

// Role defines the access level of a user within WorkerGraph.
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

// Level returns a numeric rank for the role, higher means more privileges.
func (r Role) Level() int {
	switch r {
	case RoleViewer:
		return 1
	case RoleOperator, RoleAdapterManager, RoleApprover:
		return 2
	case RoleAdmin:
		return 3
	default:
		return 0
	}
}

// Technology identifies the worker framework or queue technology being monitored.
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
