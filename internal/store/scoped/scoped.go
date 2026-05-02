// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package scoped provides workspace-scoped store wrappers that automatically
// enforce workspace_id filtering on all store queries.
package scoped

import (
	"context"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
	"github.com/workergraph/workergraph/internal/tenant"
)

// QueueStore wraps a store.QueueStore and injects workspace_id from context.
type QueueStore struct {
	inner store.QueueStore
}

// NewQueueStore creates a workspace-scoped QueueStore.
func NewQueueStore(inner store.QueueStore) *QueueStore {
	return &QueueStore{inner: inner}
}

func (s *QueueStore) UpsertQueue(ctx context.Context, queue domain.Queue) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && queue.WorkspaceID == "" {
		queue.WorkspaceID = wsID
	}
	return s.inner.UpsertQueue(ctx, queue)
}

func (s *QueueStore) ListQueues(ctx context.Context, filters domain.QueueFilters) ([]domain.Queue, error) {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && filters.WorkspaceID == "" {
		filters.WorkspaceID = wsID
	}
	return s.inner.ListQueues(ctx, filters)
}

func (s *QueueStore) GetQueue(ctx context.Context, id string) (domain.Queue, error) {
	q, err := s.inner.GetQueue(ctx, id)
	if err != nil {
		return q, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && q.WorkspaceID != "" && q.WorkspaceID != wsID {
		return domain.Queue{}, store.ErrNotFound
	}
	return q, nil
}

// JobStore wraps a store.JobStore and injects workspace_id from context.
type JobStore struct {
	inner store.JobStore
}

// NewJobStore creates a workspace-scoped JobStore.
func NewJobStore(inner store.JobStore) *JobStore {
	return &JobStore{inner: inner}
}

func (s *JobStore) UpsertJob(ctx context.Context, job domain.Job) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && job.WorkspaceID == "" {
		job.WorkspaceID = wsID
	}
	return s.inner.UpsertJob(ctx, job)
}

func (s *JobStore) ListJobs(ctx context.Context, filters domain.JobFilters) ([]domain.Job, error) {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && filters.WorkspaceID == "" {
		filters.WorkspaceID = wsID
	}
	return s.inner.ListJobs(ctx, filters)
}

func (s *JobStore) GetJob(ctx context.Context, id string) (domain.Job, error) {
	j, err := s.inner.GetJob(ctx, id)
	if err != nil {
		return j, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && j.WorkspaceID != "" && j.WorkspaceID != wsID {
		return domain.Job{}, store.ErrNotFound
	}
	return j, nil
}

// AttemptStore wraps a store.AttemptStore and injects workspace_id from context.
type AttemptStore struct {
	inner store.AttemptStore
}

// NewAttemptStore creates a workspace-scoped AttemptStore.
func NewAttemptStore(inner store.AttemptStore) *AttemptStore {
	return &AttemptStore{inner: inner}
}

func (s *AttemptStore) UpsertAttempt(ctx context.Context, attempt domain.Attempt) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && attempt.WorkspaceID == "" {
		attempt.WorkspaceID = wsID
	}
	return s.inner.UpsertAttempt(ctx, attempt)
}

func (s *AttemptStore) ListAttempts(ctx context.Context, filters domain.JobFilters) ([]domain.Attempt, error) {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && filters.WorkspaceID == "" {
		filters.WorkspaceID = wsID
	}
	return s.inner.ListAttempts(ctx, filters)
}

func (s *AttemptStore) GetAttempt(ctx context.Context, id string) (domain.Attempt, error) {
	a, err := s.inner.GetAttempt(ctx, id)
	if err != nil {
		return a, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && a.WorkspaceID != "" && a.WorkspaceID != wsID {
		return domain.Attempt{}, store.ErrNotFound
	}
	return a, nil
}

// WorkerStore wraps a store.WorkerStore and injects workspace_id from context.
type WorkerStore struct {
	inner store.WorkerStore
}

// NewWorkerStore creates a workspace-scoped WorkerStore.
func NewWorkerStore(inner store.WorkerStore) *WorkerStore {
	return &WorkerStore{inner: inner}
}

func (s *WorkerStore) UpsertWorker(ctx context.Context, worker domain.Worker) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && worker.WorkspaceID == "" {
		worker.WorkspaceID = wsID
	}
	return s.inner.UpsertWorker(ctx, worker)
}

func (s *WorkerStore) ListWorkers(ctx context.Context, filters domain.WorkerFilters) ([]domain.Worker, error) {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && filters.WorkspaceID == "" {
		filters.WorkspaceID = wsID
	}
	return s.inner.ListWorkers(ctx, filters)
}

func (s *WorkerStore) ListWorkersByPoolIDs(ctx context.Context, poolIDs []string, technology domain.Technology) ([]domain.Worker, error) {
	return s.inner.ListWorkersByPoolIDs(ctx, poolIDs, technology)
}

func (s *WorkerStore) GetWorker(ctx context.Context, id string) (domain.Worker, error) {
	w, err := s.inner.GetWorker(ctx, id)
	if err != nil {
		return w, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && w.WorkspaceID != "" && w.WorkspaceID != wsID {
		return domain.Worker{}, store.ErrNotFound
	}
	return w, nil
}

// IncidentStore wraps a store.IncidentStore and injects workspace_id from context.
type IncidentStore struct {
	inner store.IncidentStore
}

// NewIncidentStore creates a workspace-scoped IncidentStore.
func NewIncidentStore(inner store.IncidentStore) *IncidentStore {
	return &IncidentStore{inner: inner}
}

func (s *IncidentStore) UpsertIncident(ctx context.Context, inc domain.Incident) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && inc.WorkspaceID == "" {
		inc.WorkspaceID = wsID
	}
	return s.inner.UpsertIncident(ctx, inc)
}

func (s *IncidentStore) ListIncidents(ctx context.Context, filters domain.IncidentFilters) ([]domain.Incident, error) {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && filters.WorkspaceID == "" {
		filters.WorkspaceID = wsID
	}
	return s.inner.ListIncidents(ctx, filters)
}

func (s *IncidentStore) GetIncident(ctx context.Context, id string) (domain.Incident, error) {
	inc, err := s.inner.GetIncident(ctx, id)
	if err != nil {
		return inc, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && inc.WorkspaceID != "" && inc.WorkspaceID != wsID {
		return domain.Incident{}, store.ErrNotFound
	}
	return inc, nil
}

// PolicyStore wraps a store.PolicyStore and injects workspace_id from context.
type PolicyStore struct {
	inner store.PolicyStore
}

// NewPolicyStore creates a workspace-scoped PolicyStore.
func NewPolicyStore(inner store.PolicyStore) *PolicyStore {
	return &PolicyStore{inner: inner}
}

func (s *PolicyStore) UpsertPolicy(ctx context.Context, policy domain.Policy) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && policy.WorkspaceID == "" {
		policy.WorkspaceID = wsID
	}
	return s.inner.UpsertPolicy(ctx, policy)
}

func (s *PolicyStore) ListPolicies(ctx context.Context) ([]domain.Policy, error) {
	policies, err := s.inner.ListPolicies(ctx)
	if err != nil {
		return nil, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID == "" || wsID == "default" {
		return policies, nil
	}
	var filtered []domain.Policy
	for _, p := range policies {
		if p.WorkspaceID == "" || p.WorkspaceID == wsID {
			filtered = append(filtered, p)
		}
	}
	return filtered, nil
}

// DeploymentStore wraps a store.DeploymentStore and injects workspace_id from context.
type DeploymentStore struct {
	inner store.DeploymentStore
}

// NewDeploymentStore creates a workspace-scoped DeploymentStore.
func NewDeploymentStore(inner store.DeploymentStore) *DeploymentStore {
	return &DeploymentStore{inner: inner}
}

func (s *DeploymentStore) UpsertDeployment(ctx context.Context, dep domain.Deployment) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && dep.WorkspaceID == "" {
		dep.WorkspaceID = wsID
	}
	return s.inner.UpsertDeployment(ctx, dep)
}

func (s *DeploymentStore) ListDeployments(ctx context.Context) ([]domain.Deployment, error) {
	deps, err := s.inner.ListDeployments(ctx)
	if err != nil {
		return nil, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID == "" || wsID == "default" {
		return deps, nil
	}
	var filtered []domain.Deployment
	for _, d := range deps {
		if d.WorkspaceID == "" || d.WorkspaceID == wsID {
			filtered = append(filtered, d)
		}
	}
	return filtered, nil
}

// AuditStore wraps a store.AuditStore and injects workspace_id from context.
type AuditStore struct {
	inner store.AuditStore
}

// NewAuditStore creates a workspace-scoped AuditStore.
func NewAuditStore(inner store.AuditStore) *AuditStore {
	return &AuditStore{inner: inner}
}

func (s *AuditStore) AppendAuditEntry(ctx context.Context, entry domain.AuditEntry) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && entry.WorkspaceID == "" {
		entry.WorkspaceID = wsID
	}
	return s.inner.AppendAuditEntry(ctx, entry)
}

func (s *AuditStore) ListAuditEntries(ctx context.Context) ([]domain.AuditEntry, error) {
	entries, err := s.inner.ListAuditEntries(ctx)
	if err != nil {
		return nil, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID == "" || wsID == "default" {
		return entries, nil
	}
	var filtered []domain.AuditEntry
	for _, e := range entries {
		if e.WorkspaceID == "" || e.WorkspaceID == wsID {
			filtered = append(filtered, e)
		}
	}
	return filtered, nil
}

func (s *AuditStore) ListAuditEntriesFiltered(ctx context.Context, targetType, targetID string, limit int) ([]domain.AuditEntry, error) {
	return s.inner.ListAuditEntriesFiltered(ctx, targetType, targetID, limit)
}

// SLOStore wraps a store.SLOStore and injects workspace_id from context.
type SLOStore struct {
	inner store.SLOStore
}

// NewSLOStore creates a workspace-scoped SLOStore.
func NewSLOStore(inner store.SLOStore) *SLOStore {
	return &SLOStore{inner: inner}
}

func (s *SLOStore) UpsertSLO(ctx context.Context, slo domain.SLO) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && slo.WorkspaceID == "" {
		slo.WorkspaceID = wsID
	}
	return s.inner.UpsertSLO(ctx, slo)
}

func (s *SLOStore) GetSLO(ctx context.Context, id string) (domain.SLO, error) {
	slo, err := s.inner.GetSLO(ctx, id)
	if err != nil {
		return slo, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && slo.WorkspaceID != "" && slo.WorkspaceID != wsID {
		return domain.SLO{}, store.ErrNotFound
	}
	return slo, nil
}

func (s *SLOStore) ListSLOs(ctx context.Context) ([]domain.SLO, error) {
	slos, err := s.inner.ListSLOs(ctx)
	if err != nil {
		return nil, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID == "" || wsID == "default" {
		return slos, nil
	}
	var filtered []domain.SLO
	for _, slo := range slos {
		if slo.WorkspaceID == "" || slo.WorkspaceID == wsID {
			filtered = append(filtered, slo)
		}
	}
	return filtered, nil
}

func (s *SLOStore) DeleteSLO(ctx context.Context, id string) error {
	// Verify workspace access before deletion
	if _, err := s.GetSLO(ctx, id); err != nil {
		return err
	}
	return s.inner.DeleteSLO(ctx, id)
}

// MaintenanceWindowStore wraps a store.MaintenanceWindowStore.
type MaintenanceWindowStore struct {
	inner store.MaintenanceWindowStore
}

// NewMaintenanceWindowStore creates a workspace-scoped MaintenanceWindowStore.
func NewMaintenanceWindowStore(inner store.MaintenanceWindowStore) *MaintenanceWindowStore {
	return &MaintenanceWindowStore{inner: inner}
}

func (s *MaintenanceWindowStore) UpsertMaintenanceWindow(ctx context.Context, mw domain.MaintenanceWindow) error {
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && mw.WorkspaceID == "" {
		mw.WorkspaceID = wsID
	}
	return s.inner.UpsertMaintenanceWindow(ctx, mw)
}

func (s *MaintenanceWindowStore) GetMaintenanceWindow(ctx context.Context, id string) (domain.MaintenanceWindow, error) {
	mw, err := s.inner.GetMaintenanceWindow(ctx, id)
	if err != nil {
		return mw, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID != "" && wsID != "default" && mw.WorkspaceID != "" && mw.WorkspaceID != wsID {
		return domain.MaintenanceWindow{}, store.ErrNotFound
	}
	return mw, nil
}

func (s *MaintenanceWindowStore) ListMaintenanceWindows(ctx context.Context) ([]domain.MaintenanceWindow, error) {
	windows, err := s.inner.ListMaintenanceWindows(ctx)
	if err != nil {
		return nil, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID == "" || wsID == "default" {
		return windows, nil
	}
	var filtered []domain.MaintenanceWindow
	for _, w := range windows {
		if w.WorkspaceID == "" || w.WorkspaceID == wsID {
			filtered = append(filtered, w)
		}
	}
	return filtered, nil
}

func (s *MaintenanceWindowStore) DeleteMaintenanceWindow(ctx context.Context, id string) error {
	if _, err := s.GetMaintenanceWindow(ctx, id); err != nil {
		return err
	}
	return s.inner.DeleteMaintenanceWindow(ctx, id)
}

func (s *MaintenanceWindowStore) ListActiveWindows(ctx context.Context, now time.Time) ([]domain.MaintenanceWindow, error) {
	windows, err := s.inner.ListActiveWindows(ctx, now)
	if err != nil {
		return nil, err
	}
	wsID, _ := tenant.FromContext(ctx)
	if wsID == "" || wsID == "default" {
		return windows, nil
	}
	var filtered []domain.MaintenanceWindow
	for _, w := range windows {
		if w.WorkspaceID == "" || w.WorkspaceID == wsID {
			filtered = append(filtered, w)
		}
	}
	return filtered, nil
}
