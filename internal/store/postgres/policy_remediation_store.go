// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertPolicy(ctx context.Context, policy domain.Policy) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if policy.ID == "" {
		return storepkg.ErrEmptyID
	}
	conditions, err := json.Marshal(policy.Conditions)
	if err != nil {
		slog.Error("failed to marshal policy conditions", "policy_id", policy.ID, "error", err)
		conditions = []byte("{}")
	}
	_, err = s.db.ExecContext(ctx, `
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
		if err := json.Unmarshal(conditions, &p.Conditions); err != nil {
			slog.Error("failed to unmarshal policy conditions", "policy_id", p.ID, "error", err)
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (s *Store) UpsertRemediationPlan(ctx context.Context, plan domain.RemediationPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if plan.ID == "" {
		return storepkg.ErrEmptyID
	}
	approvals, err := json.Marshal(plan.RequiredApprovals)
	if err != nil {
		slog.Error("failed to marshal remediation_plan required_approvals", "plan_id", plan.ID, "error", err)
		approvals = []byte("[]")
	}
	steps, err := json.Marshal(plan.Steps)
	if err != nil {
		slog.Error("failed to marshal remediation_plan steps", "plan_id", plan.ID, "error", err)
		steps = []byte("[]")
	}
	rollback, err := json.Marshal(plan.Rollback)
	if err != nil {
		slog.Error("failed to marshal remediation_plan rollback", "plan_id", plan.ID, "error", err)
		rollback = []byte("{}")
	}
	evidence, err := json.Marshal(plan.Evidence)
	if err != nil {
		slog.Error("failed to marshal remediation_plan evidence", "plan_id", plan.ID, "error", err)
		evidence = []byte("[]")
	}
	if plan.CreatedAt.IsZero() {
		plan.CreatedAt = time.Now().UTC()
	}
	_, err = s.db.ExecContext(ctx, `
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
		if err := json.Unmarshal(approvals, &p.RequiredApprovals); err != nil {
			slog.Error("failed to unmarshal remediation_plan required_approvals", "plan_id", p.ID, "error", err)
		}
		if err := json.Unmarshal(steps, &p.Steps); err != nil {
			slog.Error("failed to unmarshal remediation_plan steps", "plan_id", p.ID, "error", err)
		}
		if err := json.Unmarshal(rollback, &p.Rollback); err != nil {
			slog.Error("failed to unmarshal remediation_plan rollback", "plan_id", p.ID, "error", err)
		}
		if err := json.Unmarshal(evidence, &p.Evidence); err != nil {
			slog.Error("failed to unmarshal remediation_plan evidence", "plan_id", p.ID, "error", err)
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (s *Store) GetRemediationPlan(ctx context.Context, id string) (domain.RemediationPlan, error) {
	if err := ctx.Err(); err != nil {
		return domain.RemediationPlan{}, err
	}
	var p domain.RemediationPlan
	var riskLevel string
	var approvals, steps, rollback, evidence []byte
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, incident_id, risk_level, status, summary, required_approvals, steps, rollback, evidence, created_by, created_at FROM remediation_plans WHERE id = $1`, id).
		Scan(&p.ID, &p.WorkspaceID, &p.IncidentID, &riskLevel, &p.Status, &p.Summary, &approvals, &steps, &rollback, &evidence, &p.CreatedBy, &p.CreatedAt)
	if err != nil {
		return domain.RemediationPlan{}, wrapErr(err)
	}
	p.RiskLevel = domain.RiskLevel(riskLevel)
	if err := json.Unmarshal(approvals, &p.RequiredApprovals); err != nil {
		slog.Error("failed to unmarshal remediation_plan required_approvals", "plan_id", p.ID, "error", err)
	}
	if err := json.Unmarshal(steps, &p.Steps); err != nil {
		slog.Error("failed to unmarshal remediation_plan steps", "plan_id", p.ID, "error", err)
	}
	if err := json.Unmarshal(rollback, &p.Rollback); err != nil {
		slog.Error("failed to unmarshal remediation_plan rollback", "plan_id", p.ID, "error", err)
	}
	if err := json.Unmarshal(evidence, &p.Evidence); err != nil {
		slog.Error("failed to unmarshal remediation_plan evidence", "plan_id", p.ID, "error", err)
	}
	return p, nil
}

func (s *Store) UpsertDeployment(ctx context.Context, deployment domain.Deployment) error {
	if err := ctx.Err(); err != nil {
		return err
	}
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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

func (s *Store) UpsertOwner(ctx context.Context, owner domain.Owner) error {
	if err := ctx.Err(); err != nil {
		return err
	}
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
	if err := ctx.Err(); err != nil {
		return domain.Owner{}, err
	}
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
