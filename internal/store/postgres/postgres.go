package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	_ "github.com/lib/pq"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

var errNotImplemented = errors.New("not implemented")

type Store struct {
	db *sql.DB
}

var (
	_ storepkg.QueueStore       = (*Store)(nil)
	_ storepkg.JobStore         = (*Store)(nil)
	_ storepkg.AttemptStore     = (*Store)(nil)
	_ storepkg.WorkerStore      = (*Store)(nil)
	_ storepkg.WorkerPoolStore  = (*Store)(nil)
	_ storepkg.IncidentStore    = (*Store)(nil)
	_ storepkg.PolicyStore      = (*Store)(nil)
	_ storepkg.RemediationStore = (*Store)(nil)
	_ storepkg.DeploymentStore  = (*Store)(nil)
	_ storepkg.OwnerStore       = (*Store)(nil)
	_ storepkg.AuditStore       = (*Store)(nil)
	_ storepkg.GraphStore       = (*Store)(nil)
)

func NewStore(connString string) (*Store, error) {
	db, err := sql.Open("postgres", connString)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	return &Store{db: db}, nil
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Queues() storepkg.QueueStore             { return s }
func (s *Store) Jobs() storepkg.JobStore                 { return s }
func (s *Store) Attempts() storepkg.AttemptStore         { return s }
func (s *Store) Workers() storepkg.WorkerStore           { return s }
func (s *Store) WorkerPools() storepkg.WorkerPoolStore   { return s }
func (s *Store) Incidents() storepkg.IncidentStore       { return s }
func (s *Store) Policies() storepkg.PolicyStore          { return s }
func (s *Store) Remediations() storepkg.RemediationStore { return s }
func (s *Store) Deployments() storepkg.DeploymentStore   { return s }
func (s *Store) Owners() storepkg.OwnerStore             { return s }
func (s *Store) Audit() storepkg.AuditStore              { return s }
func (s *Store) Graph() storepkg.GraphStore              { return s }

func (s *Store) Migrate(context.Context) error { return errNotImplemented }

func (s *Store) UpsertQueue(_ context.Context, queue domain.Queue) error {
	if queue.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListQueues(context.Context, domain.QueueFilters) ([]domain.Queue, error) {
	return nil, errNotImplemented
}
func (s *Store) GetQueue(context.Context, string) (domain.Queue, error) {
	return domain.Queue{}, errNotImplemented
}

func (s *Store) UpsertJob(_ context.Context, job domain.Job) error {
	if job.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListJobs(context.Context, domain.JobFilters) ([]domain.Job, error) {
	return nil, errNotImplemented
}
func (s *Store) GetJob(context.Context, string) (domain.Job, error) {
	return domain.Job{}, errNotImplemented
}

func (s *Store) UpsertAttempt(_ context.Context, attempt domain.Attempt) error {
	if attempt.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListAttempts(context.Context, domain.JobFilters) ([]domain.Attempt, error) {
	return nil, errNotImplemented
}
func (s *Store) GetAttempt(context.Context, string) (domain.Attempt, error) {
	return domain.Attempt{}, errNotImplemented
}

func (s *Store) UpsertWorker(_ context.Context, worker domain.Worker) error {
	if worker.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListWorkers(context.Context, domain.WorkerFilters) ([]domain.Worker, error) {
	return nil, errNotImplemented
}
func (s *Store) ListWorkersByPoolIDs(_ context.Context, _ []string, _ domain.Technology) ([]domain.Worker, error) {
	return nil, errNotImplemented
}
func (s *Store) GetWorker(context.Context, string) (domain.Worker, error) {
	return domain.Worker{}, errNotImplemented
}

func (s *Store) UpsertWorkerPool(_ context.Context, pool domain.WorkerPool) error {
	if pool.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListWorkerPools(context.Context) ([]domain.WorkerPool, error) {
	return nil, errNotImplemented
}
func (s *Store) GetWorkerPool(context.Context, string) (domain.WorkerPool, error) {
	return domain.WorkerPool{}, errNotImplemented
}

func (s *Store) UpsertIncident(_ context.Context, incident domain.Incident) error {
	if incident.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListIncidents(context.Context, domain.IncidentFilters) ([]domain.Incident, error) {
	return nil, errNotImplemented
}
func (s *Store) GetIncident(context.Context, string) (domain.Incident, error) {
	return domain.Incident{}, errNotImplemented
}

func (s *Store) UpsertPolicy(_ context.Context, policy domain.Policy) error {
	if policy.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListPolicies(context.Context) ([]domain.Policy, error) {
	return nil, errNotImplemented
}

func (s *Store) UpsertRemediationPlan(_ context.Context, plan domain.RemediationPlan) error {
	if plan.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListRemediationPlans(context.Context) ([]domain.RemediationPlan, error) {
	return nil, errNotImplemented
}

func (s *Store) UpsertDeployment(_ context.Context, deployment domain.Deployment) error {
	if deployment.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListDeployments(context.Context) ([]domain.Deployment, error) {
	return nil, errNotImplemented
}

func (s *Store) UpsertOwner(_ context.Context, owner domain.Owner) error {
	if owner.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListOwners(context.Context) ([]domain.Owner, error) {
	return nil, errNotImplemented
}
func (s *Store) GetOwner(context.Context, string) (domain.Owner, error) {
	return domain.Owner{}, errNotImplemented
}

func (s *Store) AppendAuditEntry(_ context.Context, entry domain.AuditEntry) error {
	if entry.ID == "" {
		return storepkg.ErrEmptyID
	}
	return errNotImplemented
}
func (s *Store) ListAuditEntries(context.Context) ([]domain.AuditEntry, error) {
	return nil, errNotImplemented
}

func (s *Store) QueryGraph(context.Context, domain.GraphQuery) (domain.GraphResponse, error) {
	return domain.GraphResponse{}, errNotImplemented
}
