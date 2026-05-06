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

// StoreConfig holds PostgreSQL connection pool and behavior configuration.
type StoreConfig struct {
	ConnString      string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
	PingTimeout     time.Duration
}

// DefaultStoreConfig returns production-ready default configuration.
func DefaultStoreConfig(connString string) StoreConfig {
	return StoreConfig{
		ConnString:      connString,
		MaxOpenConns:    25,
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
		ConnMaxIdleTime: 2 * time.Minute,
		PingTimeout:     10 * time.Second,
	}
}

var (
	_ storepkg.QueueStore             = (*Store)(nil)
	_ storepkg.JobStore               = (*Store)(nil)
	_ storepkg.AttemptStore           = (*Store)(nil)
	_ storepkg.WorkerStore            = (*Store)(nil)
	_ storepkg.WorkerPoolStore        = (*Store)(nil)
	_ storepkg.IncidentStore          = (*Store)(nil)
	_ storepkg.PolicyStore            = (*Store)(nil)
	_ storepkg.RemediationStore       = (*Store)(nil)
	_ storepkg.DeploymentStore        = (*Store)(nil)
	_ storepkg.OwnerStore             = (*Store)(nil)
	_ storepkg.AuditStore             = (*Store)(nil)
	_ storepkg.GraphStore             = (*Store)(nil)
	_ storepkg.SLOStore               = (*Store)(nil)
	_ storepkg.MaintenanceWindowStore = (*Store)(nil)
	_ storepkg.EnvelopeStore          = (*Store)(nil)
)

// NewStore opens a PostgreSQL connection and returns a new Store.
func NewStore(connString string) (*Store, error) {
	return NewStoreWithConfig(DefaultStoreConfig(connString))
}

// NewStoreWithConfig opens a PostgreSQL connection with explicit pool configuration.
func NewStoreWithConfig(cfg StoreConfig) (*Store, error) {
	db, err := sql.Open("postgres", cfg.ConnString)
	if err != nil {
		return nil, err
	}
	if cfg.MaxOpenConns <= 0 {
		cfg.MaxOpenConns = 25
	}
	if cfg.MaxIdleConns <= 0 {
		cfg.MaxIdleConns = 5
	}
	if cfg.ConnMaxLifetime <= 0 {
		cfg.ConnMaxLifetime = 5 * time.Minute
	}
	if cfg.ConnMaxIdleTime <= 0 {
		cfg.ConnMaxIdleTime = 2 * time.Minute
	}
	if cfg.PingTimeout <= 0 {
		cfg.PingTimeout = 10 * time.Second
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.PingTimeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("postgres: ping failed: %w", err)
	}
	return &Store{db: db}, nil
}

// PoolStats returns current database connection pool statistics.
func (s *Store) PoolStats() sql.DBStats {
	return s.db.Stats()
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Queues() storepkg.QueueStore                         { return s }
func (s *Store) Jobs() storepkg.JobStore                             { return s }
func (s *Store) Attempts() storepkg.AttemptStore                     { return s }
func (s *Store) Workers() storepkg.WorkerStore                       { return s }
func (s *Store) WorkerPools() storepkg.WorkerPoolStore               { return s }
func (s *Store) Incidents() storepkg.IncidentStore                   { return s }
func (s *Store) Policies() storepkg.PolicyStore                      { return s }
func (s *Store) Remediations() storepkg.RemediationStore             { return s }
func (s *Store) ResolutionStates() storepkg.ResolutionStateStore     { return s }
func (s *Store) Deployments() storepkg.DeploymentStore               { return s }
func (s *Store) Owners() storepkg.OwnerStore                         { return s }
func (s *Store) Audit() storepkg.AuditStore                          { return s }
func (s *Store) Graph() storepkg.GraphStore                          { return s }
func (s *Store) SLOs() storepkg.SLOStore                             { return s }
func (s *Store) MaintenanceWindows() storepkg.MaintenanceWindowStore { return s }
func (s *Store) Envelopes() storepkg.EnvelopeStore                   { return s }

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
