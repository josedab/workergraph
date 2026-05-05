---
title: Fly.io
sidebar_position: 4
---

# Fly.io Deployment

WorkerGraph includes a Fly.io configuration at `deploy/fly/fly.toml` for quick demo and playground deployments.

## Prerequisites

- [Fly CLI](https://fly.io/docs/getting-started/installing-flyctl/) installed
- A Fly.io account

## Deploy

```bash
fly launch --config deploy/fly/fly.toml
```

This deploys a single instance with the in-memory store and playground mode enabled—ideal for demos and evaluations.

## Default Configuration

The included `fly.toml` sets the following environment:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_SERVER_HTTP_ADDR` | `:8080` | HTTP listen address |
| `WG_DATABASE_DRIVER` | `memory` | In-memory store (no persistence) |
| `WG_LOG_LEVEL` | `info` | Log verbosity |
| `WG_PLAYGROUND_ENABLED` | `true` | Enable playground scenarios |
| `WG_PLAYGROUND_SCENARIOS` | `ecommerce,payment_storm,retry_storm,stalled_webhooks` | Available scenarios |
| `WG_PLAYGROUND_SESSION_DURATION` | `30m` | Session timeout |

## Resource Allocation

The default configuration uses minimal resources suitable for demos:

- **CPU**: shared, 1 vCPU
- **Memory**: 512 MB
- **Region**: `iad` (US East)
- **Auto-scaling**: machines auto-stop when idle and auto-start on requests (minimum 1 running)

## Customising for Production

For production use on Fly.io, override environment variables with `fly secrets`:

```bash
fly secrets set WG_DATABASE_DRIVER=postgres
fly secrets set WG_DATABASE_DSN="postgres://user:pass@host:5432/workergraph?sslmode=require"
fly secrets set WG_PLAYGROUND_ENABLED=false
fly secrets set WG_API_KEY="your-api-key"
```

Consider increasing resources in `fly.toml`:

```toml
[[vm]]
  cpu_kind = "performance"
  cpus = 2
  memory_mb = 1024
```

## Adding a Dashboard

Deploy the dashboard as a separate Fly.io app using `Dockerfile.dashboard`, or serve it from the same app behind a reverse proxy.

## Further Reading

- [Docker Compose](./docker-compose.md) — local development setup
- [Kubernetes and Helm](./kubernetes.md) — production Kubernetes deployment
- [Production Operations](./production.md) — security, monitoring, and backup best practices
