package graphql

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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
	devMode   bool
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
	opts ...Option,
) *Server {
	s := &Server{
		queues:    queues,
		jobs:      jobs,
		attempts:  attempts,
		workers:   workers,
		pools:     pools,
		incidents: incidents,
		policies:  policies,
		owners:    owners,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Option configures the GraphQL server.
type Option func(*Server)

// WithDevMode enables the GraphiQL playground and pretty-printed responses.
func WithDevMode(enabled bool) Option {
	return func(s *Server) { s.devMode = enabled }
}

func (s *Server) Handler() http.Handler {
	schema, err := s.schema()
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "graphql schema initialization error", http.StatusInternalServerError)
		})
	}

	h := gqlhandler.New(&gqlhandler.Config{Schema: &schema, Pretty: s.devMode, GraphiQL: s.devMode})

	// Wrap with request body size limit and query depth check to mitigate DoS.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, `{"errors":[{"message":"request body too large"}]}`, http.StatusRequestEntityTooLarge)
			return
		}
		if queryExceedsDepth(body, maxQueryDepth) {
			http.Error(w, `{"errors":[{"message":"query exceeds maximum depth"}]}`, http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		h.ServeHTTP(w, r)
	})
}

// maxQueryDepth limits the nesting depth of GraphQL queries to prevent
// resource exhaustion from deeply nested selection sets.
const maxQueryDepth = 10

func (s *Server) schema() (gql.Schema, error) {
	ownerType := gql.NewObject(gql.ObjectConfig{
		Name:        "Owner",
		Description: "Team or individual responsible for a queue.",
		Fields: gql.Fields{
			"id":           {Type: gql.String, Description: "Unique owner identifier.", Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.ID })},
			"teamName":     {Type: gql.String, Description: "Name of the owning team.", Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.TeamName })},
			"slackChannel": {Type: gql.String, Description: "Slack channel for notifications.", Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.SlackChannel })},
		},
	})

	workerType := gql.NewObject(gql.ObjectConfig{
		Name:        "Worker",
		Description: "A worker process that executes jobs.",
		Fields: gql.Fields{
			"id":         {Type: gql.String, Description: "Unique worker identifier.", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.ID })},
			"poolID":     {Type: gql.String, Description: "ID of the worker pool this worker belongs to.", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.PoolID })},
			"technology": {Type: gql.String, Description: "Worker technology (sidekiq, celery, bullmq).", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return string(worker.Technology) })},
			"host":       {Type: gql.String, Description: "Hostname where the worker runs.", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Host })},
			"region":     {Type: gql.String, Description: "Deployment region of the worker.", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Region })},
			"status":     {Type: gql.String, Description: "Current status (idle, busy, offline).", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return string(worker.Status) })},
			"occupancy":  {Type: gql.Float, Description: "Current occupancy ratio (0.0–1.0).", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Occupancy })},
		},
	})

	attemptType := gql.NewObject(gql.ObjectConfig{
		Name:        "Attempt",
		Description: "A single execution attempt of a job.",
		Fields: gql.Fields{
			"id":            {Type: gql.String, Description: "Unique attempt identifier.", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.ID })},
			"jobID":         {Type: gql.String, Description: "ID of the parent job.", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.JobID })},
			"workerID":      {Type: gql.String, Description: "ID of the worker that executed this attempt.", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.WorkerID })},
			"number":        {Type: gql.Int, Description: "Attempt number (1-based).", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.Number })},
			"status":        {Type: gql.String, Description: "Attempt status (running, completed, failed).", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return string(attempt.Status) })},
			"failureReason": {Type: gql.String, Description: "Reason for failure, if applicable.", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.FailureReason })},
		},
	})

	queueType := gql.NewObject(gql.ObjectConfig{
		Name:        "Queue",
		Description: "A job queue managed by a worker pool technology.",
		Fields: gql.FieldsThunk(func() gql.Fields {
			return gql.Fields{
				"id":              {Type: gql.String, Description: "Unique queue identifier.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.ID })},
				"name":            {Type: gql.String, Description: "Human-readable queue name.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.Name })},
				"technology":      {Type: gql.String, Description: "Worker technology (sidekiq, celery, bullmq).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return string(queue.Technology) })},
				"environment":     {Type: gql.String, Description: "Deployment environment (e.g. prod, staging).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.Environment })},
				"status":          {Type: gql.String, Description: "Current queue status (healthy, degraded, stalled).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return string(queue.Status) })},
				"riskScore":       {Type: gql.Int, Description: "Computed risk score (0–100).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return int(math.Round(queue.RiskScore)) })},
				"backlogDepth":    {Type: gql.Int, Description: "Number of jobs waiting to be processed.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.BacklogDepth })},
				"retryRate":       {Type: gql.Float, Description: "Ratio of retried jobs (0.0–1.0).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.RetryRate })},
				"drainETASeconds": {Type: gql.Int, Description: "Estimated seconds to drain the backlog.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.DrainETASeconds })},
				"ownerID":         {Type: gql.String, Description: "ID of the owning team.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.OwnerID })},
				"owner":           {Type: ownerType, Description: "Resolved owner for this queue.", Resolve: s.resolveQueueOwner},
				"workers":         {Type: gql.NewList(workerType), Description: "Workers processing this queue.", Resolve: s.resolveQueueWorkers},
			}
		}),
	})

	jobType := gql.NewObject(gql.ObjectConfig{
		Name:        "Job",
		Description: "A unit of work enqueued for processing.",
		Fields: gql.FieldsThunk(func() gql.Fields {
			return gql.Fields{
				"id":                    {Type: gql.String, Description: "Unique job identifier.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.ID })},
				"queueID":               {Type: gql.String, Description: "ID of the queue this job belongs to.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.QueueID })},
				"jobType":               {Type: gql.String, Description: "Application-defined job type.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.JobType })},
				"status":                {Type: gql.String, Description: "Current job status (pending, running, completed, failed).", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return string(job.Status) })},
				"correlationID":         {Type: gql.String, Description: "Correlation ID for tracing across systems.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.CorrelationID })},
				"payloadClassification": {Type: gql.String, Description: "Classification of the job payload.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.PayloadClassification })},
				"attempts":              {Type: gql.NewList(attemptType), Description: "Execution attempts for this job.", Resolve: s.resolveJobAttempts},
			}
		}),
	})

	incidentType := gql.NewObject(gql.ObjectConfig{
		Name:        "Incident",
		Description: "An automatically detected operational incident.",
		Fields: gql.Fields{
			"id":          {Type: gql.String, Description: "Unique incident identifier.", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.ID })},
			"type":        {Type: gql.String, Description: "Incident type (e.g. backlog_growth, retry_storm).", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.IncType) })},
			"severity":    {Type: gql.String, Description: "Severity level (sev1–sev5).", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.Severity) })},
			"status":      {Type: gql.String, Description: "Current status (active, resolved).", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.Status) })},
			"queueIDs":    {Type: gql.NewList(gql.String), Description: "IDs of affected queues.", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.QueueIDs })},
			"firstSeenAt": {Type: gql.String, Description: "Timestamp when the incident was first detected (RFC 3339).", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.FirstSeenAt.Format(time.RFC3339) })},
		},
	})

	policyType := gql.NewObject(gql.ObjectConfig{
		Name:        "Policy",
		Description: "An operational policy governing automated actions.",
		Fields: gql.Fields{
			"id":           {Type: gql.String, Description: "Unique policy identifier.", Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.ID })},
			"actionType":   {Type: gql.String, Description: "Type of action this policy controls.", Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.ActionType })},
			"scope":        {Type: gql.String, Description: "Scope of the policy (e.g. queue, global).", Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.Scope })},
			"approvalMode": {Type: gql.String, Description: "Approval mode (auto, manual, approval_required).", Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return string(policy.ApprovalMode) })},
		},
	})

	queryType := gql.NewObject(gql.ObjectConfig{
		Name: "Query",
		Fields: gql.Fields{
			"queues": {
				Type:        gql.NewList(queueType),
				Description: "List all queues, optionally filtered by environment, status, or risk level.",
				Args:        gql.FieldConfigArgument{"environment": {Type: gql.String}, "status": {Type: gql.String}, "riskLevel": {Type: gql.String}},
				Resolve:     s.resolveQueues,
			},
			"queue": {
				Type:        queueType,
				Description: "Fetch a single queue by ID.",
				Args:        gql.FieldConfigArgument{"id": {Type: gql.NewNonNull(gql.String)}},
				Resolve:     s.resolveQueue,
			},
			"jobs": {
				Type:        gql.NewList(jobType),
				Description: "List all jobs, optionally filtered by queue ID or status.",
				Args:        gql.FieldConfigArgument{"queueID": {Type: gql.String}, "status": {Type: gql.String}},
				Resolve:     s.resolveJobs,
			},
			"job": {
				Type:        jobType,
				Description: "Fetch a single job by ID.",
				Args:        gql.FieldConfigArgument{"id": {Type: gql.NewNonNull(gql.String)}},
				Resolve:     s.resolveJob,
			},
			"workers": {
				Type:        gql.NewList(workerType),
				Description: "List all workers, optionally filtered by pool ID or status.",
				Args:        gql.FieldConfigArgument{"poolID": {Type: gql.String}, "status": {Type: gql.String}},
				Resolve:     s.resolveWorkers,
			},
			"incidents": {
				Type:        gql.NewList(incidentType),
				Description: "List all incidents, optionally filtered by status or severity.",
				Args:        gql.FieldConfigArgument{"status": {Type: gql.String}, "severity": {Type: gql.String}},
				Resolve:     s.resolveIncidents,
			},
			"policies": {Type: gql.NewList(policyType), Description: "List all operational policies.", Resolve: s.resolvePolicies},
		},
	})

	return gql.NewSchema(gql.SchemaConfig{Query: queryType})
}

// defaultGraphQLLimit caps the number of items returned by GraphQL list
// resolvers to prevent unbounded result sets.
const defaultGraphQLLimit = 500

func (s *Server) resolveQueues(p gql.ResolveParams) (any, error) {
	filters := domain.QueueFilters{Limit: defaultGraphQLLimit}
	if environment, ok := p.Args["environment"].(string); ok {
		filters.Environment = environment
	}
	if status, ok := p.Args["status"].(string); ok {
		qs := domain.QueueStatus(status)
		if !qs.Valid() {
			return nil, fmt.Errorf("invalid status value: %s", status)
		}
		filters.Status = qs
	}
	if riskLevel, ok := p.Args["riskLevel"].(string); ok {
		rl := domain.RiskLevel(riskLevel)
		if !rl.Valid() {
			return nil, fmt.Errorf("invalid riskLevel value: %s", riskLevel)
		}
		filters.RiskLevel = rl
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
	filters := domain.JobFilters{Limit: defaultGraphQLLimit}
	if queueID, ok := p.Args["queueID"].(string); ok {
		filters.QueueID = queueID
	}
	if status, ok := p.Args["status"].(string); ok {
		js := domain.JobStatus(status)
		if !js.Valid() {
			return nil, fmt.Errorf("invalid status value: %s", status)
		}
		filters.Status = js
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
	filters := domain.WorkerFilters{Limit: defaultGraphQLLimit}
	if poolID, ok := p.Args["poolID"].(string); ok {
		filters.PoolID = poolID
	}
	if status, ok := p.Args["status"].(string); ok {
		ws := domain.WorkerStatus(status)
		if !ws.Valid() {
			return nil, fmt.Errorf("invalid status value: %s", status)
		}
		filters.Status = ws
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
	filters := domain.IncidentFilters{Limit: defaultGraphQLLimit}
	if status, ok := p.Args["status"].(string); ok {
		is := domain.IncidentStatus(status)
		if !is.Valid() {
			return nil, fmt.Errorf("invalid status value: %s", status)
		}
		filters.Status = is
	}
	if severity, ok := p.Args["severity"].(string); ok {
		sev := domain.IncidentSeverity(severity)
		if !sev.Valid() {
			return nil, fmt.Errorf("invalid severity value: %s", severity)
		}
		filters.Severity = sev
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
	owner, err := s.owners.GetOwner(p.Context, queue.OwnerID)
	if err != nil {
		return nil, nil
	}
	return owner, nil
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
	items, err := s.attempts.ListAttempts(p.Context, domain.JobFilters{JobID: job.ID})
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domain.Attempt{}, nil
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Number == items[j].Number {
			return items[i].ID < items[j].ID
		}
		return items[i].Number < items[j].Number
	})
	return items, nil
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

// queryExceedsDepth extracts the GraphQL query string from the JSON request
// body and checks whether its brace-nesting depth exceeds max.
func queryExceedsDepth(body []byte, max int) bool {
	var req struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Query == "" {
		return false
	}
	depth := 0
	inString := false
	for i := 0; i < len(req.Query); i++ {
		ch := req.Query[i]
		if ch == '"' {
			// Count consecutive preceding backslashes; an even count
			// means the quote is NOT escaped.
			bs := 0
			for j := i - 1; j >= 0 && req.Query[j] == '\\'; j-- {
				bs++
			}
			if bs%2 == 0 {
				inString = !inString
				continue
			}
		}
		if inString {
			continue
		}
		if ch == '{' {
			depth++
			if depth > max {
				return true
			}
		} else if ch == '}' {
			depth--
		}
	}
	return false
}
