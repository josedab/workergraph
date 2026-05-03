// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package graphql implements the GraphQL API endpoint for WorkerGraph.
package graphql

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	gql "github.com/graphql-go/graphql"
	gqlhandler "github.com/graphql-go/handler"
	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
	"github.com/workergraph/workergraph/internal/store"
)

// Server exposes WorkerGraph data through a GraphQL API.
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

// NewServer creates a new GraphQL Server with the provided stores and options.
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

	// Wrap with request body size limit, RBAC check, and query depth check to mitigate DoS.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, `{"errors":[{"message":"request body too large"}]}`, http.StatusRequestEntityTooLarge)
			return
		}

		// GraphQL-level RBAC: enforce role based on operation type
		if apiKey := apimiddleware.GetAPIKey(r.Context()); apiKey != nil {
			if isMutationRequest(body) {
				if apiKey.Role.Level() < domain.RoleOperator.Level() {
					http.Error(w, `{"errors":[{"message":"mutations require operator role or above"}]}`, http.StatusForbidden)
					return
				}
			} else {
				if apiKey.Role.Level() < domain.RoleViewer.Level() {
					http.Error(w, `{"errors":[{"message":"queries require viewer role or above"}]}`, http.StatusForbidden)
					return
				}
			}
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
	ownerType := newOwnerType()
	workerType := newWorkerType()
	attemptType := newAttemptType()
	queueType := s.newQueueType(ownerType, workerType)
	jobType := s.newJobType(attemptType)
	incidentType := newIncidentType()
	policyType := newPolicyType()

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
	if apiKey := apimiddleware.GetAPIKey(p.Context); apiKey != nil && apiKey.WorkspaceID != "" {
		filters.WorkspaceID = apiKey.WorkspaceID
	}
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
	if apiKey := apimiddleware.GetAPIKey(p.Context); apiKey != nil && apiKey.WorkspaceID != "" {
		filters.WorkspaceID = apiKey.WorkspaceID
	}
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
	if apiKey := apimiddleware.GetAPIKey(p.Context); apiKey != nil && apiKey.WorkspaceID != "" {
		filters.WorkspaceID = apiKey.WorkspaceID
	}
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
	if apiKey := apimiddleware.GetAPIKey(p.Context); apiKey != nil && apiKey.WorkspaceID != "" {
		filters.WorkspaceID = apiKey.WorkspaceID
	}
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
	if key := apimiddleware.GetAPIKey(p.Context); key != nil && key.WorkspaceID != "" {
		filtered := make([]domain.Policy, 0, len(policies))
		for _, pol := range policies {
			if pol.WorkspaceID == "" || pol.WorkspaceID == key.WorkspaceID {
				filtered = append(filtered, pol)
			}
		}
		policies = filtered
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
	batchWorkers, err := s.workers.ListWorkersByPoolIDs(p.Context, matchedPoolIDs, queue.Technology)
	if err != nil {
		return nil, err
	}
	for _, worker := range batchWorkers {
		workersByID[worker.ID] = worker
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

// extractValue is a generic type extractor that replaces 7 identical
// per-type functions. It handles both value and pointer sources.
func extractValue[T any](source any) (T, bool) {
	switch v := source.(type) {
	case T:
		return v, true
	case *T:
		if v == nil {
			var zero T
			return zero, false
		}
		return *v, true
	default:
		var zero T
		return zero, false
	}
}

var (
	queueValue    = extractValue[domain.Queue]
	jobValue      = extractValue[domain.Job]
	attemptValue  = extractValue[domain.Attempt]
	workerValue   = extractValue[domain.Worker]
	incidentValue = extractValue[domain.Incident]
	ownerValue    = extractValue[domain.Owner]
	policyValue   = extractValue[domain.Policy]
)

// isMutationRequest returns true if the GraphQL request body contains a mutation operation.
func isMutationRequest(body []byte) bool {
	var req struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Query == "" {
		return false
	}
	trimmed := strings.TrimSpace(req.Query)
	return strings.HasPrefix(trimmed, "mutation")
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
