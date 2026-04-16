package store

import (
	"context"
	"errors"

	"github.com/workergraph/workergraph/internal/domain"
)

var ErrNotFound = errors.New("store: not found")
var ErrEmptyID = errors.New("store: entity ID must not be empty")

type QueueStore interface {
	UpsertQueue(context.Context, domain.Queue) error
	ListQueues(context.Context, domain.QueueFilters) ([]domain.Queue, error)
	GetQueue(context.Context, string) (domain.Queue, error)
}

type JobStore interface {
	UpsertJob(context.Context, domain.Job) error
	ListJobs(context.Context, domain.JobFilters) ([]domain.Job, error)
	GetJob(context.Context, string) (domain.Job, error)
}

type AttemptStore interface {
	UpsertAttempt(context.Context, domain.Attempt) error
	ListAttempts(context.Context, domain.JobFilters) ([]domain.Attempt, error)
	GetAttempt(context.Context, string) (domain.Attempt, error)
}

type WorkerStore interface {
	UpsertWorker(context.Context, domain.Worker) error
	ListWorkers(context.Context, domain.WorkerFilters) ([]domain.Worker, error)
	ListWorkersByPoolIDs(ctx context.Context, poolIDs []string, technology domain.Technology) ([]domain.Worker, error)
	GetWorker(context.Context, string) (domain.Worker, error)
}

type WorkerPoolStore interface {
	UpsertWorkerPool(context.Context, domain.WorkerPool) error
	ListWorkerPools(context.Context) ([]domain.WorkerPool, error)
	GetWorkerPool(context.Context, string) (domain.WorkerPool, error)
}

type IncidentStore interface {
	UpsertIncident(context.Context, domain.Incident) error
	ListIncidents(context.Context, domain.IncidentFilters) ([]domain.Incident, error)
	GetIncident(context.Context, string) (domain.Incident, error)
}

type PolicyStore interface {
	UpsertPolicy(context.Context, domain.Policy) error
	ListPolicies(context.Context) ([]domain.Policy, error)
}

type RemediationStore interface {
	UpsertRemediationPlan(context.Context, domain.RemediationPlan) error
	ListRemediationPlans(context.Context) ([]domain.RemediationPlan, error)
}

type DeploymentStore interface {
	UpsertDeployment(context.Context, domain.Deployment) error
	ListDeployments(context.Context) ([]domain.Deployment, error)
}

type OwnerStore interface {
	UpsertOwner(context.Context, domain.Owner) error
	ListOwners(context.Context) ([]domain.Owner, error)
	GetOwner(context.Context, string) (domain.Owner, error)
}

type AuditStore interface {
	AppendAuditEntry(context.Context, domain.AuditEntry) error
	ListAuditEntries(context.Context) ([]domain.AuditEntry, error)
}

type GraphStore interface {
	QueryGraph(context.Context, domain.GraphQuery) (domain.GraphResponse, error)
}
