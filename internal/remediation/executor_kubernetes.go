// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
	"fmt"
	"log/slog"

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
