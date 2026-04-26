# Kubernetes CRD Deployment

This directory contains Custom Resource Definitions (CRDs) and examples for running WorkerGraph on Kubernetes.

## Files

### workergraphconfig-crd.yaml

Defines the `WorkerGraphConfig` CRD (`workergraphconfigs.workergraph.io`), which allows you to declaratively configure WorkerGraph adapter and detection settings as a Kubernetes-native resource.

**Key fields:**

- `spec.adapters` — list of adapters to enable (name, type, Redis address, poll interval, etc.)
- `spec.detection` — detection engine thresholds (backlog growth, retry storm, stalled queue, heartbeat gap)
- `spec.notifications` — Slack webhook and PagerDuty routing key for alerts

**Short name:** `wgc`

```bash
kubectl apply -f workergraphconfig-crd.yaml
```

### workergraphscaler-crd.yaml

Defines the `WorkerGraphScaler` CRD (`workergraphscalers.workergraph.io`), which enables queue-aware autoscaling of worker deployments based on WorkerGraph metrics (backlog depth, retry rate, SLO targets).

**Key fields:**

- `spec.queueSelector` — label selector to match queues
- `spec.scaleTargetRef` — the Deployment (or other workload) to scale
- `spec.minReplicas` / `spec.maxReplicas` — replica bounds
- `spec.targetBacklog` — target backlog depth that triggers scaling
- `spec.targetRetryRate` — target retry rate threshold
- `spec.cooldownPeriod` — minimum time between scaling actions
- `spec.blastRadiusLimit` — maximum fraction of replicas changed per scaling event
- `spec.dryRun` — when true, log scaling decisions without executing them

**Short name:** `wgs`

```bash
kubectl apply -f workergraphscaler-crd.yaml
```

### example-scaler.yaml

A working example that demonstrates:

1. A `WorkerGraphScaler` resource that scales a Sidekiq worker Deployment based on the `orders` queue backlog
2. The corresponding KEDA `ScaledObject` that WorkerGraph's operator auto-generates from the scaler spec

**Usage:**

```bash
# Install the CRDs first
kubectl apply -f workergraphconfig-crd.yaml
kubectl apply -f workergraphscaler-crd.yaml

# Apply the example scaler
kubectl apply -f example-scaler.yaml
```

## Prerequisites

- Kubernetes 1.24+
- KEDA installed in the cluster (for the auto-generated ScaledObject)
- WorkerGraph operator running (manages reconciliation of CRDs)
