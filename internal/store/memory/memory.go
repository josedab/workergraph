package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

type Store struct {
	mu           sync.RWMutex
	queues       map[string]domain.Queue
	jobs         map[string]domain.Job
	attempts     map[string]domain.Attempt
	workers      map[string]domain.Worker
	pools        map[string]domain.WorkerPool
	incidents    map[string]domain.Incident
	policies     map[string]domain.Policy
	remediations map[string]domain.RemediationPlan
	deployments  map[string]domain.Deployment
	owners       map[string]domain.Owner
	audit        []domain.AuditEntry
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

func NewStore() *Store {
	return &Store{
		queues:       make(map[string]domain.Queue),
		jobs:         make(map[string]domain.Job),
		attempts:     make(map[string]domain.Attempt),
		workers:      make(map[string]domain.Worker),
		pools:        make(map[string]domain.WorkerPool),
		incidents:    make(map[string]domain.Incident),
		policies:     make(map[string]domain.Policy),
		remediations: make(map[string]domain.RemediationPlan),
		deployments:  make(map[string]domain.Deployment),
		owners:       make(map[string]domain.Owner),
		audit:        make([]domain.AuditEntry, 0),
	}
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

func (s *Store) UpsertQueue(ctx context.Context, queue domain.Queue) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	if existing, ok := s.queues[queue.ID]; ok && !existing.CreatedAt.IsZero() {
		queue.CreatedAt = existing.CreatedAt
	}
	if queue.CreatedAt.IsZero() {
		queue.CreatedAt = now
	}
	queue.UpdatedAt = now
	s.queues[queue.ID] = cloneQueue(queue)
	return nil
}

func (s *Store) ListQueues(ctx context.Context, filters domain.QueueFilters) ([]domain.Queue, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Queue, 0, len(s.queues))
	for _, queue := range s.queues {
		if filters.Environment != "" && queue.Environment != filters.Environment {
			continue
		}
		if filters.Status != "" && queue.Status != filters.Status {
			continue
		}
		if filters.OwnerID != "" && queue.OwnerID != filters.OwnerID {
			continue
		}
		if filters.Technology != "" && queue.Technology != filters.Technology {
			continue
		}
		if filters.RiskLevel != "" && queueRiskLevel(queue.RiskScore) != filters.RiskLevel {
			continue
		}
		items = append(items, cloneQueue(queue))
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetQueue(ctx context.Context, id string) (domain.Queue, error) {
	if err := ctx.Err(); err != nil {
		return domain.Queue{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	queue, ok := s.queues[id]
	if !ok {
		return domain.Queue{}, storepkg.ErrNotFound
	}
	return cloneQueue(queue), nil
}

func (s *Store) UpsertJob(ctx context.Context, job domain.Job) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	if existing, ok := s.jobs[job.ID]; ok && !existing.CreatedAt.IsZero() {
		job.CreatedAt = existing.CreatedAt
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = now
	}
	job.UpdatedAt = now
	s.jobs[job.ID] = job
	return nil
}

func (s *Store) ListJobs(ctx context.Context, filters domain.JobFilters) ([]domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Job, 0, len(s.jobs))
	for _, job := range s.jobs {
		if filters.QueueID != "" && job.QueueID != filters.QueueID {
			continue
		}
		if filters.Status != "" && job.Status != filters.Status {
			continue
		}
		if filters.JobType != "" && job.JobType != filters.JobType {
			continue
		}
		if filters.CorrelationID != "" && job.CorrelationID != filters.CorrelationID {
			continue
		}
		items = append(items, job)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetJob(ctx context.Context, id string) (domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return domain.Job{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	job, ok := s.jobs[id]
	if !ok {
		return domain.Job{}, storepkg.ErrNotFound
	}
	return job, nil
}

func (s *Store) UpsertAttempt(ctx context.Context, attempt domain.Attempt) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.attempts[attempt.ID] = attempt
	return nil
}

func (s *Store) ListAttempts(ctx context.Context, filters domain.JobFilters) ([]domain.Attempt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Attempt, 0, len(s.attempts))
	for _, attempt := range s.attempts {
		if filters.JobID != "" && attempt.JobID != filters.JobID {
			continue
		}
		job, ok := s.jobs[attempt.JobID]
		if filters.QueueID != "" && (!ok || job.QueueID != filters.QueueID) {
			continue
		}
		if filters.Status != "" && ok && job.Status != filters.Status {
			continue
		}
		items = append(items, attempt)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Number == items[j].Number {
			return items[i].ID < items[j].ID
		}
		return items[i].Number < items[j].Number
	})
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetAttempt(ctx context.Context, id string) (domain.Attempt, error) {
	if err := ctx.Err(); err != nil {
		return domain.Attempt{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	attempt, ok := s.attempts[id]
	if !ok {
		return domain.Attempt{}, storepkg.ErrNotFound
	}
	return attempt, nil
}

func (s *Store) UpsertWorker(ctx context.Context, worker domain.Worker) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if worker.LastHeartbeatAt.IsZero() {
		worker.LastHeartbeatAt = time.Now().UTC()
	}
	s.workers[worker.ID] = worker

	if worker.PoolID != "" {
		pool := s.pools[worker.PoolID]
		pool.ID = worker.PoolID
		pool.WorkspaceID = worker.WorkspaceID
		pool.Service = firstNonEmpty(pool.Service, worker.PoolID)
		pool.Technology = firstTechnology(pool.Technology, worker.Technology)
		pool.Environment = firstNonEmpty(pool.Environment, "demo")
		pool.Region = firstNonEmpty(pool.Region, worker.Region)
		pool.Status = poolStatusFromWorkers(worker.PoolID, s.workers)
		pool.ActualCapacity = workerCount(worker.PoolID, s.workers)
		if pool.DesiredCapacity == 0 {
			pool.DesiredCapacity = pool.ActualCapacity
		}
		s.pools[worker.PoolID] = pool
	}
	return nil
}

func (s *Store) ListWorkers(ctx context.Context, filters domain.WorkerFilters) ([]domain.Worker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Worker, 0, len(s.workers))
	for _, worker := range s.workers {
		if filters.PoolID != "" && worker.PoolID != filters.PoolID {
			continue
		}
		if filters.Status != "" && worker.Status != filters.Status {
			continue
		}
		if filters.Region != "" && worker.Region != filters.Region {
			continue
		}
		if filters.Technology != "" && worker.Technology != filters.Technology {
			continue
		}
		items = append(items, worker)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetWorker(ctx context.Context, id string) (domain.Worker, error) {
	if err := ctx.Err(); err != nil {
		return domain.Worker{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	worker, ok := s.workers[id]
	if !ok {
		return domain.Worker{}, storepkg.ErrNotFound
	}
	return worker, nil
}

func (s *Store) UpsertWorkerPool(ctx context.Context, pool domain.WorkerPool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.pools[pool.ID] = pool
	return nil
}

func (s *Store) ListWorkerPools(ctx context.Context) ([]domain.WorkerPool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.WorkerPool, 0, len(s.pools))
	for _, pool := range s.pools {
		items = append(items, pool)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (s *Store) GetWorkerPool(ctx context.Context, id string) (domain.WorkerPool, error) {
	if err := ctx.Err(); err != nil {
		return domain.WorkerPool{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	pool, ok := s.pools[id]
	if !ok {
		return domain.WorkerPool{}, storepkg.ErrNotFound
	}
	return pool, nil
}

func (s *Store) UpsertIncident(ctx context.Context, incident domain.Incident) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.incidents[incident.ID] = incident
	return nil
}

func (s *Store) ListIncidents(ctx context.Context, filters domain.IncidentFilters) ([]domain.Incident, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Incident, 0, len(s.incidents))
	for _, incident := range s.incidents {
		if filters.Status != "" && incident.Status != filters.Status {
			continue
		}
		if filters.Severity != "" && incident.Severity != filters.Severity {
			continue
		}
		if filters.QueueID != "" && !contains(incident.QueueIDs, filters.QueueID) {
			continue
		}
		items = append(items, incident)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].FirstSeenAt.Equal(items[j].FirstSeenAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].FirstSeenAt.After(items[j].FirstSeenAt)
	})
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetIncident(ctx context.Context, id string) (domain.Incident, error) {
	if err := ctx.Err(); err != nil {
		return domain.Incident{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	incident, ok := s.incidents[id]
	if !ok {
		return domain.Incident{}, storepkg.ErrNotFound
	}
	return incident, nil
}

func (s *Store) UpsertPolicy(ctx context.Context, policy domain.Policy) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.policies[policy.ID] = policy
	return nil
}

func (s *Store) ListPolicies(ctx context.Context) ([]domain.Policy, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Policy, 0, len(s.policies))
	for _, policy := range s.policies {
		items = append(items, policy)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (s *Store) UpsertRemediationPlan(ctx context.Context, plan domain.RemediationPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.remediations[plan.ID] = plan
	return nil
}

func (s *Store) ListRemediationPlans(ctx context.Context) ([]domain.RemediationPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.RemediationPlan, 0, len(s.remediations))
	for _, plan := range s.remediations {
		items = append(items, plan)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

func (s *Store) UpsertDeployment(ctx context.Context, deployment domain.Deployment) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.deployments[deployment.ID] = deployment
	return nil
}

func (s *Store) ListDeployments(ctx context.Context) ([]domain.Deployment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Deployment, 0, len(s.deployments))
	for _, deployment := range s.deployments {
		items = append(items, deployment)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].DeployedAt.Equal(items[j].DeployedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].DeployedAt.After(items[j].DeployedAt)
	})
	return items, nil
}

func (s *Store) UpsertOwner(ctx context.Context, owner domain.Owner) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.owners[owner.ID] = owner
	return nil
}

func (s *Store) ListOwners(ctx context.Context) ([]domain.Owner, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Owner, 0, len(s.owners))
	for _, owner := range s.owners {
		items = append(items, owner)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (s *Store) GetOwner(ctx context.Context, id string) (domain.Owner, error) {
	if err := ctx.Err(); err != nil {
		return domain.Owner{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	owner, ok := s.owners[id]
	if !ok {
		return domain.Owner{}, storepkg.ErrNotFound
	}
	return owner, nil
}

const maxAuditEntries = 10000

func (s *Store) AppendAuditEntry(ctx context.Context, entry domain.AuditEntry) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.audit = append(s.audit, entry)
	if len(s.audit) > maxAuditEntries {
		s.audit = s.audit[len(s.audit)-maxAuditEntries:]
	}
	return nil
}

func (s *Store) ListAuditEntries(ctx context.Context) ([]domain.AuditEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	entries := append([]domain.AuditEntry(nil), s.audit...)
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].CreatedAt.Equal(entries[j].CreatedAt) {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].CreatedAt.After(entries[j].CreatedAt)
	})
	return entries, nil
}

func (s *Store) QueryGraph(ctx context.Context, query domain.GraphQuery) (domain.GraphResponse, error) {
	if err := ctx.Err(); err != nil {
		return domain.GraphResponse{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	response := domain.GraphResponse{}
	for _, queue := range s.queues {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "queue", ID: queue.ID, Attributes: map[string]interface{}{"name": queue.Name, "status": queue.Status}})
	}
	for _, job := range s.jobs {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "job", ID: job.ID, Attributes: map[string]interface{}{"status": job.Status, "job_type": job.JobType}})
		response.Edges = append(response.Edges, domain.GraphEdge{Type: "queue_has_job", From: job.QueueID, To: job.ID})
	}
	for _, attempt := range s.attempts {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "attempt", ID: attempt.ID, Attributes: map[string]interface{}{"status": attempt.Status, "number": attempt.Number}})
		response.Edges = append(response.Edges, domain.GraphEdge{Type: "job_has_attempt", From: attempt.JobID, To: attempt.ID})
		if attempt.WorkerID != "" {
			response.Edges = append(response.Edges, domain.GraphEdge{Type: "attempt_ran_on", From: attempt.ID, To: attempt.WorkerID})
		}
	}
	for _, worker := range s.workers {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "worker", ID: worker.ID, Attributes: map[string]interface{}{"status": worker.Status, "pool_id": worker.PoolID}})
		if worker.PoolID != "" {
			response.Edges = append(response.Edges, domain.GraphEdge{Type: "pool_has_worker", From: worker.PoolID, To: worker.ID})
		}
	}
	for _, pool := range s.pools {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "worker_pool", ID: pool.ID, Attributes: map[string]interface{}{"status": pool.Status, "service": pool.Service}})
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

func queueRiskLevel(score float64) domain.RiskLevel {
	switch {
	case score >= 0.9:
		return domain.RiskLevelCritical
	case score >= 0.7:
		return domain.RiskLevelHigh
	case score >= 0.4:
		return domain.RiskLevelMedium
	default:
		return domain.RiskLevelLow
	}
}

func poolStatusFromWorkers(poolID string, workers map[string]domain.Worker) domain.WorkerPoolStatus {
	status := domain.WorkerPoolStatusHealthy
	offline := 0
	count := 0
	for _, worker := range workers {
		if worker.PoolID != poolID {
			continue
		}
		count++
		if worker.Status == domain.WorkerStatusOffline {
			offline++
		}
	}
	if count == 0 {
		return domain.WorkerPoolStatusOffline
	}
	if offline == count {
		return domain.WorkerPoolStatusOffline
	}
	if offline > 0 {
		status = domain.WorkerPoolStatusDegraded
	}
	return status
}

func workerCount(poolID string, workers map[string]domain.Worker) int {
	count := 0
	for _, worker := range workers {
		if worker.PoolID == poolID {
			count++
		}
	}
	return count
}

func cloneQueue(queue domain.Queue) domain.Queue {
	queue.PolicyIDs = append([]string(nil), queue.PolicyIDs...)
	if queue.SourceMetadata != nil {
		metadata := make(map[string]interface{}, len(queue.SourceMetadata))
		for key, value := range queue.SourceMetadata {
			metadata[key] = value
		}
		queue.SourceMetadata = metadata
	}
	return queue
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
