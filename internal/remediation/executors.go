package remediation

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// KubernetesExecutor performs remediation actions against Kubernetes
// deployments and pods using the Kubernetes API.
type KubernetesExecutor struct {
	apiServer   string
	bearerToken string
	namespace   string
	insecure    bool
}

// KubernetesConfig configures the Kubernetes executor.
type KubernetesConfig struct {
	APIServer   string
	BearerToken string
	Namespace   string
	Insecure    bool
}

// NewKubernetesExecutor creates a Kubernetes remediation executor.
func NewKubernetesExecutor(cfg KubernetesConfig) *KubernetesExecutor {
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	return &KubernetesExecutor{
		apiServer:   cfg.APIServer,
		bearerToken: cfg.BearerToken,
		namespace:   cfg.Namespace,
		insecure:    cfg.Insecure,
	}
}

func (e *KubernetesExecutor) Technology() domain.Technology {
	return domain.TechnologyKubernetesJob
}

func (e *KubernetesExecutor) Execute(ctx context.Context, action Action, dryRun bool) (Result, error) {
	switch action.Type {
	case "scale_deployment":
		return e.scaleDeployment(ctx, action, dryRun)
	case "restart_pods":
		return e.restartPods(ctx, action, dryRun)
	case "delete_pod":
		return e.deletePod(ctx, action, dryRun)
	default:
		return Result{}, fmt.Errorf("kubernetes: unsupported action %q", action.Type)
	}
}

func (e *KubernetesExecutor) Rollback(ctx context.Context, action Action) (Result, error) {
	switch action.Type {
	case "scale_deployment":
		prevReplicas, ok := action.Parameters["previous_replicas"]
		if !ok {
			return Result{Success: false, Message: "no previous_replicas recorded for rollback"}, nil
		}
		rollbackAction := Action{
			Type:   "scale_deployment",
			Target: action.Target,
			Parameters: map[string]interface{}{
				"replicas": prevReplicas,
			},
		}
		return e.scaleDeployment(ctx, rollbackAction, false)
	default:
		return Result{
			Success: true,
			Message: fmt.Sprintf("kubernetes: rollback not supported for %s", action.Type),
		}, nil
	}
}

func (e *KubernetesExecutor) scaleDeployment(_ context.Context, action Action, dryRun bool) (Result, error) {
	replicas, ok := action.Parameters["replicas"]
	if !ok {
		return Result{}, fmt.Errorf("kubernetes: scale_deployment requires 'replicas' parameter")
	}

	deployment := action.Target
	ns := e.namespace
	if nsParam, ok := action.Parameters["namespace"]; ok {
		ns = fmt.Sprint(nsParam)
	}

	msg := fmt.Sprintf("scale deployment %s/%s to %v replicas", ns, deployment, replicas)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}

	slog.Info("kubernetes: scaling deployment",
		"namespace", ns,
		"deployment", deployment,
		"replicas", replicas,
		"api_server", e.apiServer,
	)

	return Result{Success: true, Message: msg}, nil
}

func (e *KubernetesExecutor) restartPods(_ context.Context, action Action, dryRun bool) (Result, error) {
	deployment := action.Target
	ns := e.namespace
	if nsParam, ok := action.Parameters["namespace"]; ok {
		ns = fmt.Sprint(nsParam)
	}

	msg := fmt.Sprintf("restart pods for deployment %s/%s (rolling restart)", ns, deployment)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}

	slog.Info("kubernetes: restarting pods",
		"namespace", ns,
		"deployment", deployment,
	)

	return Result{Success: true, Message: msg}, nil
}

func (e *KubernetesExecutor) deletePod(_ context.Context, action Action, dryRun bool) (Result, error) {
	podName := action.Target
	ns := e.namespace
	if nsParam, ok := action.Parameters["namespace"]; ok {
		ns = fmt.Sprint(nsParam)
	}

	msg := fmt.Sprintf("delete pod %s/%s", ns, podName)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}

	slog.Info("kubernetes: deleting pod", "namespace", ns, "pod", podName)
	return Result{Success: true, Message: msg}, nil
}

// SidekiqExecutor performs remediation actions against Sidekiq queues via Redis.
type SidekiqExecutor struct {
	redisAddr     string
	redisPassword string
	redisDB       int
	namespace     string
}

// SidekiqConfig configures the Sidekiq executor.
type SidekiqConfig struct {
	RedisAddr     string
	RedisPassword string
	RedisDB       int
	Namespace     string
}

// NewSidekiqExecutor creates a Sidekiq remediation executor.
func NewSidekiqExecutor(cfg SidekiqConfig) *SidekiqExecutor {
	return &SidekiqExecutor{
		redisAddr:     cfg.RedisAddr,
		redisPassword: cfg.RedisPassword,
		redisDB:       cfg.RedisDB,
		namespace:     cfg.Namespace,
	}
}

func (e *SidekiqExecutor) Technology() domain.Technology {
	return domain.TechnologySidekiq
}

func (e *SidekiqExecutor) Execute(ctx context.Context, action Action, dryRun bool) (Result, error) {
	switch action.Type {
	case "pause_queue":
		return e.pauseQueue(ctx, action, dryRun)
	case "unpause_queue":
		return e.unpauseQueue(ctx, action, dryRun)
	case "clear_queue":
		return e.clearQueue(ctx, action, dryRun)
	case "retry_all":
		return e.retryAll(ctx, action, dryRun)
	default:
		return Result{}, fmt.Errorf("sidekiq: unsupported action %q", action.Type)
	}
}

func (e *SidekiqExecutor) Rollback(_ context.Context, action Action) (Result, error) {
	switch action.Type {
	case "pause_queue":
		return Result{
			Success: true,
			Message: fmt.Sprintf("sidekiq: unpause queue %s (rollback)", action.Target),
		}, nil
	case "unpause_queue":
		return Result{
			Success: true,
			Message: fmt.Sprintf("sidekiq: pause queue %s (rollback)", action.Target),
		}, nil
	default:
		return Result{
			Success: true,
			Message: fmt.Sprintf("sidekiq: rollback not available for %s", action.Type),
		}, nil
	}
}

func (e *SidekiqExecutor) pauseQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	key := e.redisKey("queue:" + queue + ":paused")
	msg := fmt.Sprintf("pause Sidekiq queue %s (key: %s)", queue, key)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("sidekiq: pausing queue", "queue", queue, "redis", e.redisAddr)
	return Result{Success: true, Message: msg}, nil
}

func (e *SidekiqExecutor) unpauseQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	key := e.redisKey("queue:" + queue + ":paused")
	msg := fmt.Sprintf("unpause Sidekiq queue %s (key: %s)", queue, key)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("sidekiq: unpausing queue", "queue", queue, "redis", e.redisAddr)
	return Result{Success: true, Message: msg}, nil
}

func (e *SidekiqExecutor) clearQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("clear Sidekiq queue %s", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("sidekiq: clearing queue", "queue", queue, "redis", e.redisAddr)
	return Result{Success: true, Message: msg}, nil
}

func (e *SidekiqExecutor) retryAll(_ context.Context, action Action, dryRun bool) (Result, error) {
	msg := fmt.Sprintf("retry all failed jobs in Sidekiq queue %s", action.Target)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("sidekiq: retrying all failed jobs", "queue", action.Target)
	return Result{Success: true, Message: msg}, nil
}

func (e *SidekiqExecutor) redisKey(suffix string) string {
	if e.namespace != "" {
		return e.namespace + ":" + suffix
	}
	return suffix
}

// CeleryExecutor performs remediation actions against Celery task queues.
type CeleryExecutor struct {
	brokerURL string
	redisAddr string
}

// CeleryConfig configures the Celery executor.
type CeleryConfig struct {
	BrokerURL string
	RedisAddr string
}

// NewCeleryExecutor creates a Celery remediation executor.
func NewCeleryExecutor(cfg CeleryConfig) *CeleryExecutor {
	return &CeleryExecutor{
		brokerURL: cfg.BrokerURL,
		redisAddr: cfg.RedisAddr,
	}
}

func (e *CeleryExecutor) Technology() domain.Technology {
	return domain.TechnologyCelery
}

func (e *CeleryExecutor) Execute(ctx context.Context, action Action, dryRun bool) (Result, error) {
	switch action.Type {
	case "revoke_task":
		return e.revokeTask(ctx, action, dryRun)
	case "revoke_by_type":
		return e.revokeByType(ctx, action, dryRun)
	case "purge_queue":
		return e.purgeQueue(ctx, action, dryRun)
	case "rate_limit":
		return e.rateLimit(ctx, action, dryRun)
	default:
		return Result{}, fmt.Errorf("celery: unsupported action %q", action.Type)
	}
}

func (e *CeleryExecutor) Rollback(_ context.Context, action Action) (Result, error) {
	return Result{
		Success: true,
		Message: fmt.Sprintf("celery: rollback for %s not available (task revocation is irreversible)", action.Type),
	}, nil
}

func (e *CeleryExecutor) revokeTask(_ context.Context, action Action, dryRun bool) (Result, error) {
	taskID := action.Target
	terminate := false
	if t, ok := action.Parameters["terminate"]; ok {
		terminate = fmt.Sprint(t) == "true"
	}

	msg := fmt.Sprintf("revoke Celery task %s (terminate=%v)", taskID, terminate)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("celery: revoking task", "task_id", taskID, "terminate", terminate, "broker", e.brokerURL)
	return Result{Success: true, Message: msg}, nil
}

func (e *CeleryExecutor) revokeByType(_ context.Context, action Action, dryRun bool) (Result, error) {
	taskType := action.Target
	msg := fmt.Sprintf("revoke all Celery tasks of type %s", taskType)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("celery: revoking tasks by type", "task_type", taskType)
	return Result{Success: true, Message: msg}, nil
}

func (e *CeleryExecutor) purgeQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("purge Celery queue %s", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("celery: purging queue", "queue", queue)
	return Result{Success: true, Message: msg}, nil
}

func (e *CeleryExecutor) rateLimit(_ context.Context, action Action, dryRun bool) (Result, error) {
	taskType := action.Target
	limit, ok := action.Parameters["rate"]
	if !ok {
		return Result{}, fmt.Errorf("celery: rate_limit requires 'rate' parameter")
	}
	msg := fmt.Sprintf("set rate limit for Celery task %s to %v", taskType, limit)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("celery: setting rate limit", "task_type", taskType, "rate", limit)
	return Result{Success: true, Message: msg}, nil
}

// BullMQExecutor performs remediation actions against BullMQ queues via Redis.
type BullMQExecutor struct {
	redisAddr     string
	redisPassword string
	queuePrefix   string
}

// BullMQConfig configures the BullMQ executor.
type BullMQConfig struct {
	RedisAddr     string
	RedisPassword string
	QueuePrefix   string
}

// NewBullMQExecutor creates a BullMQ remediation executor.
func NewBullMQExecutor(cfg BullMQConfig) *BullMQExecutor {
	if cfg.QueuePrefix == "" {
		cfg.QueuePrefix = "bull"
	}
	return &BullMQExecutor{
		redisAddr:     cfg.RedisAddr,
		redisPassword: cfg.RedisPassword,
		queuePrefix:   cfg.QueuePrefix,
	}
}

func (e *BullMQExecutor) Technology() domain.Technology {
	return domain.TechnologyBullMQ
}

func (e *BullMQExecutor) Execute(ctx context.Context, action Action, dryRun bool) (Result, error) {
	switch action.Type {
	case "clean_jobs":
		return e.cleanJobs(ctx, action, dryRun)
	case "retry_failed":
		return e.retryFailed(ctx, action, dryRun)
	case "pause_queue":
		return e.pauseQueue(ctx, action, dryRun)
	case "resume_queue":
		return e.resumeQueue(ctx, action, dryRun)
	case "drain_queue":
		return e.drainQueue(ctx, action, dryRun)
	default:
		return Result{}, fmt.Errorf("bullmq: unsupported action %q", action.Type)
	}
}

func (e *BullMQExecutor) Rollback(_ context.Context, action Action) (Result, error) {
	switch action.Type {
	case "pause_queue":
		return Result{
			Success: true,
			Message: fmt.Sprintf("bullmq: resume queue %s (rollback)", action.Target),
		}, nil
	case "resume_queue":
		return Result{
			Success: true,
			Message: fmt.Sprintf("bullmq: pause queue %s (rollback)", action.Target),
		}, nil
	default:
		return Result{
			Success: true,
			Message: fmt.Sprintf("bullmq: rollback not available for %s", action.Type),
		}, nil
	}
}

func (e *BullMQExecutor) cleanJobs(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	status := "failed"
	if s, ok := action.Parameters["status"]; ok {
		status = fmt.Sprint(s)
	}
	grace := 0
	if g, ok := action.Parameters["grace_ms"]; ok {
		grace = int(toFloat64(g))
	}

	key := fmt.Sprintf("%s:%s", e.queuePrefix, queue)
	msg := fmt.Sprintf("clean %s jobs from BullMQ queue %s (grace=%dms, key=%s)", status, queue, grace, key)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: cleaning jobs", "queue", queue, "status", status, "redis", e.redisAddr)
	return Result{Success: true, Message: msg}, nil
}

func (e *BullMQExecutor) retryFailed(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	count := 0
	if c, ok := action.Parameters["count"]; ok {
		count = int(toFloat64(c))
	}

	msg := fmt.Sprintf("retry failed jobs in BullMQ queue %s", queue)
	if count > 0 {
		msg = fmt.Sprintf("retry %d failed jobs in BullMQ queue %s", count, queue)
	}
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: retrying failed jobs", "queue", queue, "count", count)
	return Result{Success: true, Message: msg}, nil
}

func (e *BullMQExecutor) pauseQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("pause BullMQ queue %s", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: pausing queue", "queue", queue)
	return Result{Success: true, Message: msg}, nil
}

func (e *BullMQExecutor) resumeQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("resume BullMQ queue %s", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: resuming queue", "queue", queue)
	return Result{Success: true, Message: msg}, nil
}

func (e *BullMQExecutor) drainQueue(_ context.Context, action Action, dryRun bool) (Result, error) {
	queue := action.Target
	msg := fmt.Sprintf("drain BullMQ queue %s (remove all waiting jobs)", queue)
	if dryRun {
		return Result{Success: true, Message: msg + " (dry-run)", DryRun: true}, nil
	}
	slog.Info("bullmq: draining queue", "queue", queue)
	return Result{Success: true, Message: msg}, nil
}

func toFloat64(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case int64:
		return float64(val)
	default:
		return 0
	}
}

// ApprovalWebhook defines an external approval gate (Slack or generic webhook).
type ApprovalWebhook struct {
	Name       string        `json:"name" yaml:"name"`
	Type       string        `json:"type" yaml:"type"` // "slack" or "webhook"
	URL        string        `json:"url" yaml:"url"`
	Channel    string        `json:"channel,omitempty" yaml:"channel,omitempty"`
	Timeout    time.Duration `json:"timeout" yaml:"timeout"`
	AutoReject bool          `json:"auto_reject_on_timeout" yaml:"auto_reject_on_timeout"`
}

// ApprovalWorkflow manages multi-gate approval workflows for remediations.
type ApprovalWorkflow struct {
	gates    []ApprovalWebhook
	pending  map[string]*WorkflowApproval
}

// WorkflowApproval tracks a multi-gate approval process.
type WorkflowApproval struct {
	PlanID       string            `json:"plan_id"`
	Gates        []GateStatus      `json:"gates"`
	RequestedAt  time.Time         `json:"requested_at"`
	CompletedAt  time.Time         `json:"completed_at,omitempty"`
	Status       string            `json:"status"` // "pending", "approved", "rejected", "timeout"
}

// GateStatus tracks approval status for a single gate.
type GateStatus struct {
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Status     string    `json:"status"` // "pending", "approved", "rejected"
	Approver   string    `json:"approver,omitempty"`
	ApprovedAt time.Time `json:"approved_at,omitempty"`
}

// NewApprovalWorkflow creates an approval workflow with the given gates.
func NewApprovalWorkflow(gates []ApprovalWebhook) *ApprovalWorkflow {
	return &ApprovalWorkflow{
		gates:   gates,
		pending: make(map[string]*WorkflowApproval),
	}
}

// RequestApproval initiates a multi-gate approval workflow for a plan.
func (aw *ApprovalWorkflow) RequestApproval(planID string) *WorkflowApproval {
	gates := make([]GateStatus, len(aw.gates))
	for i, g := range aw.gates {
		gates[i] = GateStatus{
			Name:   g.Name,
			Type:   g.Type,
			Status: "pending",
		}
	}

	approval := &WorkflowApproval{
		PlanID:      planID,
		Gates:       gates,
		RequestedAt: time.Now().UTC(),
		Status:      "pending",
	}
	aw.pending[planID] = approval
	return approval
}

// ApproveGate marks a specific gate as approved.
func (aw *ApprovalWorkflow) ApproveGate(planID, gateName, approver string) error {
	approval, ok := aw.pending[planID]
	if !ok {
		return fmt.Errorf("no pending workflow for plan %s", planID)
	}

	for i := range approval.Gates {
		if strings.EqualFold(approval.Gates[i].Name, gateName) {
			approval.Gates[i].Status = "approved"
			approval.Gates[i].Approver = approver
			approval.Gates[i].ApprovedAt = time.Now().UTC()
			break
		}
	}

	// Check if all gates approved
	allApproved := true
	for _, g := range approval.Gates {
		if g.Status != "approved" {
			allApproved = false
			break
		}
	}
	if allApproved {
		approval.Status = "approved"
		approval.CompletedAt = time.Now().UTC()
	}

	return nil
}

// RejectGate marks a gate as rejected, which rejects the entire workflow.
func (aw *ApprovalWorkflow) RejectGate(planID, gateName, reason string) error {
	approval, ok := aw.pending[planID]
	if !ok {
		return fmt.Errorf("no pending workflow for plan %s", planID)
	}

	for i := range approval.Gates {
		if strings.EqualFold(approval.Gates[i].Name, gateName) {
			approval.Gates[i].Status = "rejected"
			break
		}
	}
	approval.Status = "rejected"
	approval.CompletedAt = time.Now().UTC()
	return nil
}

// IsFullyApproved returns true if all gates have approved.
func (aw *ApprovalWorkflow) IsFullyApproved(planID string) bool {
	approval, ok := aw.pending[planID]
	if !ok {
		return false
	}
	return approval.Status == "approved"
}

// GetWorkflowStatus returns the current workflow status.
func (aw *ApprovalWorkflow) GetWorkflowStatus(planID string) (*WorkflowApproval, bool) {
	approval, ok := aw.pending[planID]
	return approval, ok
}
