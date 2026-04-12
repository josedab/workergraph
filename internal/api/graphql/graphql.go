package graphql

import (
	"math"
	"net/http"
	"sort"
	"time"

	gql "github.com/graphql-go/graphql"
	gqlhandler "github.com/graphql-go/handler"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

type Server struct {
	queues    store.QueueStore
	jobs      store.JobStore
	attempts  store.AttemptStore
	workers   store.WorkerStore
	pools     store.WorkerPoolStore
	incidents store.IncidentStore
	policies  store.PolicyStore
	owners    store.OwnerStore
}

func NewServer(
	queues store.QueueStore,
	jobs store.JobStore,
	attempts store.AttemptStore,
	workers store.WorkerStore,
	pools store.WorkerPoolStore,
	incidents store.IncidentStore,
	policies store.PolicyStore,
	owners store.OwnerStore,
) *Server {
	return &Server{
		queues:    queues,
		jobs:      jobs,
		attempts:  attempts,
		workers:   workers,
		pools:     pools,
		incidents: incidents,
		policies:  policies,
		owners:    owners,
	}
}

func (s *Server) Handler() http.Handler {
	schema, err := s.schema()
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		})
	}

	return gqlhandler.New(&gqlhandler.Config{Schema: &schema, Pretty: true, GraphiQL: true})
}

func (s *Server) schema() (gql.Schema, error) {
	ownerType := gql.NewObject(gql.ObjectConfig{
		Name: "Owner",
		Fields: gql.Fields{
			"id":           {Type: gql.String, Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.ID })},
			"teamName":     {Type: gql.String, Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.TeamName })},
			"slackChannel": {Type: gql.String, Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.SlackChannel })},
		},
	})

	workerType := gql.NewObject(gql.ObjectConfig{
		Name: "Worker",
		Fields: gql.Fields{
			"id":         {Type: gql.String, Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.ID })},
			"poolID":     {Type: gql.String, Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.PoolID })},
			"technology": {Type: gql.String, Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return string(worker.Technology) })},
			"host":       {Type: gql.String, Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Host })},
			"region":     {Type: gql.String, Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Region })},
			"status":     {Type: gql.String, Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return string(worker.Status) })},
			"occupancy":  {Type: gql.Float, Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Occupancy })},
		},
	})

	attemptType := gql.NewObject(gql.ObjectConfig{
		Name: "Attempt",
		Fields: gql.Fields{
			"id":            {Type: gql.String, Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.ID })},
			"jobID":         {Type: gql.String, Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.JobID })},
			"workerID":      {Type: gql.String, Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.WorkerID })},
			"number":        {Type: gql.Int, Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.Number })},
			"status":        {Type: gql.String, Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return string(attempt.Status) })},
			"failureReason": {Type: gql.String, Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.FailureReason })},
		},
	})

	queueType := gql.NewObject(gql.ObjectConfig{
		Name: "Queue",
		Fields: gql.FieldsThunk(func() gql.Fields {
			return gql.Fields{
				"id":              {Type: gql.String, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.ID })},
				"name":            {Type: gql.String, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.Name })},
				"technology":      {Type: gql.String, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return string(queue.Technology) })},
				"environment":     {Type: gql.String, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.Environment })},
				"status":          {Type: gql.String, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return string(queue.Status) })},
				"riskScore":       {Type: gql.Int, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return int(math.Round(queue.RiskScore)) })},
				"backlogDepth":    {Type: gql.Int, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.BacklogDepth })},
				"retryRate":       {Type: gql.Float, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.RetryRate })},
				"drainETASeconds": {Type: gql.Int, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.DrainETASeconds })},
				"ownerID":         {Type: gql.String, Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.OwnerID })},
				"owner":           {Type: ownerType, Resolve: s.resolveQueueOwner},
				"workers":         {Type: gql.NewList(workerType), Resolve: s.resolveQueueWorkers},
			}
		}),
	})

	jobType := gql.NewObject(gql.ObjectConfig{
		Name: "Job",
		Fields: gql.FieldsThunk(func() gql.Fields {
			return gql.Fields{
				"id":                    {Type: gql.String, Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.ID })},
				"queueID":               {Type: gql.String, Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.QueueID })},
				"jobType":               {Type: gql.String, Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.JobType })},
				"status":                {Type: gql.String, Resolve: fieldResolver(jobValue, func(job domain.Job) any { return string(job.Status) })},
				"correlationID":         {Type: gql.String, Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.CorrelationID })},
				"payloadClassification": {Type: gql.String, Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.PayloadClassification })},
				"attempts":              {Type: gql.NewList(attemptType), Resolve: s.resolveJobAttempts},
			}
		}),
	})

	incidentType := gql.NewObject(gql.ObjectConfig{
		Name: "Incident",
		Fields: gql.Fields{
			"id":          {Type: gql.String, Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.ID })},
			"type":        {Type: gql.String, Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.IncType) })},
			"severity":    {Type: gql.String, Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.Severity) })},
			"status":      {Type: gql.String, Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.Status) })},
			"queueIDs":    {Type: gql.NewList(gql.String), Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.QueueIDs })},
			"firstSeenAt": {Type: gql.String, Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.FirstSeenAt.Format(time.RFC3339) })},
		},
	})

	policyType := gql.NewObject(gql.ObjectConfig{
		Name: "Policy",
		Fields: gql.Fields{
			"id":           {Type: gql.String, Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.ID })},
			"actionType":   {Type: gql.String, Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.ActionType })},
			"scope":        {Type: gql.String, Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.Scope })},
			"approvalMode": {Type: gql.String, Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return string(policy.ApprovalMode) })},
		},
	})

	queryType := gql.NewObject(gql.ObjectConfig{
		Name: "Query",
		Fields: gql.Fields{
			"queues": {
				Type:    gql.NewList(queueType),
				Args:    gql.FieldConfigArgument{"environment": {Type: gql.String}, "status": {Type: gql.String}, "riskLevel": {Type: gql.String}},
				Resolve: s.resolveQueues,
			},
			"queue": {
				Type:    queueType,
				Args:    gql.FieldConfigArgument{"id": {Type: gql.NewNonNull(gql.String)}},
				Resolve: s.resolveQueue,
			},
			"jobs": {
				Type:    gql.NewList(jobType),
				Args:    gql.FieldConfigArgument{"queueID": {Type: gql.String}, "status": {Type: gql.String}},
				Resolve: s.resolveJobs,
			},
			"job": {
				Type:    jobType,
				Args:    gql.FieldConfigArgument{"id": {Type: gql.NewNonNull(gql.String)}},
				Resolve: s.resolveJob,
			},
			"workers": {
				Type:    gql.NewList(workerType),
				Args:    gql.FieldConfigArgument{"poolID": {Type: gql.String}, "status": {Type: gql.String}},
				Resolve: s.resolveWorkers,
			},
			"incidents": {
				Type:    gql.NewList(incidentType),
				Args:    gql.FieldConfigArgument{"status": {Type: gql.String}, "severity": {Type: gql.String}},
				Resolve: s.resolveIncidents,
			},
			"policies": {Type: gql.NewList(policyType), Resolve: s.resolvePolicies},
		},
	})

	return gql.NewSchema(gql.SchemaConfig{Query: queryType})
}

func (s *Server) resolveQueues(p gql.ResolveParams) (any, error) {
	filters := domain.QueueFilters{}
	if environment, ok := p.Args["environment"].(string); ok {
		filters.Environment = environment
	}
	if status, ok := p.Args["status"].(string); ok {
		filters.Status = domain.QueueStatus(status)
	}
	if riskLevel, ok := p.Args["riskLevel"].(string); ok {
		filters.RiskLevel = domain.RiskLevel(riskLevel)
	}
	items, err := s.queues.ListQueues(p.Context, filters)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domain.Queue{}, nil
	}
	return items, nil
}

func (s *Server) resolveQueue(p gql.ResolveParams) (any, error) {
	id, _ := p.Args["id"].(string)
	return s.queues.GetQueue(p.Context, id)
}

func (s *Server) resolveJobs(p gql.ResolveParams) (any, error) {
	filters := domain.JobFilters{}
	if queueID, ok := p.Args["queueID"].(string); ok {
		filters.QueueID = queueID
	}
	if status, ok := p.Args["status"].(string); ok {
		filters.Status = domain.JobStatus(status)
	}
	items, err := s.jobs.ListJobs(p.Context, filters)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domain.Job{}, nil
	}
	return items, nil
}

func (s *Server) resolveJob(p gql.ResolveParams) (any, error) {
	id, _ := p.Args["id"].(string)
	return s.jobs.GetJob(p.Context, id)
}

func (s *Server) resolveWorkers(p gql.ResolveParams) (any, error) {
	filters := domain.WorkerFilters{}
	if poolID, ok := p.Args["poolID"].(string); ok {
		filters.PoolID = poolID
	}
	if status, ok := p.Args["status"].(string); ok {
		filters.Status = domain.WorkerStatus(status)
	}
	items, err := s.workers.ListWorkers(p.Context, filters)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domain.Worker{}, nil
	}
	return items, nil
}

func (s *Server) resolveIncidents(p gql.ResolveParams) (any, error) {
	filters := domain.IncidentFilters{}
	if status, ok := p.Args["status"].(string); ok {
		filters.Status = domain.IncidentStatus(status)
	}
	if severity, ok := p.Args["severity"].(string); ok {
		filters.Severity = domain.IncidentSeverity(severity)
	}
	items, err := s.incidents.ListIncidents(p.Context, filters)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domain.Incident{}, nil
	}
	return items, nil
}

func (s *Server) resolvePolicies(p gql.ResolveParams) (any, error) {
	policies, err := s.policies.ListPolicies(p.Context)
	if err != nil {
		return nil, err
	}
	if policies == nil {
		return []domain.Policy{}, nil
	}
	return policies, nil
}

func (s *Server) resolveQueueOwner(p gql.ResolveParams) (any, error) {
	queue, ok := queueValue(p.Source)
	if !ok || queue.OwnerID == "" || s.owners == nil {
		return nil, nil
	}
	owners, err := s.owners.ListOwners(p.Context)
	if err != nil {
		return nil, err
	}
	for _, owner := range owners {
		if owner.ID == queue.OwnerID {
			return owner, nil
		}
	}
	return nil, nil
}

func (s *Server) resolveQueueWorkers(p gql.ResolveParams) (any, error) {
	queue, ok := queueValue(p.Source)
	if !ok || s.workers == nil {
		return []domain.Worker{}, nil
	}

	matchedPoolIDs := make([]string, 0)
	if s.pools != nil {
		pools, err := s.pools.ListWorkerPools(p.Context)
		if err != nil {
			return nil, err
		}
		for _, pool := range pools {
			if pool.Technology != queue.Technology {
				continue
			}
			if queue.Environment != "" && pool.Environment != queue.Environment {
				continue
			}
			matchedPoolIDs = append(matchedPoolIDs, pool.ID)
		}
	}

	if len(matchedPoolIDs) == 0 {
		workers, err := s.workers.ListWorkers(p.Context, domain.WorkerFilters{Technology: queue.Technology})
		if err != nil {
			return nil, err
		}
		if workers == nil {
			return []domain.Worker{}, nil
		}
		return workers, nil
	}

	workersByID := make(map[string]domain.Worker)
	for _, poolID := range matchedPoolIDs {
		items, err := s.workers.ListWorkers(p.Context, domain.WorkerFilters{PoolID: poolID, Technology: queue.Technology})
		if err != nil {
			return nil, err
		}
		for _, worker := range items {
			workersByID[worker.ID] = worker
		}
	}

	workers := make([]domain.Worker, 0, len(workersByID))
	for _, worker := range workersByID {
		workers = append(workers, worker)
	}
	sort.Slice(workers, func(i, j int) bool { return workers[i].ID < workers[j].ID })
	return workers, nil
}

func (s *Server) resolveJobAttempts(p gql.ResolveParams) (any, error) {
	job, ok := jobValue(p.Source)
	if !ok || s.attempts == nil {
		return []domain.Attempt{}, nil
	}
	items, err := s.attempts.ListAttempts(p.Context, domain.JobFilters{})
	if err != nil {
		return nil, err
	}
	attempts := make([]domain.Attempt, 0)
	for _, attempt := range items {
		if attempt.JobID == job.ID {
			attempts = append(attempts, attempt)
		}
	}
	if attempts == nil {
		return []domain.Attempt{}, nil
	}
	sort.Slice(attempts, func(i, j int) bool {
		if attempts[i].Number == attempts[j].Number {
			return attempts[i].ID < attempts[j].ID
		}
		return attempts[i].Number < attempts[j].Number
	})
	return attempts, nil
}

func fieldResolver[T any](extract func(any) (T, bool), value func(T) any) gql.FieldResolveFn {
	return func(p gql.ResolveParams) (any, error) {
		item, ok := extract(p.Source)
		if !ok {
			return nil, nil
		}
		return value(item), nil
	}
}

func queueValue(source any) (domain.Queue, bool) {
	switch value := source.(type) {
	case domain.Queue:
		return value, true
	case *domain.Queue:
		if value == nil {
			return domain.Queue{}, false
		}
		return *value, true
	default:
		return domain.Queue{}, false
	}
}

func jobValue(source any) (domain.Job, bool) {
	switch value := source.(type) {
	case domain.Job:
		return value, true
	case *domain.Job:
		if value == nil {
			return domain.Job{}, false
		}
		return *value, true
	default:
		return domain.Job{}, false
	}
}

func attemptValue(source any) (domain.Attempt, bool) {
	switch value := source.(type) {
	case domain.Attempt:
		return value, true
	case *domain.Attempt:
		if value == nil {
			return domain.Attempt{}, false
		}
		return *value, true
	default:
		return domain.Attempt{}, false
	}
}

func workerValue(source any) (domain.Worker, bool) {
	switch value := source.(type) {
	case domain.Worker:
		return value, true
	case *domain.Worker:
		if value == nil {
			return domain.Worker{}, false
		}
		return *value, true
	default:
		return domain.Worker{}, false
	}
}

func incidentValue(source any) (domain.Incident, bool) {
	switch value := source.(type) {
	case domain.Incident:
		return value, true
	case *domain.Incident:
		if value == nil {
			return domain.Incident{}, false
		}
		return *value, true
	default:
		return domain.Incident{}, false
	}
}

func ownerValue(source any) (domain.Owner, bool) {
	switch value := source.(type) {
	case domain.Owner:
		return value, true
	case *domain.Owner:
		if value == nil {
			return domain.Owner{}, false
		}
		return *value, true
	default:
		return domain.Owner{}, false
	}
}

func policyValue(source any) (domain.Policy, bool) {
	switch value := source.(type) {
	case domain.Policy:
		return value, true
	case *domain.Policy:
		if value == nil {
			return domain.Policy{}, false
		}
		return *value, true
	default:
		return domain.Policy{}, false
	}
}
