# Kubernetes Example

Runs WorkerGraph with the Kubernetes adapter, monitoring Kubernetes Jobs and CronJobs.

## Prerequisites

- Docker and Docker Compose v2+

## Usage

```bash
docker compose up
```

Open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## What This Demonstrates

- Kubernetes adapter polling Job and CronJob status
- Namespace-scoped monitoring
- Job completion, failure, and duration tracking

## Configuration

The example enables the Kubernetes adapter via environment variables:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_ADAPTERS_KUBERNETES_ENABLED` | `true` | Enable the adapter |
| `WG_ADAPTERS_KUBERNETES_NAMESPACE` | `default` | Namespace to monitor |
| `WG_ADAPTERS_KUBERNETES_POLL_INTERVAL` | `10s` | Poll frequency |
| `WG_ADAPTERS_KUBERNETES_INSECURE` | `true` | Skip TLS verification |

## Connecting to a Real Cluster

Provide your API server and credentials:

```yaml
environment:
  WG_ADAPTERS_KUBERNETES_ENABLED: "true"
  WG_ADAPTERS_KUBERNETES_API_SERVER: "https://kubernetes.default.svc"
  WG_ADAPTERS_KUBERNETES_NAMESPACE: "production"
  WG_ADAPTERS_KUBERNETES_INSECURE: "false"
```

When running inside the cluster, leave `API_SERVER` and `BEARER_TOKEN` empty to use in-cluster config.
