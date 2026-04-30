// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package kubernetesadapter implements the WorkerGraph adapter for Kubernetes Jobs and Pods.
package kubernetesadapter

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config configures the Kubernetes Job adapter.
type Config struct {
	APIServer    string
	BearerToken  string
	Namespace    string
	PollInterval time.Duration
	WorkspaceID  string
	Insecure     bool
}

// KubernetesAdapter watches K8s Jobs/CronJobs and normalizes them into WorkerGraph entities.
// K8s Job → WG Queue, Pod → WG Worker, Container exit → WG Attempt.
type KubernetesAdapter struct {
	cfg    Config
	client *http.Client
}

// New creates a Kubernetes adapter. If APIServer is empty, it attempts to use
// the in-cluster configuration via service account token and API server env vars.
func New(cfg Config) *KubernetesAdapter {
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "k8s"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 30 * time.Second
	}

	// Auto-detect in-cluster config
	if cfg.APIServer == "" {
		host := os.Getenv("KUBERNETES_SERVICE_HOST")
		port := os.Getenv("KUBERNETES_SERVICE_PORT")
		if host != "" && port != "" {
			cfg.APIServer = fmt.Sprintf("https://%s:%s", host, port)
		}
	}
	if cfg.BearerToken == "" {
		if token, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/token"); err == nil {
			cfg.BearerToken = strings.TrimSpace(string(token))
		}
	}

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.Insecure},
	}
	if cfg.Insecure {
		slog.Warn("kubernetes adapter: TLS verification disabled (InsecureSkipVerify=true), vulnerable to MITM attacks against the Kubernetes API server")
	}

	return &KubernetesAdapter{
		cfg: cfg,
		client: &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
		},
	}
}

func (a *KubernetesAdapter) Name() string { return "kubernetes" }
func (a *KubernetesAdapter) Kind() string { return string(domain.TechnologyKubernetesJob) }

// Poll fetches K8s Jobs and Pods and maps them to WorkerGraph envelopes.
func (a *KubernetesAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if a.cfg.APIServer == "" {
		return nil, fmt.Errorf("kubernetes: api_server not configured")
	}

	now := time.Now().UTC()
	var envelopes []domain.Envelope

	// Fetch Jobs
	jobs, err := a.fetchJobs(ctx)
	if err != nil {
		return nil, fmt.Errorf("kubernetes: fetch jobs: %w", err)
	}

	for _, job := range jobs {
		name := job.Metadata.Name
		queueID := fmt.Sprintf("%s:k8s-job:%s", a.cfg.WorkspaceID, name)
		status := mapJobStatus(job)
		backlog := 0
		if job.Status.Active > 0 {
			backlog = job.Status.Active
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("k8s-job-%s-%d", name, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyKubernetesJob, AdapterVersion: "1.0", Cluster: a.cfg.APIServer},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":          name,
				"namespace":     job.Metadata.Namespace,
				"environment":   job.Metadata.Namespace,
				"status":        status,
				"backlog_depth": backlog,
				"completions":   job.Spec.Completions,
				"parallelism":   job.Spec.Parallelism,
				"succeeded":     job.Status.Succeeded,
				"failed":        job.Status.Failed,
				"active":        job.Status.Active,
			},
		})
	}

	// Fetch Pods for the namespace to map as workers
	pods, err := a.fetchPods(ctx)
	if err != nil {
		return nil, fmt.Errorf("kubernetes: fetch pods: %w", err)
	}

	for _, pod := range pods {
		// Only include pods owned by Jobs
		ownerJob := ""
		for _, ref := range pod.Metadata.OwnerReferences {
			if ref.Kind == "Job" {
				ownerJob = ref.Name
				break
			}
		}
		if ownerJob == "" {
			continue
		}

		workerID := fmt.Sprintf("%s:k8s-pod:%s", a.cfg.WorkspaceID, pod.Metadata.Name)
		poolID := fmt.Sprintf("%s:k8s-job:%s", a.cfg.WorkspaceID, ownerJob)
		workerStatus := mapPodStatus(pod)

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("k8s-pod-%s-%d", pod.Metadata.Name, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyKubernetesJob, AdapterVersion: "1.0", Cluster: a.cfg.APIServer},
			EntityType:  "worker",
			EntityID:    workerID,
			EventType:   "worker.heartbeat",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{WorkerID: workerID, Status: workerStatus},
			SourceMetadata: map[string]interface{}{
				"pool_id":   poolID,
				"host":      pod.Spec.NodeName,
				"region":    pod.Metadata.Namespace,
				"occupancy": occupancyFromPodPhase(pod.Status.Phase),
				"pod_phase": pod.Status.Phase,
			},
		})

		// Map container statuses as attempts
		for _, cs := range pod.Status.ContainerStatuses {
			attemptID := fmt.Sprintf("%s:k8s-container:%s:%s", a.cfg.WorkspaceID, pod.Metadata.Name, cs.Name)
			attemptStatus := string(domain.AttemptStatusRunning)
			failureReason := ""

			if cs.State.Terminated != nil {
				if cs.State.Terminated.ExitCode == 0 {
					attemptStatus = string(domain.AttemptStatusSucceeded)
				} else {
					attemptStatus = string(domain.AttemptStatusFailed)
					failureReason = fmt.Sprintf("exit code %d: %s", cs.State.Terminated.ExitCode, cs.State.Terminated.Reason)
				}
			} else if cs.State.Waiting != nil {
				if cs.RestartCount > 0 {
					attemptStatus = string(domain.AttemptStatusRetrying)
					failureReason = cs.State.Waiting.Reason
				}
			}

			envelopes = append(envelopes, domain.Envelope{
				EventID:     fmt.Sprintf("k8s-attempt-%s-%s-%d", pod.Metadata.Name, cs.Name, now.UnixNano()),
				WorkspaceID: a.cfg.WorkspaceID,
				Source:      domain.SourceInfo{Technology: domain.TechnologyKubernetesJob, AdapterVersion: "1.0", Cluster: a.cfg.APIServer},
				EntityType:  "attempt",
				EntityID:    attemptID,
				EventType:   "attempt.status",
				OccurredAt:  now,
				Normalized: domain.NormalizedData{
					WorkerID:      workerID,
					Status:        attemptStatus,
					FailureReason: failureReason,
				},
				SourceMetadata: map[string]interface{}{
					"number":        cs.RestartCount + 1,
					"container":     cs.Name,
					"restart_count": cs.RestartCount,
				},
			})
		}
	}

	return envelopes, nil
}

func (a *KubernetesAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(a.cfg.PollInterval)
		defer ticker.Stop()
		var since time.Time
		for {
			events, err := a.Poll(ctx, since)
			since = time.Now().UTC()
			if err == nil {
				for _, event := range events {
					select {
					case <-ctx.Done():
						return
					case sink <- event:
					}
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return done, nil
}

func (a *KubernetesAdapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
	if a.cfg.APIServer == "" {
		return adapter.HealthStatus{Healthy: false, Message: "api_server not configured", LastCheckAt: time.Now().UTC()}, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.APIServer+"/healthz", nil)
	if err != nil {
		return adapter.HealthStatus{Healthy: false, Message: err.Error(), LastCheckAt: time.Now().UTC()}, nil
	}
	if a.cfg.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.BearerToken)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return adapter.HealthStatus{Healthy: false, Message: err.Error(), LastCheckAt: time.Now().UTC()}, nil
	}
	resp.Body.Close()
	return adapter.HealthStatus{
		Healthy:     resp.StatusCode == http.StatusOK,
		Message:     fmt.Sprintf("k8s api server %s returned %d", a.cfg.APIServer, resp.StatusCode),
		LastCheckAt: time.Now().UTC(),
	}, nil
}

// --- K8s API types (minimal) ---

type k8sJobList struct {
	Items []k8sJob `json:"items"`
}

type k8sJob struct {
	Metadata k8sMeta   `json:"metadata"`
	Spec     k8sJobSpec   `json:"spec"`
	Status   k8sJobStatus `json:"status"`
}

type k8sJobSpec struct {
	Completions int `json:"completions"`
	Parallelism int `json:"parallelism"`
}

type k8sJobStatus struct {
	Active    int `json:"active"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

type k8sPodList struct {
	Items []k8sPod `json:"items"`
}

type k8sPod struct {
	Metadata k8sMeta      `json:"metadata"`
	Spec     k8sPodSpec   `json:"spec"`
	Status   k8sPodStatus `json:"status"`
}

type k8sMeta struct {
	Name            string           `json:"name"`
	Namespace       string           `json:"namespace"`
	OwnerReferences []k8sOwnerRef    `json:"ownerReferences"`
	Labels          map[string]string `json:"labels"`
}

type k8sOwnerRef struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type k8sPodSpec struct {
	NodeName string `json:"nodeName"`
}

type k8sPodStatus struct {
	Phase             string               `json:"phase"`
	ContainerStatuses []k8sContainerStatus `json:"containerStatuses"`
}

type k8sContainerStatus struct {
	Name         string         `json:"name"`
	RestartCount int            `json:"restartCount"`
	State        k8sContainerState `json:"state"`
}

type k8sContainerState struct {
	Running    *k8sStateRunning    `json:"running,omitempty"`
	Waiting    *k8sStateWaiting    `json:"waiting,omitempty"`
	Terminated *k8sStateTerminated `json:"terminated,omitempty"`
}

type k8sStateRunning struct {
	StartedAt string `json:"startedAt"`
}

type k8sStateWaiting struct {
	Reason string `json:"reason"`
}

type k8sStateTerminated struct {
	ExitCode int    `json:"exitCode"`
	Reason   string `json:"reason"`
}

func (a *KubernetesAdapter) fetchJobs(ctx context.Context) ([]k8sJob, error) {
	url := fmt.Sprintf("%s/apis/batch/v1/namespaces/%s/jobs", a.cfg.APIServer, a.cfg.Namespace)
	var list k8sJobList
	if err := a.doGet(ctx, url, &list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

func (a *KubernetesAdapter) fetchPods(ctx context.Context) ([]k8sPod, error) {
	url := fmt.Sprintf("%s/api/v1/namespaces/%s/pods?labelSelector=job-name", a.cfg.APIServer, a.cfg.Namespace)
	var list k8sPodList
	if err := a.doGet(ctx, url, &list); err != nil {
		return nil, err
	}
	return list.Items, nil
}

func (a *KubernetesAdapter) doGet(ctx context.Context, url string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if a.cfg.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.BearerToken)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("k8s API returned %d: %s", resp.StatusCode, string(body))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func mapJobStatus(job k8sJob) string {
	if job.Status.Failed > 0 {
		return string(domain.QueueStatusStalled)
	}
	if job.Status.Active > 0 {
		return string(domain.QueueStatusHealthy)
	}
	if job.Status.Succeeded > 0 {
		return string(domain.QueueStatusHealthy)
	}
	return string(domain.QueueStatusUnknown)
}

func mapPodStatus(pod k8sPod) string {
	switch pod.Status.Phase {
	case "Running":
		return string(domain.WorkerStatusBusy)
	case "Succeeded":
		return string(domain.WorkerStatusIdle)
	case "Failed":
		return string(domain.WorkerStatusOffline)
	case "Pending":
		return string(domain.WorkerStatusIdle)
	default:
		return string(domain.WorkerStatusUnknown)
	}
}

func occupancyFromPodPhase(phase string) float64 {
	switch phase {
	case "Running":
		return 1.0
	case "Pending":
		return 0.0
	default:
		return 0.0
	}
}
