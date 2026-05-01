// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package postgres implements PostgreSQL-backed storage for all WorkerGraph entity stores.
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

// Migrate creates all required tables, indexes, and the migration tracking table.
func (s *Store) Migrate(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Create migration tracking table
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		description TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		return fmt.Errorf("postgres: create schema_migrations: %w", err)
	}
	for i, stmt := range migrationStatements {
		version := i + 1
		var exists bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, version).Scan(&exists)
		if err != nil {
			return fmt.Errorf("postgres: check migration %d: %w", version, err)
		}
		if exists {
			continue
		}
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("postgres: migration %d failed: %w", version, err)
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO schema_migrations (version, description) VALUES ($1, $2)`,
			version, fmt.Sprintf("migration_%03d", version)); err != nil {
			return fmt.Errorf("postgres: record migration %d: %w", version, err)
		}
	}
	return nil
}

// MigrateDown rolls back the last N migrations.
func (s *Store) MigrateDown(ctx context.Context, steps int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if steps <= 0 {
		steps = 1
	}
	for i := 0; i < steps; i++ {
		var version int
		err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version)
		if err != nil || version == 0 {
			return nil
		}
		if version-1 < len(rollbackStatements) {
			if _, err := s.db.ExecContext(ctx, rollbackStatements[version-1]); err != nil {
				return fmt.Errorf("postgres: rollback migration %d failed: %w", version, err)
			}
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version=$1`, version); err != nil {
			return fmt.Errorf("postgres: remove migration %d: %w", version, err)
		}
	}
	return nil
}

// InTx executes fn within a database transaction.
func (s *Store) InTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postgres: begin tx: %w", err)
	}
	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("postgres: rollback failed (%v) after: %w", rbErr, err)
		}
		return err
	}
	return tx.Commit()
}

// Seed inserts demo data for development and testing.
func (s *Store) Seed(ctx context.Context) error {
	return s.InTx(ctx, func(tx *sql.Tx) error {
		seeds := []string{
			`INSERT INTO queues (id, workspace_id, name, technology, environment, status, risk_score, backlog_depth) VALUES
				('seed:default:emails', 'seed', 'emails', 'sidekiq', 'production', 'degraded', 0.72, 45),
				('seed:default:payments', 'seed', 'payments', 'celery', 'production', 'healthy', 0.15, 3),
				('seed:default:notifications', 'seed', 'notifications', 'bullmq', 'staging', 'stalled', 0.95, 200)
			ON CONFLICT (id) DO NOTHING`,
			`INSERT INTO workers (id, workspace_id, pool_id, technology, host, region, status, occupancy) VALUES
				('seed:worker-1', 'seed', 'sidekiq-workers', 'sidekiq', 'worker-1.local', 'us-east-1', 'busy', 0.78),
				('seed:worker-2', 'seed', 'celery-workers', 'celery', 'worker-2.local', 'us-west-2', 'idle', 0.12)
			ON CONFLICT (id) DO NOTHING`,
			`INSERT INTO incidents (id, workspace_id, inc_type, severity, status, queue_ids, findings) VALUES
				('seed:inc-1', 'seed', 'backlog_spike', 'sev2', 'active', '["seed:default:emails"]', '[]')
			ON CONFLICT (id) DO NOTHING`,
			`INSERT INTO owners (id, workspace_id, team_name, slack_channel) VALUES
				('seed:platform', 'seed', 'Platform Engineering', '#platform-alerts')
			ON CONFLICT (id) DO NOTHING`,
		}
		for _, stmt := range seeds {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("postgres: seed failed: %w", err)
			}
		}
		return nil
	})
}

// MigrationVersion returns the current schema version.
func (s *Store) MigrationVersion(ctx context.Context) (int, error) {
	var version int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version)
	if err != nil {
		return 0, wrapErr(err)
	}
	return version, nil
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
	// Workspace-scoped indexes for multi-tenant filtering
	`CREATE INDEX IF NOT EXISTS idx_queues_workspace_id ON queues(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_jobs_workspace_id ON jobs(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_attempts_workspace_id ON attempts(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_workers_workspace_id ON workers(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_worker_pools_workspace_id ON worker_pools(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_incidents_workspace_id ON incidents(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_policies_workspace_id ON policies(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_remediation_plans_workspace_id ON remediation_plans(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_deployments_workspace_id ON deployments(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_owners_workspace_id ON owners(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_entries_workspace_id ON audit_entries(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_slos_workspace_id ON slos(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_maintenance_windows_workspace_id ON maintenance_windows(workspace_id)`,
	// Composite indexes for time-series queries
	`CREATE INDEX IF NOT EXISTS idx_audit_entries_workspace_created ON audit_entries(workspace_id, created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_incidents_workspace_status ON incidents(workspace_id, status)`,
	// Envelope time-series table for event replay and analytics
	`CREATE TABLE IF NOT EXISTS envelopes (
		event_id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		source JSONB NOT NULL DEFAULT '{}',
		entity_type TEXT NOT NULL DEFAULT '',
		entity_id TEXT NOT NULL DEFAULT '',
		event_type TEXT NOT NULL DEFAULT '',
		occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		normalized JSONB NOT NULL DEFAULT '{}',
		source_metadata JSONB NOT NULL DEFAULT '{}'
	)`,
	`CREATE INDEX IF NOT EXISTS idx_envelopes_workspace_id ON envelopes(workspace_id)`,
	`CREATE INDEX IF NOT EXISTS idx_envelopes_entity_type ON envelopes(entity_type)`,
	`CREATE INDEX IF NOT EXISTS idx_envelopes_occurred_at ON envelopes(occurred_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_envelopes_workspace_time ON envelopes(workspace_id, occurred_at DESC)`,
}

// rollbackStatements maps 1:1 with migrationStatements for down migrations.
var rollbackStatements = []string{
	`DROP TABLE IF EXISTS queues`,
	`DROP INDEX IF EXISTS idx_queues_environment`,
	`DROP INDEX IF EXISTS idx_queues_status`,
	`DROP INDEX IF EXISTS idx_queues_technology`,
	`DROP INDEX IF EXISTS idx_queues_owner_id`,
	`DROP TABLE IF EXISTS jobs`,
	`DROP INDEX IF EXISTS idx_jobs_queue_id`,
	`DROP INDEX IF EXISTS idx_jobs_status`,
	`DROP INDEX IF EXISTS idx_jobs_correlation_id`,
	`DROP TABLE IF EXISTS attempts`,
	`DROP INDEX IF EXISTS idx_attempts_job_id`,
	`DROP INDEX IF EXISTS idx_attempts_worker_id`,
	`DROP TABLE IF EXISTS workers`,
	`DROP INDEX IF EXISTS idx_workers_pool_id`,
	`DROP INDEX IF EXISTS idx_workers_status`,
	`DROP INDEX IF EXISTS idx_workers_technology`,
	`DROP TABLE IF EXISTS worker_pools`,
	`DROP TABLE IF EXISTS incidents`,
	`DROP INDEX IF EXISTS idx_incidents_status`,
	`DROP INDEX IF EXISTS idx_incidents_severity`,
	`DROP TABLE IF EXISTS policies`,
	`DROP TABLE IF EXISTS remediation_plans`,
	`DROP INDEX IF EXISTS idx_remediation_plans_incident_id`,
	`DROP TABLE IF EXISTS deployments`,
	`DROP INDEX IF EXISTS idx_deployments_service`,
	`DROP TABLE IF EXISTS owners`,
	`DROP TABLE IF EXISTS audit_entries`,
	`DROP INDEX IF EXISTS idx_audit_entries_target`,
	`DROP INDEX IF EXISTS idx_audit_entries_created_at`,
	`DROP TABLE IF EXISTS slos`,
	`DROP INDEX IF EXISTS idx_slos_queue_id`,
	`DROP TABLE IF EXISTS maintenance_windows`,
	`DROP INDEX IF EXISTS idx_maintenance_windows_time`,
	`DROP INDEX IF EXISTS idx_queues_workspace_id`,
	`DROP INDEX IF EXISTS idx_jobs_workspace_id`,
	`DROP INDEX IF EXISTS idx_attempts_workspace_id`,
	`DROP INDEX IF EXISTS idx_workers_workspace_id`,
	`DROP INDEX IF EXISTS idx_worker_pools_workspace_id`,
	`DROP INDEX IF EXISTS idx_incidents_workspace_id`,
	`DROP INDEX IF EXISTS idx_policies_workspace_id`,
	`DROP INDEX IF EXISTS idx_remediation_plans_workspace_id`,
	`DROP INDEX IF EXISTS idx_deployments_workspace_id`,
	`DROP INDEX IF EXISTS idx_owners_workspace_id`,
	`DROP INDEX IF EXISTS idx_audit_entries_workspace_id`,
	`DROP INDEX IF EXISTS idx_slos_workspace_id`,
	`DROP INDEX IF EXISTS idx_maintenance_windows_workspace_id`,
	`DROP INDEX IF EXISTS idx_audit_entries_workspace_created`,
	`DROP INDEX IF EXISTS idx_incidents_workspace_status`,
	`DROP TABLE IF EXISTS envelopes`,
	`DROP INDEX IF EXISTS idx_envelopes_workspace_id`,
	`DROP INDEX IF EXISTS idx_envelopes_entity_type`,
	`DROP INDEX IF EXISTS idx_envelopes_occurred_at`,
	`DROP INDEX IF EXISTS idx_envelopes_workspace_time`,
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
