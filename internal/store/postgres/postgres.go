package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/lib/pq"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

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

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("postgres: ping failed: %w", err)
	}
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

// Migrate creates all required tables and indexes.
func (s *Store) Migrate(ctx context.Context) error {
	for _, stmt := range migrationStatements {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("postgres: migration failed: %w", err)
		}
	}
	return nil
}

var migrationStatements = []string{
	`CREATE TABLE IF NOT EXISTS queues (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL DEFAULT '',
		technology TEXT NOT NULL DEFAULT 'generic',
		environment TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'unknown',
		risk_score DOUBLE PRECISION NOT NULL DEFAULT 0,
		backlog_depth INTEGER NOT NULL DEFAULT 0,
		retry_rate DOUBLE PRECISION NOT NULL DEFAULT 0,
		drain_eta_seconds INTEGER NOT NULL DEFAULT 0,
		owner_id TEXT NOT NULL DEFAULT '',
		policy_ids JSONB NOT NULL DEFAULT '[]',
		source_metadata JSONB NOT NULL DEFAULT '{}',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_queues_environment ON queues(environment)`,
	`CREATE INDEX IF NOT EXISTS idx_queues_status ON queues(status)`,
	`CREATE INDEX IF NOT EXISTS idx_queues_technology ON queues(technology)`,
	`CREATE INDEX IF NOT EXISTS idx_queues_owner_id ON queues(owner_id)`,
	`CREATE TABLE IF NOT EXISTS jobs (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		queue_id TEXT NOT NULL DEFAULT '',
		job_type TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'pending',
		correlation_id TEXT NOT NULL DEFAULT '',
		payload_classification TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_jobs_queue_id ON jobs(queue_id)`,
	`CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status)`,
	`CREATE INDEX IF NOT EXISTS idx_jobs_correlation_id ON jobs(correlation_id)`,
	`CREATE TABLE IF NOT EXISTS attempts (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		job_id TEXT NOT NULL DEFAULT '',
		worker_id TEXT NOT NULL DEFAULT '',
		number INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'running',
		started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		ended_at TIMESTAMPTZ,
		failure_reason TEXT NOT NULL DEFAULT '',
		dependency TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS idx_attempts_job_id ON attempts(job_id)`,
	`CREATE INDEX IF NOT EXISTS idx_attempts_worker_id ON attempts(worker_id)`,
	`CREATE TABLE IF NOT EXISTS workers (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		pool_id TEXT NOT NULL DEFAULT '',
		technology TEXT NOT NULL DEFAULT 'generic',
		host TEXT NOT NULL DEFAULT '',
		region TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'unknown',
		occupancy DOUBLE PRECISION NOT NULL DEFAULT 0,
		last_heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_workers_pool_id ON workers(pool_id)`,
	`CREATE INDEX IF NOT EXISTS idx_workers_status ON workers(status)`,
	`CREATE INDEX IF NOT EXISTS idx_workers_technology ON workers(technology)`,
	`CREATE TABLE IF NOT EXISTS worker_pools (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		service TEXT NOT NULL DEFAULT '',
		technology TEXT NOT NULL DEFAULT 'generic',
		environment TEXT NOT NULL DEFAULT '',
		region TEXT NOT NULL DEFAULT '',
		desired_capacity INTEGER NOT NULL DEFAULT 0,
		actual_capacity INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'healthy'
	)`,
	`CREATE TABLE IF NOT EXISTS incidents (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		inc_type TEXT NOT NULL DEFAULT '',
		severity TEXT NOT NULL DEFAULT 'sev5',
		status TEXT NOT NULL DEFAULT 'active',
		queue_ids JSONB NOT NULL DEFAULT '[]',
		first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		resolved_at TIMESTAMPTZ,
		findings JSONB NOT NULL DEFAULT '[]'
	)`,
	`CREATE INDEX IF NOT EXISTS idx_incidents_status ON incidents(status)`,
	`CREATE INDEX IF NOT EXISTS idx_incidents_severity ON incidents(severity)`,
	`CREATE TABLE IF NOT EXISTS policies (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		action_type TEXT NOT NULL DEFAULT '',
		scope TEXT NOT NULL DEFAULT '',
		approval_mode TEXT NOT NULL DEFAULT 'require_operator',
		conditions JSONB NOT NULL DEFAULT '{}',
		max_batch_size INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS remediation_plans (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		incident_id TEXT NOT NULL DEFAULT '',
		risk_level TEXT NOT NULL DEFAULT 'low',
		status TEXT NOT NULL DEFAULT '',
		summary TEXT NOT NULL DEFAULT '',
		required_approvals JSONB NOT NULL DEFAULT '[]',
		steps JSONB NOT NULL DEFAULT '[]',
		rollback JSONB NOT NULL DEFAULT '[]',
		evidence JSONB NOT NULL DEFAULT '[]',
		created_by TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_remediation_plans_incident_id ON remediation_plans(incident_id)`,
	`CREATE TABLE IF NOT EXISTS deployments (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		service TEXT NOT NULL DEFAULT '',
		sha TEXT NOT NULL DEFAULT '',
		environment TEXT NOT NULL DEFAULT '',
		deployed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		confidence DOUBLE PRECISION NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_deployments_service ON deployments(service)`,
	`CREATE TABLE IF NOT EXISTS owners (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		team_name TEXT NOT NULL DEFAULT '',
		slack_channel TEXT NOT NULL DEFAULT '',
		service_catalog_ref TEXT NOT NULL DEFAULT '',
		runbook_url TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS audit_entries (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		action TEXT NOT NULL DEFAULT '',
		actor TEXT NOT NULL DEFAULT '',
		target_type TEXT NOT NULL DEFAULT '',
		target_id TEXT NOT NULL DEFAULT '',
		detail JSONB NOT NULL DEFAULT '{}',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_entries_target ON audit_entries(target_type, target_id)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_entries_created_at ON audit_entries(created_at DESC)`,
}

// --- Queue Store ---

func (s *Store) UpsertQueue(ctx context.Context, queue domain.Queue) error {
	if queue.ID == "" {
		return storepkg.ErrEmptyID
	}
	policyIDs, _ := json.Marshal(queue.PolicyIDs)
	sourceMeta, _ := json.Marshal(queue.SourceMetadata)
	now := time.Now().UTC()
	if queue.CreatedAt.IsZero() {
		queue.CreatedAt = now
	}
	queue.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO queues (id, workspace_id, name, technology, environment, status, risk_score, backlog_depth, retry_rate, drain_eta_seconds, owner_id, policy_ids, source_metadata, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, name=EXCLUDED.name, technology=EXCLUDED.technology,
			environment=EXCLUDED.environment, status=EXCLUDED.status, risk_score=EXCLUDED.risk_score,
			backlog_depth=EXCLUDED.backlog_depth, retry_rate=EXCLUDED.retry_rate,
			drain_eta_seconds=EXCLUDED.drain_eta_seconds, owner_id=EXCLUDED.owner_id,
			policy_ids=EXCLUDED.policy_ids, source_metadata=EXCLUDED.source_metadata,
			updated_at=EXCLUDED.updated_at`,
		queue.ID, queue.WorkspaceID, queue.Name, string(queue.Technology), queue.Environment,
		string(queue.Status), queue.RiskScore, queue.BacklogDepth, queue.RetryRate,
		queue.DrainETASeconds, queue.OwnerID, policyIDs, sourceMeta,
		queue.CreatedAt, queue.UpdatedAt)
	return wrapErr(err)
}

func (s *Store) ListQueues(ctx context.Context, filters domain.QueueFilters) ([]domain.Queue, error) {
	query := `SELECT id, workspace_id, name, technology, environment, status, risk_score, backlog_depth, retry_rate, drain_eta_seconds, owner_id, policy_ids, source_metadata, created_at, updated_at FROM queues WHERE 1=1`
	args := make([]interface{}, 0)
	n := 0
	if filters.Environment != "" {
		n++
		query += fmt.Sprintf(" AND environment=$%d", n)
		args = append(args, filters.Environment)
	}
	if filters.Status != "" {
		n++
		query += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, string(filters.Status))
	}
	if filters.OwnerID != "" {
		n++
		query += fmt.Sprintf(" AND owner_id=$%d", n)
		args = append(args, filters.OwnerID)
	}
	if filters.Technology != "" {
		n++
		query += fmt.Sprintf(" AND technology=$%d", n)
		args = append(args, string(filters.Technology))
	}
	if filters.RiskLevel != "" {
		switch filters.RiskLevel {
		case domain.RiskLevelCritical:
			query += " AND risk_score >= 0.9"
		case domain.RiskLevelHigh:
			query += " AND risk_score >= 0.7 AND risk_score < 0.9"
		case domain.RiskLevelMedium:
			query += " AND risk_score >= 0.4 AND risk_score < 0.7"
		case domain.RiskLevelLow:
			query += " AND risk_score < 0.4"
		}
	}
	query += " ORDER BY id"
	if filters.Limit > 0 {
		n++
		query += fmt.Sprintf(" LIMIT $%d", n)
		args = append(args, filters.Limit)
	}
	if filters.Offset > 0 {
		n++
		query += fmt.Sprintf(" OFFSET $%d", n)
		args = append(args, filters.Offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Queue
	for rows.Next() {
		var q domain.Queue
		var tech, status string
		var policyIDs, sourceMeta []byte
		if err := rows.Scan(&q.ID, &q.WorkspaceID, &q.Name, &tech, &q.Environment, &status,
			&q.RiskScore, &q.BacklogDepth, &q.RetryRate, &q.DrainETASeconds, &q.OwnerID,
			&policyIDs, &sourceMeta, &q.CreatedAt, &q.UpdatedAt); err != nil {
			return nil, wrapErr(err)
		}
		q.Technology = domain.Technology(tech)
		q.Status = domain.QueueStatus(status)
		json.Unmarshal(policyIDs, &q.PolicyIDs)
		json.Unmarshal(sourceMeta, &q.SourceMetadata)
		items = append(items, q)
	}
	return items, rows.Err()
}

func (s *Store) GetQueue(ctx context.Context, id string) (domain.Queue, error) {
	var q domain.Queue
	var tech, status string
	var policyIDs, sourceMeta []byte
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, name, technology, environment, status, risk_score, backlog_depth, retry_rate, drain_eta_seconds, owner_id, policy_ids, source_metadata, created_at, updated_at FROM queues WHERE id=$1`, id).
		Scan(&q.ID, &q.WorkspaceID, &q.Name, &tech, &q.Environment, &status,
			&q.RiskScore, &q.BacklogDepth, &q.RetryRate, &q.DrainETASeconds, &q.OwnerID,
			&policyIDs, &sourceMeta, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Queue{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Queue{}, wrapErr(err)
	}
	q.Technology = domain.Technology(tech)
	q.Status = domain.QueueStatus(status)
	json.Unmarshal(policyIDs, &q.PolicyIDs)
	json.Unmarshal(sourceMeta, &q.SourceMetadata)
	return q, nil
}

// --- Job Store ---

func (s *Store) UpsertJob(ctx context.Context, job domain.Job) error {
	if job.ID == "" {
		return storepkg.ErrEmptyID
	}
	now := time.Now().UTC()
	if job.CreatedAt.IsZero() {
		job.CreatedAt = now
	}
	job.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs (id, workspace_id, queue_id, job_type, status, correlation_id, payload_classification, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, queue_id=EXCLUDED.queue_id, job_type=EXCLUDED.job_type,
			status=EXCLUDED.status, correlation_id=EXCLUDED.correlation_id,
			payload_classification=EXCLUDED.payload_classification, updated_at=EXCLUDED.updated_at`,
		job.ID, job.WorkspaceID, job.QueueID, job.JobType, string(job.Status),
		job.CorrelationID, job.PayloadClassification, job.CreatedAt, job.UpdatedAt)
	return wrapErr(err)
}

func (s *Store) ListJobs(ctx context.Context, filters domain.JobFilters) ([]domain.Job, error) {
	query := `SELECT id, workspace_id, queue_id, job_type, status, correlation_id, payload_classification, created_at, updated_at FROM jobs WHERE 1=1`
	args := make([]interface{}, 0)
	n := 0
	if filters.QueueID != "" {
		n++
		query += fmt.Sprintf(" AND queue_id=$%d", n)
		args = append(args, filters.QueueID)
	}
	if filters.Status != "" {
		n++
		query += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, string(filters.Status))
	}
	if filters.JobType != "" {
		n++
		query += fmt.Sprintf(" AND job_type=$%d", n)
		args = append(args, filters.JobType)
	}
	if filters.CorrelationID != "" {
		n++
		query += fmt.Sprintf(" AND correlation_id=$%d", n)
		args = append(args, filters.CorrelationID)
	}
	query += " ORDER BY id"
	if filters.Limit > 0 {
		n++
		query += fmt.Sprintf(" LIMIT $%d", n)
		args = append(args, filters.Limit)
	}
	if filters.Offset > 0 {
		n++
		query += fmt.Sprintf(" OFFSET $%d", n)
		args = append(args, filters.Offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Job
	for rows.Next() {
		var j domain.Job
		var status string
		if err := rows.Scan(&j.ID, &j.WorkspaceID, &j.QueueID, &j.JobType, &status,
			&j.CorrelationID, &j.PayloadClassification, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, wrapErr(err)
		}
		j.Status = domain.JobStatus(status)
		items = append(items, j)
	}
	return items, rows.Err()
}

func (s *Store) GetJob(ctx context.Context, id string) (domain.Job, error) {
	var j domain.Job
	var status string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, queue_id, job_type, status, correlation_id, payload_classification, created_at, updated_at FROM jobs WHERE id=$1`, id).
		Scan(&j.ID, &j.WorkspaceID, &j.QueueID, &j.JobType, &status, &j.CorrelationID, &j.PayloadClassification, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Job{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Job{}, wrapErr(err)
	}
	j.Status = domain.JobStatus(status)
	return j, nil
}

// --- Attempt Store ---

func (s *Store) UpsertAttempt(ctx context.Context, attempt domain.Attempt) error {
	if attempt.ID == "" {
		return storepkg.ErrEmptyID
	}
	if attempt.StartedAt.IsZero() {
		attempt.StartedAt = time.Now().UTC()
	}
	var endedAt *time.Time
	if !attempt.EndedAt.IsZero() {
		endedAt = &attempt.EndedAt
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO attempts (id, workspace_id, job_id, worker_id, number, status, started_at, ended_at, failure_reason, dependency)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, job_id=EXCLUDED.job_id, worker_id=EXCLUDED.worker_id,
			number=EXCLUDED.number, status=EXCLUDED.status, started_at=EXCLUDED.started_at,
			ended_at=EXCLUDED.ended_at, failure_reason=EXCLUDED.failure_reason, dependency=EXCLUDED.dependency`,
		attempt.ID, attempt.WorkspaceID, attempt.JobID, attempt.WorkerID, attempt.Number,
		string(attempt.Status), attempt.StartedAt, endedAt, attempt.FailureReason, attempt.Dependency)
	return wrapErr(err)
}

func (s *Store) ListAttempts(ctx context.Context, filters domain.JobFilters) ([]domain.Attempt, error) {
	query := `SELECT a.id, a.workspace_id, a.job_id, a.worker_id, a.number, a.status, a.started_at, a.ended_at, a.failure_reason, a.dependency FROM attempts a`
	args := make([]interface{}, 0)
	n := 0
	var conditions []string
	if filters.JobID != "" {
		n++
		conditions = append(conditions, fmt.Sprintf("a.job_id=$%d", n))
		args = append(args, filters.JobID)
	}
	if filters.QueueID != "" {
		query += ` JOIN jobs j ON a.job_id = j.id`
		n++
		conditions = append(conditions, fmt.Sprintf("j.queue_id=$%d", n))
		args = append(args, filters.QueueID)
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY a.number, a.id"
	if filters.Limit > 0 {
		n++
		query += fmt.Sprintf(" LIMIT $%d", n)
		args = append(args, filters.Limit)
	}
	if filters.Offset > 0 {
		n++
		query += fmt.Sprintf(" OFFSET $%d", n)
		args = append(args, filters.Offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Attempt
	for rows.Next() {
		a, err := scanAttempt(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (s *Store) GetAttempt(ctx context.Context, id string) (domain.Attempt, error) {
	var a domain.Attempt
	var status string
	var endedAt *time.Time
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, job_id, worker_id, number, status, started_at, ended_at, failure_reason, dependency FROM attempts WHERE id=$1`, id).
		Scan(&a.ID, &a.WorkspaceID, &a.JobID, &a.WorkerID, &a.Number, &status, &a.StartedAt, &endedAt, &a.FailureReason, &a.Dependency)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Attempt{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Attempt{}, wrapErr(err)
	}
	a.Status = domain.AttemptStatus(status)
	if endedAt != nil {
		a.EndedAt = *endedAt
	}
	return a, nil
}

// --- Worker Store ---

func (s *Store) UpsertWorker(ctx context.Context, worker domain.Worker) error {
	if worker.ID == "" {
		return storepkg.ErrEmptyID
	}
	if worker.LastHeartbeatAt.IsZero() {
		worker.LastHeartbeatAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO workers (id, workspace_id, pool_id, technology, host, region, status, occupancy, last_heartbeat_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, pool_id=EXCLUDED.pool_id, technology=EXCLUDED.technology,
			host=EXCLUDED.host, region=EXCLUDED.region, status=EXCLUDED.status,
			occupancy=EXCLUDED.occupancy, last_heartbeat_at=EXCLUDED.last_heartbeat_at`,
		worker.ID, worker.WorkspaceID, worker.PoolID, string(worker.Technology),
		worker.Host, worker.Region, string(worker.Status), worker.Occupancy, worker.LastHeartbeatAt)
	return wrapErr(err)
}

func (s *Store) ListWorkers(ctx context.Context, filters domain.WorkerFilters) ([]domain.Worker, error) {
	query := `SELECT id, workspace_id, pool_id, technology, host, region, status, occupancy, last_heartbeat_at FROM workers WHERE 1=1`
	args := make([]interface{}, 0)
	n := 0
	if filters.PoolID != "" {
		n++
		query += fmt.Sprintf(" AND pool_id=$%d", n)
		args = append(args, filters.PoolID)
	}
	if filters.Status != "" {
		n++
		query += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, string(filters.Status))
	}
	if filters.Region != "" {
		n++
		query += fmt.Sprintf(" AND region=$%d", n)
		args = append(args, filters.Region)
	}
	if filters.Technology != "" {
		n++
		query += fmt.Sprintf(" AND technology=$%d", n)
		args = append(args, string(filters.Technology))
	}
	query += " ORDER BY id"
	if filters.Limit > 0 {
		n++
		query += fmt.Sprintf(" LIMIT $%d", n)
		args = append(args, filters.Limit)
	}
	if filters.Offset > 0 {
		n++
		query += fmt.Sprintf(" OFFSET $%d", n)
		args = append(args, filters.Offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Worker
	for rows.Next() {
		w, err := scanWorker(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, w)
	}
	return items, rows.Err()
}

func (s *Store) ListWorkersByPoolIDs(ctx context.Context, poolIDs []string, technology domain.Technology) ([]domain.Worker, error) {
	if len(poolIDs) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(poolIDs))
	args := make([]interface{}, len(poolIDs))
	for i, id := range poolIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	query := fmt.Sprintf(`SELECT id, workspace_id, pool_id, technology, host, region, status, occupancy, last_heartbeat_at FROM workers WHERE pool_id IN (%s)`, strings.Join(placeholders, ","))
	if technology != "" {
		args = append(args, string(technology))
		query += fmt.Sprintf(" AND technology=$%d", len(args))
	}
	query += " ORDER BY id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Worker
	for rows.Next() {
		w, err := scanWorker(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, w)
	}
	return items, rows.Err()
}

func (s *Store) GetWorker(ctx context.Context, id string) (domain.Worker, error) {
	var w domain.Worker
	var tech, status string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, pool_id, technology, host, region, status, occupancy, last_heartbeat_at FROM workers WHERE id=$1`, id).
		Scan(&w.ID, &w.WorkspaceID, &w.PoolID, &tech, &w.Host, &w.Region, &status, &w.Occupancy, &w.LastHeartbeatAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Worker{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Worker{}, wrapErr(err)
	}
	w.Technology = domain.Technology(tech)
	w.Status = domain.WorkerStatus(status)
	return w, nil
}

// --- WorkerPool Store ---

func (s *Store) UpsertWorkerPool(ctx context.Context, pool domain.WorkerPool) error {
	if pool.ID == "" {
		return storepkg.ErrEmptyID
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO worker_pools (id, workspace_id, service, technology, environment, region, desired_capacity, actual_capacity, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, service=EXCLUDED.service, technology=EXCLUDED.technology,
			environment=EXCLUDED.environment, region=EXCLUDED.region, desired_capacity=EXCLUDED.desired_capacity,
			actual_capacity=EXCLUDED.actual_capacity, status=EXCLUDED.status`,
		pool.ID, pool.WorkspaceID, pool.Service, string(pool.Technology),
		pool.Environment, pool.Region, pool.DesiredCapacity, pool.ActualCapacity, string(pool.Status))
	return wrapErr(err)
}

func (s *Store) ListWorkerPools(ctx context.Context) ([]domain.WorkerPool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, service, technology, environment, region, desired_capacity, actual_capacity, status FROM worker_pools ORDER BY id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.WorkerPool
	for rows.Next() {
		var p domain.WorkerPool
		var tech, status string
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Service, &tech, &p.Environment, &p.Region,
			&p.DesiredCapacity, &p.ActualCapacity, &status); err != nil {
			return nil, wrapErr(err)
		}
		p.Technology = domain.Technology(tech)
		p.Status = domain.WorkerPoolStatus(status)
		items = append(items, p)
	}
	return items, rows.Err()
}

func (s *Store) GetWorkerPool(ctx context.Context, id string) (domain.WorkerPool, error) {
	var p domain.WorkerPool
	var tech, status string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, service, technology, environment, region, desired_capacity, actual_capacity, status FROM worker_pools WHERE id=$1`, id).
		Scan(&p.ID, &p.WorkspaceID, &p.Service, &tech, &p.Environment, &p.Region, &p.DesiredCapacity, &p.ActualCapacity, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WorkerPool{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.WorkerPool{}, wrapErr(err)
	}
	p.Technology = domain.Technology(tech)
	p.Status = domain.WorkerPoolStatus(status)
	return p, nil
}

// --- Incident Store ---

func (s *Store) UpsertIncident(ctx context.Context, incident domain.Incident) error {
	if incident.ID == "" {
		return storepkg.ErrEmptyID
	}
	queueIDs, _ := json.Marshal(incident.QueueIDs)
	findings, _ := json.Marshal(incident.Findings)
	var resolvedAt *time.Time
	if !incident.ResolvedAt.IsZero() {
		resolvedAt = &incident.ResolvedAt
	}
	if incident.FirstSeenAt.IsZero() {
		incident.FirstSeenAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO incidents (id, workspace_id, inc_type, severity, status, queue_ids, first_seen_at, resolved_at, findings)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, inc_type=EXCLUDED.inc_type, severity=EXCLUDED.severity,
			status=EXCLUDED.status, queue_ids=EXCLUDED.queue_ids, first_seen_at=EXCLUDED.first_seen_at,
			resolved_at=EXCLUDED.resolved_at, findings=EXCLUDED.findings`,
		incident.ID, incident.WorkspaceID, string(incident.IncType), string(incident.Severity),
		string(incident.Status), queueIDs, incident.FirstSeenAt, resolvedAt, findings)
	return wrapErr(err)
}

func (s *Store) ListIncidents(ctx context.Context, filters domain.IncidentFilters) ([]domain.Incident, error) {
	query := `SELECT id, workspace_id, inc_type, severity, status, queue_ids, first_seen_at, resolved_at, findings FROM incidents WHERE 1=1`
	args := make([]interface{}, 0)
	n := 0
	if filters.Status != "" {
		n++
		query += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, string(filters.Status))
	}
	if filters.Severity != "" {
		n++
		query += fmt.Sprintf(" AND severity=$%d", n)
		args = append(args, string(filters.Severity))
	}
	if filters.QueueID != "" {
		n++
		query += fmt.Sprintf(" AND queue_ids @> $%d::jsonb", n)
		args = append(args, fmt.Sprintf(`["%s"]`, filters.QueueID))
	}
	query += " ORDER BY first_seen_at DESC, id"
	if filters.Limit > 0 {
		n++
		query += fmt.Sprintf(" LIMIT $%d", n)
		args = append(args, filters.Limit)
	}
	if filters.Offset > 0 {
		n++
		query += fmt.Sprintf(" OFFSET $%d", n)
		args = append(args, filters.Offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Incident
	for rows.Next() {
		inc, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, inc)
	}
	return items, rows.Err()
}

func (s *Store) GetIncident(ctx context.Context, id string) (domain.Incident, error) {
	var inc domain.Incident
	var incType, severity, status string
	var queueIDs, findings []byte
	var resolvedAt *time.Time
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, inc_type, severity, status, queue_ids, first_seen_at, resolved_at, findings FROM incidents WHERE id=$1`, id).
		Scan(&inc.ID, &inc.WorkspaceID, &incType, &severity, &status, &queueIDs, &inc.FirstSeenAt, &resolvedAt, &findings)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Incident{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Incident{}, wrapErr(err)
	}
	inc.IncType = domain.IncidentType(incType)
	inc.Severity = domain.IncidentSeverity(severity)
	inc.Status = domain.IncidentStatus(status)
	json.Unmarshal(queueIDs, &inc.QueueIDs)
	json.Unmarshal(findings, &inc.Findings)
	if resolvedAt != nil {
		inc.ResolvedAt = *resolvedAt
	}
	return inc, nil
}

// --- Policy Store ---

func (s *Store) UpsertPolicy(ctx context.Context, policy domain.Policy) error {
	if policy.ID == "" {
		return storepkg.ErrEmptyID
	}
	conditions, _ := json.Marshal(policy.Conditions)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO policies (id, workspace_id, action_type, scope, approval_mode, conditions, max_batch_size)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, action_type=EXCLUDED.action_type, scope=EXCLUDED.scope,
			approval_mode=EXCLUDED.approval_mode, conditions=EXCLUDED.conditions, max_batch_size=EXCLUDED.max_batch_size`,
		policy.ID, policy.WorkspaceID, policy.ActionType, policy.Scope,
		string(policy.ApprovalMode), conditions, policy.MaxBatchSize)
	return wrapErr(err)
}

func (s *Store) ListPolicies(ctx context.Context) ([]domain.Policy, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, action_type, scope, approval_mode, conditions, max_batch_size FROM policies ORDER BY id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Policy
	for rows.Next() {
		var p domain.Policy
		var approvalMode string
		var conditions []byte
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.ActionType, &p.Scope, &approvalMode, &conditions, &p.MaxBatchSize); err != nil {
			return nil, wrapErr(err)
		}
		p.ApprovalMode = domain.ApprovalMode(approvalMode)
		json.Unmarshal(conditions, &p.Conditions)
		items = append(items, p)
	}
	return items, rows.Err()
}

// --- Remediation Store ---

func (s *Store) UpsertRemediationPlan(ctx context.Context, plan domain.RemediationPlan) error {
	if plan.ID == "" {
		return storepkg.ErrEmptyID
	}
	approvals, _ := json.Marshal(plan.RequiredApprovals)
	steps, _ := json.Marshal(plan.Steps)
	rollback, _ := json.Marshal(plan.Rollback)
	evidence, _ := json.Marshal(plan.Evidence)
	if plan.CreatedAt.IsZero() {
		plan.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO remediation_plans (id, workspace_id, incident_id, risk_level, status, summary, required_approvals, steps, rollback, evidence, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, incident_id=EXCLUDED.incident_id, risk_level=EXCLUDED.risk_level,
			status=EXCLUDED.status, summary=EXCLUDED.summary, required_approvals=EXCLUDED.required_approvals,
			steps=EXCLUDED.steps, rollback=EXCLUDED.rollback, evidence=EXCLUDED.evidence,
			created_by=EXCLUDED.created_by, created_at=EXCLUDED.created_at`,
		plan.ID, plan.WorkspaceID, plan.IncidentID, string(plan.RiskLevel),
		plan.Status, plan.Summary, approvals, steps, rollback, evidence,
		plan.CreatedBy, plan.CreatedAt)
	return wrapErr(err)
}

func (s *Store) ListRemediationPlans(ctx context.Context) ([]domain.RemediationPlan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, incident_id, risk_level, status, summary, required_approvals, steps, rollback, evidence, created_by, created_at FROM remediation_plans ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.RemediationPlan
	for rows.Next() {
		var p domain.RemediationPlan
		var riskLevel string
		var approvals, steps, rollback, evidence []byte
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.IncidentID, &riskLevel, &p.Status, &p.Summary,
			&approvals, &steps, &rollback, &evidence, &p.CreatedBy, &p.CreatedAt); err != nil {
			return nil, wrapErr(err)
		}
		p.RiskLevel = domain.RiskLevel(riskLevel)
		json.Unmarshal(approvals, &p.RequiredApprovals)
		json.Unmarshal(steps, &p.Steps)
		json.Unmarshal(rollback, &p.Rollback)
		json.Unmarshal(evidence, &p.Evidence)
		items = append(items, p)
	}
	return items, rows.Err()
}

// --- Deployment Store ---

func (s *Store) UpsertDeployment(ctx context.Context, deployment domain.Deployment) error {
	if deployment.ID == "" {
		return storepkg.ErrEmptyID
	}
	if deployment.DeployedAt.IsZero() {
		deployment.DeployedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO deployments (id, workspace_id, service, sha, environment, deployed_at, confidence)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, service=EXCLUDED.service, sha=EXCLUDED.sha,
			environment=EXCLUDED.environment, deployed_at=EXCLUDED.deployed_at, confidence=EXCLUDED.confidence`,
		deployment.ID, deployment.WorkspaceID, deployment.Service, deployment.SHA,
		deployment.Environment, deployment.DeployedAt, deployment.Confidence)
	return wrapErr(err)
}

func (s *Store) ListDeployments(ctx context.Context) ([]domain.Deployment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, service, sha, environment, deployed_at, confidence FROM deployments ORDER BY deployed_at DESC, id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Deployment
	for rows.Next() {
		var d domain.Deployment
		if err := rows.Scan(&d.ID, &d.WorkspaceID, &d.Service, &d.SHA, &d.Environment, &d.DeployedAt, &d.Confidence); err != nil {
			return nil, wrapErr(err)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

// --- Owner Store ---

func (s *Store) UpsertOwner(ctx context.Context, owner domain.Owner) error {
	if owner.ID == "" {
		return storepkg.ErrEmptyID
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO owners (id, workspace_id, team_name, slack_channel, service_catalog_ref, runbook_url)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, team_name=EXCLUDED.team_name, slack_channel=EXCLUDED.slack_channel,
			service_catalog_ref=EXCLUDED.service_catalog_ref, runbook_url=EXCLUDED.runbook_url`,
		owner.ID, owner.WorkspaceID, owner.TeamName, owner.SlackChannel,
		owner.ServiceCatalogRef, owner.RunbookURL)
	return wrapErr(err)
}

func (s *Store) ListOwners(ctx context.Context) ([]domain.Owner, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, team_name, slack_channel, service_catalog_ref, runbook_url FROM owners ORDER BY id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Owner
	for rows.Next() {
		var o domain.Owner
		if err := rows.Scan(&o.ID, &o.WorkspaceID, &o.TeamName, &o.SlackChannel, &o.ServiceCatalogRef, &o.RunbookURL); err != nil {
			return nil, wrapErr(err)
		}
		items = append(items, o)
	}
	return items, rows.Err()
}

func (s *Store) GetOwner(ctx context.Context, id string) (domain.Owner, error) {
	var o domain.Owner
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, team_name, slack_channel, service_catalog_ref, runbook_url FROM owners WHERE id=$1`, id).
		Scan(&o.ID, &o.WorkspaceID, &o.TeamName, &o.SlackChannel, &o.ServiceCatalogRef, &o.RunbookURL)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Owner{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Owner{}, wrapErr(err)
	}
	return o, nil
}

// --- Audit Store ---

func (s *Store) AppendAuditEntry(ctx context.Context, entry domain.AuditEntry) error {
	if entry.ID == "" {
		return storepkg.ErrEmptyID
	}
	detail, _ := json.Marshal(entry.Detail)
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO audit_entries (id, workspace_id, action, actor, target_type, target_id, detail, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (id) DO NOTHING`,
		entry.ID, entry.WorkspaceID, entry.Action, entry.Actor,
		entry.TargetType, entry.TargetID, detail, entry.CreatedAt)
	return wrapErr(err)
}

func (s *Store) ListAuditEntries(ctx context.Context) ([]domain.AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, action, actor, target_type, target_id, detail, created_at FROM audit_entries ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		var detail []byte
		if err := rows.Scan(&e.ID, &e.WorkspaceID, &e.Action, &e.Actor, &e.TargetType, &e.TargetID, &detail, &e.CreatedAt); err != nil {
			return nil, wrapErr(err)
		}
		json.Unmarshal(detail, &e.Detail)
		items = append(items, e)
	}
	return items, rows.Err()
}

// --- Graph Store ---

func (s *Store) QueryGraph(ctx context.Context, query domain.GraphQuery) (domain.GraphResponse, error) {
	response := domain.GraphResponse{}
	queues, _ := s.ListQueues(ctx, domain.QueueFilters{})
	for _, q := range queues {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "queue", ID: q.ID, Attributes: map[string]interface{}{"name": q.Name, "status": q.Status}})
	}
	jobs, _ := s.ListJobs(ctx, domain.JobFilters{})
	for _, j := range jobs {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "job", ID: j.ID, Attributes: map[string]interface{}{"status": j.Status, "job_type": j.JobType}})
		response.Edges = append(response.Edges, domain.GraphEdge{Type: "queue_has_job", From: j.QueueID, To: j.ID})
	}
	attempts, _ := s.ListAttempts(ctx, domain.JobFilters{})
	for _, a := range attempts {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "attempt", ID: a.ID, Attributes: map[string]interface{}{"status": a.Status, "number": a.Number}})
		response.Edges = append(response.Edges, domain.GraphEdge{Type: "job_has_attempt", From: a.JobID, To: a.ID})
		if a.WorkerID != "" {
			response.Edges = append(response.Edges, domain.GraphEdge{Type: "attempt_ran_on", From: a.ID, To: a.WorkerID})
		}
	}
	workers, _ := s.ListWorkers(ctx, domain.WorkerFilters{})
	for _, w := range workers {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "worker", ID: w.ID, Attributes: map[string]interface{}{"status": w.Status, "pool_id": w.PoolID}})
		if w.PoolID != "" {
			response.Edges = append(response.Edges, domain.GraphEdge{Type: "pool_has_worker", From: w.PoolID, To: w.ID})
		}
	}
	pools, _ := s.ListWorkerPools(ctx)
	for _, p := range pools {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "worker_pool", ID: p.ID, Attributes: map[string]interface{}{"status": p.Status, "service": p.Service}})
	}
	if query.Entity != "" {
		filtered := domain.GraphResponse{}
		for _, node := range response.Nodes {
			if node.Type == query.Entity {
				filtered.Nodes = append(filtered.Nodes, node)
			}
		}
		for _, edge := range response.Edges {
			if edge.Type == query.Entity {
				filtered.Edges = append(filtered.Edges, edge)
			}
		}
		if len(filtered.Nodes) > 0 || len(filtered.Edges) > 0 {
			response = filtered
		}
	}
	return response, nil
}

// --- Helpers ---

type scanner interface {
	Scan(dest ...interface{}) error
}

func scanWorker(s scanner) (domain.Worker, error) {
	var w domain.Worker
	var tech, status string
	if err := s.Scan(&w.ID, &w.WorkspaceID, &w.PoolID, &tech, &w.Host, &w.Region, &status, &w.Occupancy, &w.LastHeartbeatAt); err != nil {
		return domain.Worker{}, wrapErr(err)
	}
	w.Technology = domain.Technology(tech)
	w.Status = domain.WorkerStatus(status)
	return w, nil
}

func scanAttempt(s scanner) (domain.Attempt, error) {
	var a domain.Attempt
	var status string
	var endedAt *time.Time
	if err := s.Scan(&a.ID, &a.WorkspaceID, &a.JobID, &a.WorkerID, &a.Number, &status, &a.StartedAt, &endedAt, &a.FailureReason, &a.Dependency); err != nil {
		return domain.Attempt{}, wrapErr(err)
	}
	a.Status = domain.AttemptStatus(status)
	if endedAt != nil {
		a.EndedAt = *endedAt
	}
	return a, nil
}

func scanIncident(s scanner) (domain.Incident, error) {
	var inc domain.Incident
	var incType, severity, status string
	var queueIDs, findings []byte
	var resolvedAt *time.Time
	if err := s.Scan(&inc.ID, &inc.WorkspaceID, &incType, &severity, &status, &queueIDs, &inc.FirstSeenAt, &resolvedAt, &findings); err != nil {
		return domain.Incident{}, wrapErr(err)
	}
	inc.IncType = domain.IncidentType(incType)
	inc.Severity = domain.IncidentSeverity(severity)
	inc.Status = domain.IncidentStatus(status)
	json.Unmarshal(queueIDs, &inc.QueueIDs)
	json.Unmarshal(findings, &inc.Findings)
	if resolvedAt != nil {
		inc.ResolvedAt = *resolvedAt
	}
	return inc, nil
}

func wrapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return storepkg.ErrNotFound
	}
	return fmt.Errorf("postgres: %w", err)
}
