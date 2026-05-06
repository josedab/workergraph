// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package memory implements in-memory storage backends for all WorkerGraph entity stores.
package memory

import (
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

// Store is an in-memory implementation of all store interfaces.
// Each entity type has its own RWMutex so unrelated operations don't block each other.
// When multiple locks are needed, acquire in alphabetical order to prevent deadlocks.
type Store struct {
	muQueues             sync.RWMutex
	muJobs               sync.RWMutex
	muAttempts           sync.RWMutex
	muWorkers            sync.RWMutex
	muPools              sync.RWMutex
	muIncidents          sync.RWMutex
	muPolicies           sync.RWMutex
	muRemediations       sync.RWMutex
	muResolutionStates   sync.RWMutex
	muDeployments        sync.RWMutex
	muOwners             sync.RWMutex
	muAudit              sync.RWMutex
	muSlos               sync.RWMutex
	muMaintenanceWindows sync.RWMutex
	queues               map[string]domain.Queue
	jobs                 map[string]domain.Job
	attempts             map[string]domain.Attempt
	workers              map[string]domain.Worker
	pools                map[string]domain.WorkerPool
	incidents            map[string]domain.Incident
	policies             map[string]domain.Policy
	remediations         map[string]domain.RemediationPlan
	resolutionStates     map[string]storepkg.ResolutionStateRecord
	deployments          map[string]domain.Deployment
	owners               map[string]domain.Owner
	audit                []domain.AuditEntry
	slos                 map[string]domain.SLO
	maintenanceWindows   map[string]domain.MaintenanceWindow
}

var (
	_ storepkg.QueueStore           = (*Store)(nil)
	_ storepkg.JobStore             = (*Store)(nil)
	_ storepkg.AttemptStore         = (*Store)(nil)
	_ storepkg.WorkerStore          = (*Store)(nil)
	_ storepkg.WorkerPoolStore      = (*Store)(nil)
	_ storepkg.IncidentStore        = (*Store)(nil)
	_ storepkg.PolicyStore          = (*Store)(nil)
	_ storepkg.RemediationStore     = (*Store)(nil)
	_ storepkg.ResolutionStateStore = (*Store)(nil)
	_ storepkg.DeploymentStore      = (*Store)(nil)
	_ storepkg.OwnerStore           = (*Store)(nil)
	_ storepkg.AuditStore           = (*Store)(nil)
	_ storepkg.GraphStore           = (*Store)(nil)
)

// NewStore creates a new in-memory Store with empty collections.
func NewStore() *Store {
	return &Store{
		queues:             make(map[string]domain.Queue),
		jobs:               make(map[string]domain.Job),
		attempts:           make(map[string]domain.Attempt),
		workers:            make(map[string]domain.Worker),
		pools:              make(map[string]domain.WorkerPool),
		incidents:          make(map[string]domain.Incident),
		policies:           make(map[string]domain.Policy),
		remediations:       make(map[string]domain.RemediationPlan),
		resolutionStates:   make(map[string]storepkg.ResolutionStateRecord),
		deployments:        make(map[string]domain.Deployment),
		owners:             make(map[string]domain.Owner),
		audit:              make([]domain.AuditEntry, 0),
		slos:               make(map[string]domain.SLO),
		maintenanceWindows: make(map[string]domain.MaintenanceWindow),
	}
}

func (s *Store) Queues() storepkg.QueueStore                     { return s }
func (s *Store) Jobs() storepkg.JobStore                         { return s }
func (s *Store) Attempts() storepkg.AttemptStore                 { return s }
func (s *Store) Workers() storepkg.WorkerStore                   { return s }
func (s *Store) WorkerPools() storepkg.WorkerPoolStore           { return s }
func (s *Store) Incidents() storepkg.IncidentStore               { return s }
func (s *Store) Policies() storepkg.PolicyStore                  { return s }
func (s *Store) Remediations() storepkg.RemediationStore         { return s }
func (s *Store) ResolutionStates() storepkg.ResolutionStateStore { return s }
func (s *Store) Deployments() storepkg.DeploymentStore           { return s }
func (s *Store) Owners() storepkg.OwnerStore                     { return s }
func (s *Store) Audit() storepkg.AuditStore                      { return s }
func (s *Store) Graph() storepkg.GraphStore                      { return s }

// Shared helpers

func nowUTC() time.Time { return time.Now().UTC() }

func applyLimitOffset[T any](items []T, offset, limit int) []T {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return []T{}
	}
	items = items[offset:]
	if limit > 0 && limit < len(items) {
		return items[:limit]
	}
	return items
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func firstTechnology(values ...domain.Technology) domain.Technology {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return domain.TechnologyGeneric
}

func contains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}
