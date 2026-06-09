# WorkerGraph Helm Chart

Helm chart for deploying [WorkerGraph](https://github.com/workergraph/workergraph) on Kubernetes.

## Prerequisites

- Kubernetes 1.24+
- Helm 3.0+

## Installation

```bash
helm install workergraph ./deploy/helm/workergraph
```

With custom values:

```bash
helm install workergraph ./deploy/helm/workergraph \
  -f my-values.yaml
```

## Upgrading

```bash
helm upgrade workergraph ./deploy/helm/workergraph \
  -f my-values.yaml
```

## Uninstalling

```bash
helm uninstall workergraph
```

## Values Reference

### Server

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `replicaCount` | int | `1` | Number of server replicas |
| `server.image.repository` | string | `workergraph/workergraph-server` | Server image |
| `server.image.tag` | string | `latest` | Image tag |
| `server.image.pullPolicy` | string | `IfNotPresent` | Pull policy |
| `server.service.type` | string | `ClusterIP` | Service type |
| `server.service.port` | int | `8080` | Service port |
| `server.resources.requests.cpu` | string | `100m` | CPU request |
| `server.resources.requests.memory` | string | `128Mi` | Memory request |
| `server.resources.limits.cpu` | string | `500m` | CPU limit |
| `server.resources.limits.memory` | string | `256Mi` | Memory limit |

### Server Config

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `server.config.httpAddr` | string | `:8080` | Listen address |
| `server.config.databaseDriver` | string | `memory` | Database driver (`memory` or `postgres`) |
| `server.config.databaseDSN` | string | `""` | Database connection string |
| `server.config.logLevel` | string | `info` | Log level (`debug`, `info`, `warn`, `error`) |
| `server.config.logFormat` | string | `text` | Log format (`text` or `json`) |
| `server.config.apiKey` | string | `""` | API key for authentication |
| `server.config.rateLimit` | int | `0` | Rate limit (0 = disabled) |
| `server.config.corsOrigins` | list | `["http://localhost:3000"]` | CORS allowed origins |
| `server.config.auth.enabled` | bool | `false` | Enable authentication |

### Adapters

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `server.config.adapters.sidekiq.enabled` | bool | `false` | Enable Sidekiq adapter |
| `server.config.adapters.celery.enabled` | bool | `false` | Enable Celery adapter |
| `server.config.adapters.bullmq.enabled` | bool | `false` | Enable BullMQ adapter |
| `server.config.adapters.kubernetes.enabled` | bool | `false` | Enable Kubernetes adapter |

### Autonomous Remediation

Controls the autonomous incident resolution loop. Disabled by default; see
the [Autonomous Remediation guide](https://github.com/workergraph/workergraph/blob/main/website/docs/guides/autonomous-remediation.md)
before enabling this in production.

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `server.config.remediation.enabled` | bool | `false` | Enable the autonomous resolution loop |
| `server.config.remediation.dryRun` | bool | `true` | Simulate actions instead of calling adapters for real |
| `server.config.remediation.pollInterval` | string | `30s` | Loop poll interval (Go duration) |
| `server.config.remediation.verificationDelay` | string | `60s` | Fallback post-remediation health check delay (Go duration) |
| `server.config.remediation.maxRetries` | int | `3` | Max retries per incident |
| `server.config.remediation.autoApproveMaxSeverity` | string | `sev4` | Incidents at/below this severity may auto-execute |
| `server.config.remediation.maxAttemptsPerHour` | int | `3` | Circuit breaker limit per incident type per hour |
| `server.config.remediation.trustThreshold` | int | `5` | Consecutive successes before auto-promotion eligibility |
| `server.config.remediation.enableLLMFallback` | bool | `true` | Use RCA recommendations when no playbook matches |

### Dashboard

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `dashboard.enabled` | bool | `true` | Deploy the dashboard |
| `dashboard.image.repository` | string | `workergraph/workergraph-dashboard` | Dashboard image |
| `dashboard.image.tag` | string | `latest` | Image tag |
| `dashboard.service.type` | string | `ClusterIP` | Service type |
| `dashboard.service.port` | int | `3000` | Service port |

### PostgreSQL

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `postgres.enabled` | bool | `false` | Deploy bundled PostgreSQL |
| `postgres.image.repository` | string | `postgres` | Image |
| `postgres.image.tag` | string | `16-alpine` | Image tag |
| `postgres.storage` | string | `10Gi` | PVC size |
| `postgres.user` | string | `workergraph` | Database user |
| `postgres.password` | string | `""` | Database password |
| `postgres.database` | string | `workergraph` | Database name |

### Ingress

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `ingress.enabled` | bool | `false` | Enable ingress |
| `ingress.className` | string | `""` | Ingress class name |
| `ingress.annotations` | object | `{}` | Ingress annotations |
| `ingress.hosts` | list | see `values.yaml` | Ingress host rules |
| `ingress.tls` | list | `[]` | TLS configuration |

### Service Account

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `serviceAccount.create` | bool | `true` | Create a service account |
| `serviceAccount.name` | string | `""` | Service account name |
| `serviceAccount.annotations` | object | `{}` | Annotations |

## Examples

### Minimal with In-Memory Storage

```yaml
server:
  config:
    databaseDriver: memory
    adapters:
      sidekiq:
        enabled: true
```

### Production with PostgreSQL and Ingress

```yaml
server:
  config:
    databaseDriver: postgres
    databaseDSN: "postgres://user:pass@db:5432/workergraph?sslmode=require"
    logFormat: json
    apiKey: "your-api-key"
    adapters:
      sidekiq:
        enabled: true
      celery:
        enabled: true

ingress:
  enabled: true
  className: nginx
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
  hosts:
    - host: workergraph.example.com
      paths:
        - path: /
          pathType: Prefix
          service: server
  tls:
    - secretName: workergraph-tls
      hosts:
        - workergraph.example.com
```
