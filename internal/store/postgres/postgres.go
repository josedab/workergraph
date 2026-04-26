package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	_ "github.com/lib/pq"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

// Store implements the storage interfaces using a PostgreSQL database.
type Store struct {
	db *sql.DB
}

var (
	_ storepkg.QueueStore              = (*Store)(nil)
	_ storepkg.JobStore                = (*Store)(nil)
	_ storepkg.AttemptStore            = (*Store)(nil)
	_ storepkg.WorkerStore             = (*Store)(nil)
	_ storepkg.WorkerPoolStore         = (*Store)(nil)
	_ storepkg.IncidentStore           = (*Store)(nil)
	_ storepkg.PolicyStore             = (*Store)(nil)
	_ storepkg.RemediationStore        = (*Store)(nil)
	_ storepkg.DeploymentStore         = (*Store)(nil)
	_ storepkg.OwnerStore              = (*Store)(nil)
	_ storepkg.AuditStore              = (*Store)(nil)
	_ storepkg.GraphStore              = (*Store)(nil)
	_ storepkg.SLOStore                = (*Store)(nil)
	_ storepkg.MaintenanceWindowStore  = (*Store)(nil)
)

// NewStore opens a PostgreSQL connection and returns a new Store.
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
func (s *Store) SLOs() storepkg.SLOStore                 { return s }
func (s *Store) MaintenanceWindows() storepkg.MaintenanceWindowStore { return s }

// Migrate creates all required tables and indexes.
func (s *Store) Migrate(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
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
	`CREATE TABLE IF NOT EXISTS slos (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		queue_id TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		metric TEXT NOT NULL DEFAULT '',
		target DOUBLE PRECISION NOT NULL DEFAULT 0,
		window TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_slos_queue_id ON slos(queue_id)`,
	`CREATE TABLE IF NOT EXISTS maintenance_windows (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		start_time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		end_time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		queue_ids JSONB NOT NULL DEFAULT '[]',
		environments JSONB NOT NULL DEFAULT '[]',
		recurrence TEXT NOT NULL DEFAULT '',
		suppress_alerts BOOLEAN NOT NULL DEFAULT false,
		scale_down_pct INTEGER NOT NULL DEFAULT 0,
		created_by TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_maintenance_windows_time ON maintenance_windows(start_time, end_time)`,
}

func currentUTC() time.Time { return time.Now().UTC() }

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
	if err := json.Unmarshal(queueIDs, &inc.QueueIDs); err != nil {
		slog.Error("failed to unmarshal incident queue_ids", "incident_id", inc.ID, "error", err)
	}
	if err := json.Unmarshal(findings, &inc.Findings); err != nil {
		slog.Error("failed to unmarshal incident findings", "incident_id", inc.ID, "error", err)
	}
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
