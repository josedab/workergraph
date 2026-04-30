// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package operator implements a Kubernetes operator for managing WorkerGraph
// resources via Custom Resource Definitions.
package operator

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// CRDKind identifies the type of WorkerGraph custom resource.
type CRDKind string

const (
	KindWorkerGraph    CRDKind = "WorkerGraph"
	KindQueueMonitor   CRDKind = "QueueMonitor"
	KindPlaybookPolicy CRDKind = "PlaybookPolicy"
)

// WorkerGraphSpec defines the desired state of a WorkerGraph deployment.
type WorkerGraphSpec struct {
	Adapters       []AdapterSpec       `json:"adapters" yaml:"adapters"`
	Detection      DetectionSpec       `json:"detection" yaml:"detection"`
	Notifications  []NotificationSpec  `json:"notifications" yaml:"notifications"`
	Database       DatabaseSpec        `json:"database" yaml:"database"`
	WorkspaceID    string              `json:"workspaceId" yaml:"workspaceId"`
	Labels         map[string]string   `json:"labels,omitempty" yaml:"labels,omitempty"`
}

// AdapterSpec configures a queue adapter within the operator.
type AdapterSpec struct {
	Name         string            `json:"name" yaml:"name"`
	Type         string            `json:"type" yaml:"type"`
	RedisAddr    string            `json:"redisAddr,omitempty" yaml:"redisAddr,omitempty"`
	Namespace    string            `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	PollInterval string            `json:"pollInterval,omitempty" yaml:"pollInterval,omitempty"`
	DemoMode     bool              `json:"demoMode,omitempty" yaml:"demoMode,omitempty"`
	Labels       map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
}

// DetectionSpec configures anomaly detection thresholds.
type DetectionSpec struct {
	BacklogThreshold int     `json:"backlogThreshold" yaml:"backlogThreshold"`
	RetryRateLimit   float64 `json:"retryRateLimit" yaml:"retryRateLimit"`
	StallTimeout     string  `json:"stallTimeout" yaml:"stallTimeout"`
}

// NotificationSpec configures a notification channel.
type NotificationSpec struct {
	Type       string `json:"type" yaml:"type"`
	WebhookURL string `json:"webhookUrl,omitempty" yaml:"webhookUrl,omitempty"`
	RoutingKey string `json:"routingKey,omitempty" yaml:"routingKey,omitempty"`
	APIKey     string `json:"apiKey,omitempty" yaml:"apiKey,omitempty"`
}

// DatabaseSpec configures storage backend.
type DatabaseSpec struct {
	Driver string `json:"driver" yaml:"driver"`
	DSN    string `json:"dsn,omitempty" yaml:"dsn,omitempty"`
}

// QueueMonitorSpec defines a queue monitoring policy.
type QueueMonitorSpec struct {
	QueueSelector map[string]string `json:"queueSelector" yaml:"queueSelector"`
	Thresholds    MonitorThresholds `json:"thresholds" yaml:"thresholds"`
	AlertPolicy   string            `json:"alertPolicy" yaml:"alertPolicy"`
}

// MonitorThresholds defines queue health thresholds.
type MonitorThresholds struct {
	MaxBacklog      int           `json:"maxBacklog" yaml:"maxBacklog"`
	MaxRetryRate    float64       `json:"maxRetryRate" yaml:"maxRetryRate"`
	MaxDrainTime    time.Duration `json:"maxDrainTime" yaml:"maxDrainTime"`
	MinWorkerCount  int           `json:"minWorkerCount" yaml:"minWorkerCount"`
}

// PlaybookPolicySpec defines a playbook policy for automated remediation.
type PlaybookPolicySpec struct {
	PlaybookRef    string            `json:"playbookRef" yaml:"playbookRef"`
	TargetSelector map[string]string `json:"targetSelector" yaml:"targetSelector"`
	ApprovalMode   string            `json:"approvalMode" yaml:"approvalMode"`
	DryRun         bool              `json:"dryRun" yaml:"dryRun"`
}

// CRDStatus represents the reconciliation status of a custom resource.
type CRDStatus struct {
	Phase       string    `json:"phase"`
	Message     string    `json:"message"`
	LastSyncAt  time.Time `json:"lastSyncAt"`
	Conditions  []StatusCondition `json:"conditions,omitempty"`
}

// StatusCondition represents a condition in the resource status.
type StatusCondition struct {
	Type    string    `json:"type"`
	Status  string    `json:"status"`
	Reason  string    `json:"reason"`
	Message string    `json:"message"`
	LastTransitionTime time.Time `json:"lastTransitionTime"`
}

// CustomResource represents a WorkerGraph CRD instance.
type CustomResource struct {
	Kind      CRDKind           `json:"kind"`
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Labels    map[string]string `json:"labels,omitempty"`
	Spec      interface{}       `json:"spec"`
	Status    CRDStatus         `json:"status"`
}

// Reconciler handles the reconciliation loop for WorkerGraph CRDs.
type Reconciler struct {
	mu        sync.RWMutex
	resources map[string]*CustomResource
	handlers  map[CRDKind]ReconcileHandler
	interval  time.Duration
}

// ReconcileHandler processes a single custom resource during reconciliation.
type ReconcileHandler func(ctx context.Context, cr *CustomResource) error

// NewReconciler creates a new operator reconciler.
func NewReconciler(interval time.Duration) *Reconciler {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	return &Reconciler{
		resources: make(map[string]*CustomResource),
		handlers:  make(map[CRDKind]ReconcileHandler),
		interval:  interval,
	}
}

// RegisterHandler registers a reconciliation handler for a CRD kind.
func (r *Reconciler) RegisterHandler(kind CRDKind, handler ReconcileHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[kind] = handler
}

// Apply adds or updates a custom resource for reconciliation.
func (r *Reconciler) Apply(cr *CustomResource) error {
	if cr.Name == "" {
		return fmt.Errorf("operator: resource name is required")
	}
	if cr.Kind == "" {
		return fmt.Errorf("operator: resource kind is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	key := resourceKey(cr.Kind, cr.Namespace, cr.Name)
	cr.Status = CRDStatus{Phase: "Pending", Message: "awaiting reconciliation", LastSyncAt: time.Now().UTC()}
	r.resources[key] = cr
	return nil
}

// Delete removes a custom resource.
func (r *Reconciler) Delete(kind CRDKind, namespace, name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := resourceKey(kind, namespace, name)
	_, exists := r.resources[key]
	delete(r.resources, key)
	return exists
}

// Get retrieves a custom resource.
func (r *Reconciler) Get(kind CRDKind, namespace, name string) (*CustomResource, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := resourceKey(kind, namespace, name)
	cr, ok := r.resources[key]
	return cr, ok
}

// List returns all resources of a given kind.
func (r *Reconciler) List(kind CRDKind) []*CustomResource {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []*CustomResource
	for _, cr := range r.resources {
		if cr.Kind == kind {
			result = append(result, cr)
		}
	}
	return result
}

// Run starts the reconciliation loop.
func (r *Reconciler) Run(ctx context.Context) error {
	slog.Info("operator: starting reconciliation loop", "interval", r.interval)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	// Initial reconciliation
	r.reconcileAll(ctx)

	for {
		select {
		case <-ctx.Done():
			slog.Info("operator: reconciliation loop stopped")
			return ctx.Err()
		case <-ticker.C:
			r.reconcileAll(ctx)
		}
	}
}

func (r *Reconciler) reconcileAll(ctx context.Context) {
	r.mu.Lock()
	resources := make([]*CustomResource, 0, len(r.resources))
	for _, cr := range r.resources {
		resources = append(resources, cr)
	}
	r.mu.Unlock()

	for _, cr := range resources {
		r.mu.RLock()
		handler, ok := r.handlers[cr.Kind]
		r.mu.RUnlock()

		if !ok {
			continue
		}

		if err := handler(ctx, cr); err != nil {
			slog.Error("operator: reconciliation failed",
				"kind", cr.Kind,
				"name", cr.Name,
				"error", err,
			)
			r.mu.Lock()
			cr.Status = CRDStatus{
				Phase:      "Error",
				Message:    err.Error(),
				LastSyncAt: time.Now().UTC(),
			}
			r.mu.Unlock()
		} else {
			r.mu.Lock()
			cr.Status = CRDStatus{
				Phase:      "Ready",
				Message:    "reconciliation successful",
				LastSyncAt: time.Now().UTC(),
			}
			r.mu.Unlock()
		}
	}
}

func resourceKey(kind CRDKind, namespace, name string) string {
	if namespace == "" {
		namespace = "default"
	}
	return fmt.Sprintf("%s/%s/%s", kind, namespace, name)
}

// DefaultWorkerGraphHandler returns a reconcile handler for WorkerGraph resources.
func DefaultWorkerGraphHandler() ReconcileHandler {
	return func(ctx context.Context, cr *CustomResource) error {
		spec, ok := cr.Spec.(*WorkerGraphSpec)
		if !ok {
			return fmt.Errorf("operator: invalid spec type for WorkerGraph")
		}
		slog.Info("operator: reconciling WorkerGraph",
			"name", cr.Name,
			"namespace", cr.Namespace,
			"adapters", len(spec.Adapters),
			"workspace", spec.WorkspaceID,
		)
		// Validate adapter configurations
		for _, adapter := range spec.Adapters {
			if adapter.Name == "" || adapter.Type == "" {
				return fmt.Errorf("operator: adapter name and type are required")
			}
			validTypes := []string{"sidekiq", "celery", "bullmq", "kubernetes", "temporal", "sqs", "kafka"}
			valid := false
			for _, t := range validTypes {
				if strings.EqualFold(adapter.Type, t) {
					valid = true
					break
				}
			}
			if !valid {
				return fmt.Errorf("operator: unknown adapter type %q", adapter.Type)
			}
		}
		return nil
	}
}

// DefaultQueueMonitorHandler returns a reconcile handler for QueueMonitor resources.
func DefaultQueueMonitorHandler() ReconcileHandler {
	return func(ctx context.Context, cr *CustomResource) error {
		spec, ok := cr.Spec.(*QueueMonitorSpec)
		if !ok {
			return fmt.Errorf("operator: invalid spec type for QueueMonitor")
		}
		slog.Info("operator: reconciling QueueMonitor",
			"name", cr.Name,
			"max_backlog", spec.Thresholds.MaxBacklog,
			"alert_policy", spec.AlertPolicy,
		)
		return nil
	}
}

// DefaultPlaybookPolicyHandler returns a reconcile handler for PlaybookPolicy resources.
func DefaultPlaybookPolicyHandler() ReconcileHandler {
	return func(ctx context.Context, cr *CustomResource) error {
		spec, ok := cr.Spec.(*PlaybookPolicySpec)
		if !ok {
			return fmt.Errorf("operator: invalid spec type for PlaybookPolicy")
		}
		slog.Info("operator: reconciling PlaybookPolicy",
			"name", cr.Name,
			"playbook_ref", spec.PlaybookRef,
			"approval_mode", spec.ApprovalMode,
			"dry_run", spec.DryRun,
		)
		return nil
	}
}
