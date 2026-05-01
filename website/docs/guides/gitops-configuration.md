---
title: GitOps Configuration
sidebar_position: 11
---

# GitOps Configuration

WorkerGraph supports Git-based configuration management for policy resources. Define detectors, playbooks, SLOs, routing rules, and baselines as YAML files in a Git repository and let WorkerGraph automatically sync them.

## How It Works

1. **Define** policy resources as YAML files in a directory (or Git repository)
2. **Diff** — the GitOps engine compares desired state against current state
3. **Apply** — new or changed resources are created/updated; unchanged resources are skipped
4. **Sync** — a background loop periodically reloads the directory and applies changes

## Policy Kinds

The following resource kinds are supported:

| Kind | Description |
| --- | --- |
| `Detector` | Custom anomaly detection rules. |
| `Playbook` | Automated incident response plans. |
| `SLO` | Service Level Objective definitions. |
| `RoutingRule` | Alert routing and notification rules. |
| `Baseline` | Queue performance baselines for anomaly detection. |

## YAML Format

Each policy resource follows a Kubernetes-inspired YAML structure:

```yaml
apiVersion: workergraph/v1
kind: Detector
metadata:
  name: high-retry-rate
  namespace: production
  labels:
    team: payments
    environment: production
  annotations:
    description: "Detects queues with abnormally high retry rates"
spec:
  threshold: 0.15
  window: 5m
  queues:
    - "queue-payments"
    - "queue-refunds"
```

### Resource fields

| Field | Type | Description |
| --- | --- | --- |
| `apiVersion` | string | API version (e.g. `workergraph/v1`). |
| `kind` | string | Resource kind: `Detector`, `Playbook`, `SLO`, `RoutingRule`, or `Baseline`. |
| `metadata.name` | string | Unique resource name (required). |
| `metadata.namespace` | string | Logical namespace for grouping. |
| `metadata.labels` | map | Key-value labels for filtering and organization. |
| `metadata.annotations` | map | Arbitrary metadata annotations. |
| `spec` | object | Kind-specific configuration (varies by resource type). |

## Multi-Document Files

Multiple resources can be defined in a single YAML file using `---` document separators:

```yaml
apiVersion: workergraph/v1
kind: SLO
metadata:
  name: payments-latency
spec:
  target: 0.999
  window: 30m
  metric: p95_latency
---
apiVersion: workergraph/v1
kind: Baseline
metadata:
  name: payments-baseline
spec:
  queue_id: "queue-payments"
  avg_throughput: 1200
  avg_latency_ms: 45
```

## Applying Policies

### From a single file

```go
engine := gitops.NewEngine()
resources, err := engine.LoadFile("policies/detectors.yaml")
result := engine.Apply(resources, false)
```

### From a directory

```go
resources, err := engine.LoadDirectory("policies/")
result := engine.Apply(resources, false)
```

### Dry-run mode

Preview changes without applying them:

```go
result := engine.Apply(resources, true)
// result.Diffs shows what would change
// result.Created / result.Updated show counts
```

## Diffing

The GitOps engine computes a diff between desired and current state before applying. Each diff entry shows:

| Field | Description |
| --- | --- |
| `action` | `create`, `update`, or `delete` |
| `resource_kind` | The kind of resource affected |
| `resource_name` | The name of the resource |
| `field` | The specific field that changed (for updates) |
| `current_value` | Current value of the field |
| `desired_value` | Desired value of the field |

## Continuous Sync

Enable automatic syncing from a directory with a configurable interval:

```yaml
gitops:
  directory: "/etc/workergraph/policies"
  sync_interval: 30s
```

The engine polls the directory at the configured interval, loads all `.yaml` and `.yml` files, and applies any changes. Created or updated resources are logged at INFO level.

## Best Practices

- Store policy files in a Git repository and use CI/CD to deploy them to the sync directory
- Use `metadata.labels` to organize resources by team, environment, or service
- Use dry-run mode to preview changes before applying in production
- Keep one resource per file for cleaner Git diffs, or group related resources with `---` separators
