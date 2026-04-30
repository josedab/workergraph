// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package kubernetesadapter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestMapJobStatus(t *testing.T) {
	tests := []struct {
		name   string
		job    k8sJob
		expect string
	}{
		{"failed", k8sJob{Status: k8sJobStatus{Failed: 1, Active: 0, Succeeded: 0}}, string(domain.QueueStatusStalled)},
		{"active", k8sJob{Status: k8sJobStatus{Failed: 0, Active: 2, Succeeded: 0}}, string(domain.QueueStatusHealthy)},
		{"succeeded", k8sJob{Status: k8sJobStatus{Failed: 0, Active: 0, Succeeded: 3}}, string(domain.QueueStatusHealthy)},
		{"all zero", k8sJob{Status: k8sJobStatus{}}, string(domain.QueueStatusUnknown)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mapJobStatus(tt.job)
			if got != tt.expect {
				t.Fatalf("expected %s, got %s", tt.expect, got)
			}
		})
	}
}

func TestMapPodStatus(t *testing.T) {
	tests := []struct {
		phase  string
		expect string
	}{
		{"Running", string(domain.WorkerStatusBusy)},
		{"Succeeded", string(domain.WorkerStatusIdle)},
		{"Failed", string(domain.WorkerStatusOffline)},
		{"Pending", string(domain.WorkerStatusIdle)},
		{"unknown", string(domain.WorkerStatusUnknown)},
	}
	for _, tt := range tests {
		t.Run(tt.phase, func(t *testing.T) {
			t.Parallel()
			got := mapPodStatus(k8sPod{Status: k8sPodStatus{Phase: tt.phase}})
			if got != tt.expect {
				t.Fatalf("expected %s, got %s", tt.expect, got)
			}
		})
	}
}

func TestOccupancyFromPodPhase(t *testing.T) {
	if v := occupancyFromPodPhase("Running"); v != 1.0 {
		t.Fatalf("expected 1.0, got %f", v)
	}
	if v := occupancyFromPodPhase("Pending"); v != 0.0 {
		t.Fatalf("expected 0.0, got %f", v)
	}
	if v := occupancyFromPodPhase("Succeeded"); v != 0.0 {
		t.Fatalf("expected 0.0, got %f", v)
	}
}

func TestNew_Defaults(t *testing.T) {
	a := New(Config{})
	if a.cfg.Namespace != "default" {
		t.Fatalf("expected default namespace, got %s", a.cfg.Namespace)
	}
	if a.cfg.WorkspaceID != "k8s" {
		t.Fatalf("expected k8s workspace, got %s", a.cfg.WorkspaceID)
	}
	if a.cfg.PollInterval != 30*time.Second {
		t.Fatalf("expected 30s poll interval, got %s", a.cfg.PollInterval)
	}
}

func TestNameAndKind(t *testing.T) {
	a := New(Config{})
	if a.Name() != "kubernetes" {
		t.Fatalf("expected kubernetes, got %s", a.Name())
	}
	if a.Kind() != string(domain.TechnologyKubernetesJob) {
		t.Fatalf("expected kubernetes_job, got %s", a.Kind())
	}
}

func TestPoll_ValidJobsAndPods(t *testing.T) {
	jobList := k8sJobList{Items: []k8sJob{
		{
			Metadata: k8sMeta{Name: "batch-1", Namespace: "default"},
			Spec:     k8sJobSpec{Completions: 3, Parallelism: 2},
			Status:   k8sJobStatus{Active: 1, Succeeded: 1},
		},
	}}
	podList := k8sPodList{Items: []k8sPod{
		{
			Metadata: k8sMeta{
				Name:            "batch-1-pod-1",
				Namespace:       "default",
				OwnerReferences: []k8sOwnerRef{{Kind: "Job", Name: "batch-1"}},
			},
			Spec:   k8sPodSpec{NodeName: "node-1"},
			Status: k8sPodStatus{Phase: "Running", ContainerStatuses: []k8sContainerStatus{
				{Name: "worker", RestartCount: 0, State: k8sContainerState{Running: &k8sStateRunning{}}},
			}},
		},
		{
			Metadata: k8sMeta{
				Name:            "other-pod",
				Namespace:       "default",
				OwnerReferences: []k8sOwnerRef{{Kind: "ReplicaSet", Name: "deploy"}},
			},
			Status: k8sPodStatus{Phase: "Running"},
		},
	}}

	mux := http.NewServeMux()
	mux.HandleFunc("/apis/batch/v1/namespaces/default/jobs", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(jobList)
	})
	mux.HandleFunc("/api/v1/namespaces/default/pods", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(podList)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	a := New(Config{APIServer: srv.URL, WorkspaceID: "test", Insecure: true})
	envs, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}

	// Expect: 1 queue (job) + 1 worker (job-owned pod) + 1 attempt (container) = 3
	// The other-pod should be filtered out (not owned by Job)
	if len(envs) != 3 {
		t.Fatalf("expected 3 envelopes, got %d", len(envs))
	}

	types := map[string]int{}
	for _, e := range envs {
		types[e.EntityType]++
		if e.WorkspaceID != "test" {
			t.Fatalf("expected workspace test, got %s", e.WorkspaceID)
		}
	}
	if types["queue"] != 1 || types["worker"] != 1 || types["attempt"] != 1 {
		t.Fatalf("unexpected entity types: %v", types)
	}
}

func TestPoll_EmptyAPIServer(t *testing.T) {
	a := New(Config{APIServer: ""})
	_, err := a.Poll(context.Background(), time.Time{})
	if err == nil {
		t.Fatal("expected error for empty api_server")
	}
}

func TestPoll_API500(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	}))
	defer srv.Close()

	a := New(Config{APIServer: srv.URL, Insecure: true})
	_, err := a.Poll(context.Background(), time.Time{})
	if err == nil {
		t.Fatal("expected error for 500")
	}
}

func TestPoll_ContainerTerminated(t *testing.T) {
	jobList := k8sJobList{Items: []k8sJob{
		{Metadata: k8sMeta{Name: "j1", Namespace: "ns"}, Status: k8sJobStatus{Failed: 1}},
	}}
	podList := k8sPodList{Items: []k8sPod{
		{
			Metadata: k8sMeta{
				Name:            "j1-pod",
				OwnerReferences: []k8sOwnerRef{{Kind: "Job", Name: "j1"}},
			},
			Status: k8sPodStatus{Phase: "Failed", ContainerStatuses: []k8sContainerStatus{
				{Name: "main", State: k8sContainerState{Terminated: &k8sStateTerminated{ExitCode: 1, Reason: "OOMKilled"}}},
				{Name: "sidecar", State: k8sContainerState{Terminated: &k8sStateTerminated{ExitCode: 0}}},
			}},
		},
	}}

	mux := http.NewServeMux()
	mux.HandleFunc("/apis/batch/v1/namespaces/ns/jobs", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(jobList)
	})
	mux.HandleFunc("/api/v1/namespaces/ns/pods", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(podList)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	a := New(Config{APIServer: srv.URL, Namespace: "ns", Insecure: true})
	envs, err := a.Poll(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}

	var failedAttempt, succeededAttempt bool
	for _, e := range envs {
		if e.EntityType == "attempt" {
			if e.Normalized.Status == string(domain.AttemptStatusFailed) {
				failedAttempt = true
			}
			if e.Normalized.Status == string(domain.AttemptStatusSucceeded) {
				succeededAttempt = true
			}
		}
	}
	if !failedAttempt {
		t.Fatal("expected failed attempt for exit code 1")
	}
	if !succeededAttempt {
		t.Fatal("expected succeeded attempt for exit code 0")
	}
}

func TestHealth_OK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	a := New(Config{APIServer: srv.URL, Insecure: true})
	status, err := a.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Healthy {
		t.Fatal("expected healthy")
	}
}

func TestHealth_503(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	a := New(Config{APIServer: srv.URL, Insecure: true})
	status, _ := a.Health(context.Background())
	if status.Healthy {
		t.Fatal("expected unhealthy for 503")
	}
}

func TestHealth_EmptyAPIServer(t *testing.T) {
	a := New(Config{APIServer: ""})
	status, _ := a.Health(context.Background())
	if status.Healthy {
		t.Fatal("expected unhealthy for empty api_server")
	}
}
