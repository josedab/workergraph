// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package temporaladapter implements the WorkerGraph adapter for Temporal workflows.
package temporaladapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config configures the Temporal adapter.
type Config struct {
	HostPort     string        `yaml:"host_port"`
	Namespace    string        `yaml:"namespace"`
	PollInterval time.Duration `yaml:"poll_interval"`
	WorkspaceID  string        `yaml:"workspace_id"`
	DemoMode     bool          `yaml:"demo_mode"`
	APIURL       string        `yaml:"api_url"`
}

// TemporalAdapter polls Temporal for workflow and activity status,
// mapping Workflow → Queue, Activity → Job, Worker → Worker.
type TemporalAdapter struct {
	cfg    Config
	seq    uint64
	client *http.Client
}

// New creates a new Temporal adapter.
func New(cfg Config) *TemporalAdapter {
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "temporal"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 15 * time.Second
	}
	return &TemporalAdapter{
		cfg:    cfg,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (a *TemporalAdapter) Name() string { return "temporal" }
func (a *TemporalAdapter) Kind() string { return string(domain.TechnologyTemporal) }

func (a *TemporalAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	if a.cfg.DemoMode {
		return a.demoPoll(ctx, since)
	}
	return a.livePoll(ctx, since)
}

// temporalWorkflowList represents Temporal's workflow listing response.
type temporalWorkflowList struct {
	Executions []temporalWorkflow `json:"executions"`
}

type temporalWorkflow struct {
	Execution struct {
		WorkflowID string `json:"workflow_id"`
		RunID      string `json:"run_id"`
	} `json:"execution"`
	Type struct {
		Name string `json:"name"`
	} `json:"type"`
	Status    string    `json:"status"`
	StartTime time.Time `json:"start_time"`
	TaskQueue string    `json:"task_queue"`
}

// temporalTaskQueueStatus represents Temporal task queue poll response.
type temporalTaskQueueStatus struct {
	Pollers []temporalPoller `json:"pollers"`
	TaskQueueStatus struct {
		BacklogCountHint int64 `json:"backlog_count_hint"`
	} `json:"task_queue_status"`
}

type temporalPoller struct {
	Identity     string    `json:"identity"`
	LastAccessTime time.Time `json:"last_access_time"`
}

func (a *TemporalAdapter) livePoll(ctx context.Context, _ time.Time) ([]domain.Envelope, error) {
	now := time.Now().UTC()
	var envelopes []domain.Envelope

	apiURL := a.cfg.APIURL
	if apiURL == "" {
		apiURL = fmt.Sprintf("http://%s", a.cfg.HostPort)
	}

	// Query Temporal HTTP API for open workflows
	workflowsURL := fmt.Sprintf("%s/api/v1/namespaces/%s/workflows?status=RUNNING&maximum_page_size=100", apiURL, a.cfg.Namespace)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, workflowsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("temporal: create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("temporal: workflow list failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("temporal: read response: %w", err)
	}

	var wfList temporalWorkflowList
	if err := json.Unmarshal(body, &wfList); err != nil {
		return nil, fmt.Errorf("temporal: parse workflows: %w", err)
	}

	// Group workflows by type as queues
	typeCounts := make(map[string]int)
	typeQueues := make(map[string]string)
	for _, wf := range wfList.Executions {
		typeName := wf.Type.Name
		if typeName == "" {
			typeName = "unknown"
		}
		typeCounts[typeName]++
		if wf.TaskQueue != "" {
			typeQueues[typeName] = wf.TaskQueue
		}
	}

	for typeName, count := range typeCounts {
		queueID := fmt.Sprintf("%s:%s:wf-%s", a.cfg.WorkspaceID, a.cfg.Namespace, typeName)
		status := string(domain.QueueStatusHealthy)
		if count > 15 {
			status = string(domain.QueueStatusDegraded)
		}
		if count > 50 {
			status = string(domain.QueueStatusStalled)
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("temporal-wf-%s-%d", typeName, now.UnixNano()),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyTemporal, AdapterVersion: "live", Cluster: a.cfg.HostPort},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":            typeName,
				"environment":     "production",
				"status":          status,
				"backlog_depth":   count,
				"workflow_type":   typeName,
				"namespace":       a.cfg.Namespace,
				"task_queue":      typeQueues[typeName],
			},
		})

		// Create job envelopes for running workflows
		for _, wf := range wfList.Executions {
			if wf.Type.Name == typeName {
				activityID := fmt.Sprintf("%s:activity-%s", queueID, wf.Execution.WorkflowID)
				envelopes = append(envelopes, domain.Envelope{
					EventID:     fmt.Sprintf("temporal-activity-%s-%d", wf.Execution.WorkflowID, now.UnixNano()),
					WorkspaceID: a.cfg.WorkspaceID,
					Source:      domain.SourceInfo{Technology: domain.TechnologyTemporal, AdapterVersion: "live"},
					EntityType:  "job",
					EntityID:    activityID,
					EventType:   "job.enqueued",
					OccurredAt:  now,
					Normalized:  domain.NormalizedData{QueueID: queueID, JobID: activityID},
					SourceMetadata: map[string]interface{}{
						"job_type":       fmt.Sprintf("%sActivity", typeName),
						"correlation_id": wf.Execution.RunID,
						"workflow_id":    wf.Execution.WorkflowID,
					},
				})
				break // Only one sample job per type
			}
		}
	}

	return envelopes, nil
}

func (a *TemporalAdapter) demoPoll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	seq := atomic.AddUint64(&a.seq, 1)
	now := time.Now().UTC()

	workflows := []string{"OrderProcessing", "PaymentFlow", "ShippingPipeline"}
	var envelopes []domain.Envelope

	for i, wf := range workflows {
		queueID := fmt.Sprintf("%s:%s:wf-%s", a.cfg.WorkspaceID, a.cfg.Namespace, wf)
		backlog := 5 + int(seq%8) + i*3
		status := string(domain.QueueStatusHealthy)
		if backlog > 15 {
			status = string(domain.QueueStatusDegraded)
		}

		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("temporal-wf-%s-%d", wf, seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyTemporal, AdapterVersion: "demo", Cluster: a.cfg.HostPort},
			EntityType:  "queue",
			EntityID:    queueID,
			EventType:   "queue.snapshot",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
			SourceMetadata: map[string]interface{}{
				"name":          wf,
				"environment":   "demo",
				"status":        status,
				"backlog_depth": backlog,
				"workflow_type": wf,
				"namespace":     a.cfg.Namespace,
			},
		})

		// Activity as job
		activityID := fmt.Sprintf("%s:activity-%d", queueID, seq)
		envelopes = append(envelopes, domain.Envelope{
			EventID:     fmt.Sprintf("temporal-activity-%s-%d", wf, seq),
			WorkspaceID: a.cfg.WorkspaceID,
			Source:      domain.SourceInfo{Technology: domain.TechnologyTemporal, AdapterVersion: "demo"},
			EntityType:  "job",
			EntityID:    activityID,
			EventType:   "job.enqueued",
			OccurredAt:  now,
			Normalized:  domain.NormalizedData{QueueID: queueID, JobID: activityID},
			SourceMetadata: map[string]interface{}{
				"job_type":       fmt.Sprintf("%sActivity", wf),
				"correlation_id": fmt.Sprintf("temporal-%d", seq),
			},
		})
	}

	// Worker heartbeat
	workerID := fmt.Sprintf("%s:%s:worker-%d", a.cfg.WorkspaceID, a.cfg.Namespace, (seq%4)+1)
	envelopes = append(envelopes, domain.Envelope{
		EventID:     fmt.Sprintf("temporal-worker-%d", seq),
		WorkspaceID: a.cfg.WorkspaceID,
		Source:      domain.SourceInfo{Technology: domain.TechnologyTemporal, AdapterVersion: "demo"},
		EntityType:  "worker",
		EntityID:    workerID,
		EventType:   "worker.heartbeat",
		OccurredAt:  now,
		Normalized:  domain.NormalizedData{WorkerID: workerID, Status: string(domain.WorkerStatusBusy)},
		SourceMetadata: map[string]interface{}{
			"pool_id":   "temporal-workers",
			"host":      "temporal-worker.local",
			"region":    "us-east-1",
			"occupancy": 0.75,
		},
	})

	return envelopes, nil
}

func (a *TemporalAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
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
				for _, e := range events {
					select {
					case <-ctx.Done():
						return
					case sink <- e:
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

func (a *TemporalAdapter) Health(_ context.Context) (adapter.HealthStatus, error) {
	msg := "temporal demo adapter"
	if !a.cfg.DemoMode {
		msg = fmt.Sprintf("temporal adapter targeting %s", a.cfg.HostPort)
	}
	return adapter.HealthStatus{Healthy: true, Message: msg, LastCheckAt: time.Now().UTC()}, nil
}
