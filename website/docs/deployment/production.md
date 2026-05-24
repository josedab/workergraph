---
title: Production Operations
sidebar_position: 3
---

# Production Operations

This guide covers operational best practices for running WorkerGraph in production environments.

## Security Hardening

### TLS Termination

WorkerGraph does not terminate TLS directly. Place it behind a reverse proxy (e.g. NGINX, Caddy, or a cloud load balancer) with TLS:

```nginx
server {
    listen 443 ssl;
    server_name wg.example.com;

    ssl_certificate     /etc/ssl/certs/wg.pem;
    ssl_certificate_key /etc/ssl/private/wg.key;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

### API Key Authentication

Always set an API key in production:

```bash
WG_API_KEY=your-secret-key-here
```

All endpoints except `/health` will require authentication via `X-API-Key` or `Authorization: Bearer` header.

### API Key Rotation

Use the API key management endpoints to create scoped keys with RBAC roles:

```bash
# Create a read-only key for dashboards
curl -X POST http://localhost:8080/v1/api-keys \
  -H 'X-API-Key: admin-key' \
  -H 'Content-Type: application/json' \
  -d '{"name":"dashboard-readonly","role":"viewer"}'

# Revoke a compromised key
curl -X DELETE http://localhost:8080/v1/api-keys/key-id \
  -H 'X-API-Key: admin-key'
```

### CORS Lockdown

Restrict CORS origins to your dashboard domain only:

```bash
WG_SERVER_CORS_ORIGINS=https://dashboard.example.com
```

Do not use `*` in production.

### Rate Limiting

Enable per-IP rate limiting to protect against abuse:

```bash
WG_RATE_LIMIT=120
```

This allows 120 requests per minute per IP address.

## Horizontal Scaling

WorkerGraph currently runs as a single-process server with an in-memory store. For horizontal scaling:

1. **Read replicas**: Deploy multiple WorkerGraph instances behind a load balancer. Each instance runs its own adapter polling and detection loops.
2. **Federation**: Use the federation API (`/v1/federation/clusters`) to connect multiple WorkerGraph deployments across regions.
3. **Adapter distribution**: Assign different adapters to different instances to distribute polling load.

:::warning
The in-memory store does not synchronize across instances. Each instance maintains its own state. Use federation for cross-instance visibility.
:::

## Monitoring WorkerGraph

### Prometheus Metrics

WorkerGraph exposes Prometheus-compatible metrics at `/metrics`:

```bash
curl http://localhost:8080/metrics
```

Key metrics to alert on:

| Metric | Type | Alert Threshold |
| --- | --- | --- |
| `workergraph_queues_total` | gauge | Unexpected drops to 0 |
| `workergraph_incidents_total` | gauge | Sustained high values |
| `workergraph_events_dropped_total` | counter | Any non-zero increase |

### Health Checks

Configure your load balancer health check to hit `/health`:

```bash
curl http://localhost:8080/health
```

This endpoint does not require authentication and returns adapter connectivity status.

### OpenTelemetry

Enable distributed tracing:

```bash
WG_OTEL_ENABLED=true
WG_OTEL_ENDPOINT=localhost:4317
WG_OTEL_SERVICE_NAME=workergraph-prod
```

## Database Migration

:::warning PostgreSQL is not yet production-ready
The `postgres` driver (`internal/store/postgres`) is a stub implementation. All store operations return `errNotImplemented`. Use `memory` for all current deployments. PostgreSQL support is planned for a future release.
:::

When PostgreSQL support is available, migration will require:

1. Set the driver and DSN:
   ```bash
   WG_DATABASE_DRIVER=postgres
   WG_DATABASE_DSN=postgres://workergraph:password@db:5432/workergraph?sslmode=require
   ```
2. Run the server — schema migrations will be applied automatically on startup.
3. Verify data by querying the API and comparing with the previous in-memory state.

## Backup and Restore

### In-Memory Store

The in-memory store does not persist data across restarts. To preserve state:

- **Snapshots**: Use `GET /v1/snapshot` to export the current operational graph as JSON.
- **Policy export**: Use `workergraph drift check --baseline baseline.json` to capture configuration state.

```bash
# Export a snapshot
curl http://localhost:8080/v1/snapshot > snapshot-$(date +%Y%m%d).json
```

### Future PostgreSQL Store

When PostgreSQL support is available, use standard PostgreSQL backup tools:

```bash
pg_dump -h db -U workergraph workergraph > backup.sql
psql -h db -U workergraph workergraph < backup.sql
```

## Environment Checklist

Before deploying to production, verify:

- [ ] `WG_API_KEY` is set to a strong, unique value
- [ ] `WG_SERVER_CORS_ORIGINS` is restricted to your dashboard domain
- [ ] `WG_RATE_LIMIT` is set to a reasonable value (e.g. 120)
- [ ] TLS is terminated at the reverse proxy
- [ ] `/health` is configured as the load balancer health check
- [ ] `/metrics` is scraped by your monitoring system
- [ ] `NEXT_PUBLIC_API_URL` on the dashboard points to the external server URL
- [ ] Adapter credentials (Redis, SQS, Kafka, etc.) use production values
- [ ] Log level is set to `info` or `warn` (not `debug`)
- [ ] If enabling `remediation.enabled`, it starts with `dry_run: true` per the
      [Autonomous Remediation](../guides/autonomous-remediation.md) rollout guide

## Related Resources

- **[Autonomous Remediation](../guides/autonomous-remediation.md)** — safety mechanisms, rollout steps, and monitoring for the resolution loop
- **[Docker Compose guide](./docker-compose.md)** — development and staging deployment with Docker Compose
- **[Kubernetes deployment](./kubernetes.md)** — Helm chart and raw manifest deployment
- **[`Dockerfile`](https://github.com/workergraph/workergraph/blob/main/Dockerfile)** — server container image definition
- **[`Dockerfile.dashboard`](https://github.com/workergraph/workergraph/blob/main/Dockerfile.dashboard)** — dashboard container image definition
- **[`docker-compose.yml`](https://github.com/workergraph/workergraph/blob/main/docker-compose.yml)** — reference Docker Compose configuration
- **[Helm chart](https://github.com/workergraph/workergraph/tree/main/deploy/helm)** — Kubernetes Helm chart with production values
- **[Terraform module](https://github.com/workergraph/workergraph/tree/main/deploy/terraform)** — AWS RDS module for production PostgreSQL
