// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package store defines the storage interfaces for persisting WorkerGraph entities.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// ErrNotFound is returned when a requested entity does not exist in the store.
var ErrNotFound = errors.New("store: not found")

// ErrEmptyID is returned when an entity operation is attempted with an empty ID.
var ErrEmptyID = errors.New("store: entity ID must not be empty")

// QueueStore provides persistence operations for Queue entities.
type QueueStore interface {
	UpsertQueue(context.Context, domain.Queue) error
	ListQueues(context.Context, domain.QueueFilters) ([]domain.Queue, error)
	GetQueue(context.Context, string) (domain.Queue, error)
}

// JobStore provides persistence operations for Job entities.
type JobStore interface {
	UpsertJob(context.Context, domain.Job) error
	ListJobs(context.Context, domain.JobFilters) ([]domain.Job, error)
	GetJob(context.Context, string) (domain.Job, error)
}

// AttemptStore provides persistence operations for job execution Attempt entities.
type AttemptStore interface {
	UpsertAttempt(context.Context, domain.Attempt) error
	ListAttempts(context.Context, domain.JobFilters) ([]domain.Attempt, error)
	GetAttempt(context.Context, string) (domain.Attempt, error)
}

// WorkerStore provides persistence operations for Worker entities.
type WorkerStore interface {
	UpsertWorker(context.Context, domain.Worker) error
	ListWorkers(context.Context, domain.WorkerFilters) ([]domain.Worker, error)
	ListWorkersByPoolIDs(ctx context.Context, poolIDs []string, technology domain.Technology) ([]domain.Worker, error)
	GetWorker(context.Context, string) (domain.Worker, error)
}

// WorkerPoolStore provides persistence operations for WorkerPool entities.
type WorkerPoolStore interface {
	UpsertWorkerPool(context.Context, domain.WorkerPool) error
	ListWorkerPools(context.Context) ([]domain.WorkerPool, error)
	GetWorkerPool(context.Context, string) (domain.WorkerPool, error)
}

// IncidentStore provides persistence operations for Incident entities.
type IncidentStore interface {
	UpsertIncident(context.Context, domain.Incident) error
	ListIncidents(context.Context, domain.IncidentFilters) ([]domain.Incident, error)
	GetIncident(context.Context, string) (domain.Incident, error)
}

// PolicyStore provides persistence operations for remediation Policy entities.
type PolicyStore interface {
	UpsertPolicy(context.Context, domain.Policy) error
	ListPolicies(context.Context) ([]domain.Policy, error)
}

// RemediationStore provides persistence operations for RemediationPlan entities.
type RemediationStore interface {
	UpsertRemediationPlan(context.Context, domain.RemediationPlan) error
	GetRemediationPlan(context.Context, string) (domain.RemediationPlan, error)
	ListRemediationPlans(context.Context) ([]domain.RemediationPlan, error)
}

// ResolutionStateRecord is an opaque, versioned snapshot of an autonomous
// remediation resolution loop's per-incident state, keyed by incident ID.
// Payload is an owner-defined encoding (the internal/remediation package
// uses JSON); this package only persists and retrieves it, so it has no
// compile-time dependency on internal/remediation.
type ResolutionStateRecord struct {
	IncidentID string
	Payload    []byte
	UpdatedAt  time.Time
}

// ResolutionStateStore persists autonomous resolution loop state so
// in-flight incidents (their phase, retry count, plan ID, etc.) survive a
// process restart instead of restarting from scratch.
type ResolutionStateStore interface {
	UpsertResolutionState(context.Context, ResolutionStateRecord) error
	ListResolutionStates(context.Context) ([]ResolutionStateRecord, error)
	DeleteResolutionState(ctx context.Context, incidentID string) error
}

// DeploymentStore provides persistence operations for Deployment entities.
type DeploymentStore interface {
	UpsertDeployment(context.Context, domain.Deployment) error
	ListDeployments(context.Context) ([]domain.Deployment, error)
}

// OwnerStore provides persistence operations for Owner entities.
type OwnerStore interface {
	UpsertOwner(context.Context, domain.Owner) error
	ListOwners(context.Context) ([]domain.Owner, error)
	GetOwner(context.Context, string) (domain.Owner, error)
}

// AuditStore provides append-only persistence for AuditEntry records.
type AuditStore interface {
	AppendAuditEntry(context.Context, domain.AuditEntry) error
	ListAuditEntries(context.Context) ([]domain.AuditEntry, error)
	ListAuditEntriesFiltered(ctx context.Context, targetType, targetID string, limit int) ([]domain.AuditEntry, error)
}

// MaintenanceWindowStore provides persistence for MaintenanceWindow entities.
type MaintenanceWindowStore interface {
	UpsertMaintenanceWindow(context.Context, domain.MaintenanceWindow) error
	GetMaintenanceWindow(context.Context, string) (domain.MaintenanceWindow, error)
	ListMaintenanceWindows(context.Context) ([]domain.MaintenanceWindow, error)
	DeleteMaintenanceWindow(context.Context, string) error
	ListActiveWindows(ctx context.Context, now time.Time) ([]domain.MaintenanceWindow, error)
}

// GraphStore provides graph-oriented query capabilities across the entity model.
type GraphStore interface {
	QueryGraph(context.Context, domain.GraphQuery) (domain.GraphResponse, error)
}

// SLOStore provides persistence operations for SLO entities.
type SLOStore interface {
	UpsertSLO(context.Context, domain.SLO) error
	GetSLO(context.Context, string) (domain.SLO, error)
	ListSLOs(context.Context) ([]domain.SLO, error)
	DeleteSLO(context.Context, string) error
}

// EnvelopeStore provides time-series envelope persistence for event replay and analytics.
type EnvelopeStore interface {
	AppendEnvelope(ctx context.Context, env domain.Envelope) error
	AppendEnvelopes(ctx context.Context, envs []domain.Envelope) error
}
