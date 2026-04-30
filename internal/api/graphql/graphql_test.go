// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graphql

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

type testContextKey struct{}

const testContextValue = "workergraph-graphql"

func TestListQueriesApplyFilters(t *testing.T) {
	queueStore := &queueStoreStub{
		list: []domain.Queue{{
			ID:              "queue-1",
			Name:            "payments",
			Technology:      domain.TechnologyCelery,
			Environment:     "prod",
			Status:          domain.QueueStatusHealthy,
			RiskScore:       93.4,
			BacklogDepth:    12,
			RetryRate:       0.3,
			DrainETASeconds: 90,
		}},
	}
	jobStore := &jobStoreStub{
		list: []domain.Job{{
			ID:                    "job-1",
			QueueID:               "queue-1",
			JobType:               "sync",
			Status:                domain.JobStatusRunning,
			CorrelationID:         "corr-1",
			PayloadClassification: "pii",
		}},
	}
	workerStore := &workerStoreStub{listFn: func(filters domain.WorkerFilters) []domain.Worker {
		return []domain.Worker{{
			ID:         "worker-1",
			PoolID:     filters.PoolID,
			Technology: domain.TechnologyCelery,
			Host:       "worker.internal",
			Region:     "us-east-1",
			Status:     domain.WorkerStatusBusy,
			Occupancy:  0.82,
		}}
	}}
	incidentStore := &incidentStoreStub{list: []domain.Incident{{
		ID:          "incident-1",
		IncType:     domain.IncidentTypeRetryStorm,
		Severity:    domain.IncidentSeveritySEV2,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"queue-1"},
		FirstSeenAt: time.Date(2025, 1, 10, 10, 0, 0, 0, time.UTC),
	}}}
	policyStore := &policyStoreStub{list: []domain.Policy{{
		ID:           "policy-1",
		ActionType:   "reroute",
		Scope:        "queue",
		ApprovalMode: domain.ApprovalModeRequireOwner,
	}}}

	server := NewServer(queueStore, jobStore, &attemptStoreStub{}, workerStore, &workerPoolStoreStub{}, incidentStore, policyStore, &ownerStoreStub{})
	response := executeQuery(t, server, `{ queues(environment:"prod", status:"healthy", riskLevel:"high") { id name riskScore } jobs(queueID:"queue-1", status:"running") { id queueID status } workers(poolID:"pool-1", status:"busy") { id poolID status } incidents(status:"active", severity:"sev2") { id severity status } policies { id actionType approvalMode } }`)

	if len(response.Errors) != 0 {
		t.Fatalf("unexpected graphql errors: %+v", response.Errors)
	}
	if got, want := queueStore.gotListFilters, (domain.QueueFilters{Environment: "prod", Status: domain.QueueStatusHealthy, RiskLevel: domain.RiskLevelHigh, Limit: defaultGraphQLLimit}); got != want {
		t.Fatalf("queue filters mismatch: got %+v want %+v", got, want)
	}
	if got, want := jobStore.gotListFilters, (domain.JobFilters{QueueID: "queue-1", Status: domain.JobStatusRunning, Limit: defaultGraphQLLimit}); got != want {
		t.Fatalf("job filters mismatch: got %+v want %+v", got, want)
	}
	if len(workerStore.listCalls) != 1 {
		t.Fatalf("expected 1 worker list call, got %d", len(workerStore.listCalls))
	}
	if got, want := workerStore.listCalls[0], (domain.WorkerFilters{PoolID: "pool-1", Status: domain.WorkerStatusBusy, Limit: defaultGraphQLLimit}); got != want {
		t.Fatalf("worker filters mismatch: got %+v want %+v", got, want)
	}
	if got, want := incidentStore.gotListFilters, (domain.IncidentFilters{Status: domain.IncidentStatusActive, Severity: domain.IncidentSeveritySEV2, Limit: defaultGraphQLLimit}); got != want {
		t.Fatalf("incident filters mismatch: got %+v want %+v", got, want)
	}

	var data struct {
		Queues []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			RiskScore int    `json:"riskScore"`
		} `json:"queues"`
		Jobs []struct {
			ID      string `json:"id"`
			QueueID string `json:"queueID"`
			Status  string `json:"status"`
		} `json:"jobs"`
		Workers []struct {
			ID     string `json:"id"`
			PoolID string `json:"poolID"`
			Status string `json:"status"`
		} `json:"workers"`
		Incidents []struct {
			ID       string `json:"id"`
			Severity string `json:"severity"`
			Status   string `json:"status"`
		} `json:"incidents"`
		Policies []struct {
			ID           string `json:"id"`
			ActionType   string `json:"actionType"`
			ApprovalMode string `json:"approvalMode"`
		} `json:"policies"`
	}
	decodeData(t, response.Data, &data)

	if len(data.Queues) != 1 || data.Queues[0].RiskScore != 93 {
		t.Fatalf("unexpected queues payload: %+v", data.Queues)
	}
	if len(data.Jobs) != 1 || data.Jobs[0].QueueID != "queue-1" {
		t.Fatalf("unexpected jobs payload: %+v", data.Jobs)
	}
	if len(data.Workers) != 1 || data.Workers[0].PoolID != "pool-1" {
		t.Fatalf("unexpected workers payload: %+v", data.Workers)
	}
	if len(data.Incidents) != 1 || data.Incidents[0].Severity != "sev2" {
		t.Fatalf("unexpected incidents payload: %+v", data.Incidents)
	}
	if len(data.Policies) != 1 || data.Policies[0].ApprovalMode != "require_owner" {
		t.Fatalf("unexpected policies payload: %+v", data.Policies)
	}
}

func TestEntityQueriesResolveNestedRelations(t *testing.T) {
	queueStore := &queueStoreStub{get: domain.Queue{ID: "queue-1", Name: "payments", Technology: domain.TechnologyCelery, Environment: "prod", Status: domain.QueueStatusDegraded, OwnerID: "owner-1"}}
	jobStore := &jobStoreStub{get: domain.Job{ID: "job-1", QueueID: "queue-1", JobType: "sync", Status: domain.JobStatusFailed, CorrelationID: "corr-1", PayloadClassification: "restricted"}}
	attemptStore := &attemptStoreStub{list: []domain.Attempt{{ID: "attempt-1", JobID: "job-1", WorkerID: "worker-1", Number: 2, Status: domain.AttemptStatusFailed, FailureReason: "timeout"}}}
	workerStore := &workerStoreStub{listFn: func(filters domain.WorkerFilters) []domain.Worker {
		if filters.PoolID == "pool-1" {
			return []domain.Worker{{ID: "worker-1", PoolID: "pool-1", Technology: domain.TechnologyCelery, Host: "worker-1.internal", Region: "us-east-1", Status: domain.WorkerStatusBusy, Occupancy: 0.91}}
		}
		return nil
	}}
	poolStore := &workerPoolStoreStub{list: []domain.WorkerPool{{ID: "pool-1", Technology: domain.TechnologyCelery, Environment: "prod"}, {ID: "pool-2", Technology: domain.TechnologyCelery, Environment: "staging"}, {ID: "pool-3", Technology: domain.TechnologySidekiq, Environment: "prod"}}}
	ownerStore := &ownerStoreStub{list: []domain.Owner{{ID: "owner-1", TeamName: "Payments", SlackChannel: "#payments-ops"}}}

	server := NewServer(queueStore, jobStore, attemptStore, workerStore, poolStore, &incidentStoreStub{}, &policyStoreStub{}, ownerStore)
	response := executeQuery(t, server, `{ queue(id:"queue-1") { id ownerID owner { id teamName slackChannel } workers { id poolID technology } } job(id:"job-1") { id queueID attempts { id jobID workerID number status failureReason } } }`)

	if len(response.Errors) != 0 {
		t.Fatalf("unexpected graphql errors: %+v", response.Errors)
	}
	if queueStore.gotGetID != "queue-1" {
		t.Fatalf("expected queue get id queue-1, got %q", queueStore.gotGetID)
	}
	if jobStore.gotGetID != "job-1" {
		t.Fatalf("expected job get id job-1, got %q", jobStore.gotGetID)
	}
	if ownerStore.getCalls != 1 {
		t.Fatalf("expected 1 owner get call, got %d", ownerStore.getCalls)
	}
	if workerStore.batchCalls != 1 {
		t.Fatalf("expected 1 batch worker list call, got %d", workerStore.batchCalls)
	}
	if workerStore.batchTech != domain.TechnologyCelery {
		t.Fatalf("batch worker tech mismatch: got %v want %v", workerStore.batchTech, domain.TechnologyCelery)
	}
	if len(attemptStore.listCalls) != 1 || attemptStore.listCalls[0] != (domain.JobFilters{JobID: "job-1"}) {
		t.Fatalf("unexpected attempt list filters: %+v", attemptStore.listCalls)
	}

	var data struct {
		Queue struct {
			ID      string `json:"id"`
			OwnerID string `json:"ownerID"`
			Owner   struct {
				ID           string `json:"id"`
				TeamName     string `json:"teamName"`
				SlackChannel string `json:"slackChannel"`
			} `json:"owner"`
			Workers []struct {
				ID         string `json:"id"`
				PoolID     string `json:"poolID"`
				Technology string `json:"technology"`
			} `json:"workers"`
		} `json:"queue"`
		Job struct {
			ID       string `json:"id"`
			QueueID  string `json:"queueID"`
			Attempts []struct {
				ID            string `json:"id"`
				JobID         string `json:"jobID"`
				WorkerID      string `json:"workerID"`
				Number        int    `json:"number"`
				Status        string `json:"status"`
				FailureReason string `json:"failureReason"`
			} `json:"attempts"`
		} `json:"job"`
	}
	decodeData(t, response.Data, &data)

	if data.Queue.Owner.TeamName != "Payments" || len(data.Queue.Workers) != 1 || data.Queue.Workers[0].PoolID != "pool-1" {
		t.Fatalf("unexpected queue payload: %+v", data.Queue)
	}
	if len(data.Job.Attempts) != 1 || data.Job.Attempts[0].FailureReason != "timeout" {
		t.Fatalf("unexpected job payload: %+v", data.Job)
	}
}

type graphQLResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func executeQuery(t *testing.T, server *Server, query string) graphQLResponse {
	t.Helper()
	body, err := json.Marshal(map[string]string{"query": query})
	if err != nil {
		t.Fatalf("marshal query: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), testContextKey{}, testContextValue))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status: got %d body=%s", recorder.Code, recorder.Body.String())
	}
	var response graphQLResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return response
}

func decodeData(t *testing.T, payload json.RawMessage, target any) {
	t.Helper()
	if err := json.Unmarshal(payload, target); err != nil {
		t.Fatalf("decode data: %v", err)
	}
}

func ensureContext(ctx context.Context) error {
	if got, ok := ctx.Value(testContextKey{}).(string); !ok || got != testContextValue {
		return errors.New("missing resolver context")
	}
	return nil
}

type queueStoreStub struct {
	get            domain.Queue
	list           []domain.Queue
	gotGetID       string
	gotListFilters domain.QueueFilters
}

func (s *queueStoreStub) GetQueue(ctx context.Context, id string) (domain.Queue, error) {
	if err := ensureContext(ctx); err != nil {
		return domain.Queue{}, err
	}
	s.gotGetID = id
	return s.get, nil
}

func (s *queueStoreStub) ListQueues(ctx context.Context, filters domain.QueueFilters) ([]domain.Queue, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	s.gotListFilters = filters
	return s.list, nil
}

func (s *queueStoreStub) UpsertQueue(context.Context, domain.Queue) error { return nil }

type jobStoreStub struct {
	get            domain.Job
	list           []domain.Job
	gotGetID       string
	gotListFilters domain.JobFilters
}

func (s *jobStoreStub) GetJob(ctx context.Context, id string) (domain.Job, error) {
	if err := ensureContext(ctx); err != nil {
		return domain.Job{}, err
	}
	s.gotGetID = id
	return s.get, nil
}

func (s *jobStoreStub) ListJobs(ctx context.Context, filters domain.JobFilters) ([]domain.Job, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	s.gotListFilters = filters
	return s.list, nil
}

func (s *jobStoreStub) UpsertJob(context.Context, domain.Job) error { return nil }

type attemptStoreStub struct {
	list      []domain.Attempt
	listCalls []domain.JobFilters
}

func (s *attemptStoreStub) GetAttempt(context.Context, string) (domain.Attempt, error) {
	return domain.Attempt{}, nil
}

func (s *attemptStoreStub) ListAttempts(ctx context.Context, filters domain.JobFilters) ([]domain.Attempt, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	s.listCalls = append(s.listCalls, filters)
	return s.list, nil
}

func (s *attemptStoreStub) UpsertAttempt(context.Context, domain.Attempt) error { return nil }

type workerStoreStub struct {
	listFn         func(filters domain.WorkerFilters) []domain.Worker
	listCalls      []domain.WorkerFilters
	batchCalls     int
	batchPoolIDs   []string
	batchTech      domain.Technology
}

func (s *workerStoreStub) GetWorker(context.Context, string) (domain.Worker, error) {
	return domain.Worker{}, nil
}

func (s *workerStoreStub) ListWorkers(ctx context.Context, filters domain.WorkerFilters) ([]domain.Worker, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	s.listCalls = append(s.listCalls, filters)
	if s.listFn == nil {
		return []domain.Worker{}, nil
	}
	return s.listFn(filters), nil
}

func (s *workerStoreStub) UpsertWorker(context.Context, domain.Worker) error { return nil }

func (s *workerStoreStub) ListWorkersByPoolIDs(ctx context.Context, poolIDs []string, technology domain.Technology) ([]domain.Worker, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	s.batchCalls++
	s.batchPoolIDs = poolIDs
	s.batchTech = technology
	if s.listFn == nil {
		return []domain.Worker{}, nil
	}
	var result []domain.Worker
	for _, poolID := range poolIDs {
		result = append(result, s.listFn(domain.WorkerFilters{PoolID: poolID, Technology: technology})...)
	}
	return result, nil
}

type workerPoolStoreStub struct{ list []domain.WorkerPool }

func (s *workerPoolStoreStub) GetWorkerPool(context.Context, string) (domain.WorkerPool, error) {
	return domain.WorkerPool{}, nil
}

func (s *workerPoolStoreStub) ListWorkerPools(ctx context.Context) ([]domain.WorkerPool, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	return s.list, nil
}

func (s *workerPoolStoreStub) UpsertWorkerPool(context.Context, domain.WorkerPool) error { return nil }

type incidentStoreStub struct {
	list           []domain.Incident
	gotListFilters domain.IncidentFilters
}

func (s *incidentStoreStub) GetIncident(context.Context, string) (domain.Incident, error) {
	return domain.Incident{}, nil
}

func (s *incidentStoreStub) ListIncidents(ctx context.Context, filters domain.IncidentFilters) ([]domain.Incident, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	s.gotListFilters = filters
	return s.list, nil
}

func (s *incidentStoreStub) UpsertIncident(context.Context, domain.Incident) error { return nil }

type policyStoreStub struct{ list []domain.Policy }

func (s *policyStoreStub) ListPolicies(ctx context.Context) ([]domain.Policy, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	return s.list, nil
}

func (s *policyStoreStub) UpsertPolicy(context.Context, domain.Policy) error { return nil }

type ownerStoreStub struct {
	list      []domain.Owner
	listCalls int
	getCalls  int
}

func (s *ownerStoreStub) ListOwners(ctx context.Context) ([]domain.Owner, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	s.listCalls++
	return s.list, nil
}

func (s *ownerStoreStub) GetOwner(ctx context.Context, id string) (domain.Owner, error) {
	if err := ensureContext(ctx); err != nil {
		return domain.Owner{}, err
	}
	s.getCalls++
	for _, owner := range s.list {
		if owner.ID == id {
			return owner, nil
		}
	}
	return domain.Owner{}, errors.New("not found")
}

func (s *ownerStoreStub) UpsertOwner(context.Context, domain.Owner) error { return nil }
