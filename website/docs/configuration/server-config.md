---
title: Server Configuration
sidebar_position: 1
---

# Server Configuration

WorkerGraph loads YAML config from `workergraph.yaml`.

## Full example

```yaml
server:
  http_addr: ":8080"
  mcp_addr: ":8080"
  cors_origins:
    - "http://localhost:3000"
    - "http://localhost:8080"

database:
  driver: memory
  dsn: ""

adapters:
  sidekiq:
    enabled: true
    redis_addr: "localhost:6379"
    namespace: "default"
    poll_interval: "10s"
    workspace_id: "demo"
  celery:
    enabled: true
    broker_url: "redis://localhost:6379/0"
    result_backend: "redis://localhost:6379/1"
    poll_interval: "10s"
    workspace_id: "demo"
  bullmq:
    enabled: true
    redis_addr: "localhost:6379"
    queue_prefix: "bull"
    poll_interval: "10s"
    workspace_id: "demo"

log:
  level: info
  format: text
```

## Top-level sections

### `server`

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `http_addr` | string | `:8080` | HTTP listener for REST, GraphQL, and `/mcp` |
| `mcp_addr` | string | `:8080` | reserved MCP address field in the config model |
| `cors_origins` | string[] | `[*]` | allowed browser origins for the REST router |
| `dev_mode` | bool | `false` | enables development helpers such as the GraphQL playground |
| `api_key` | string | `""` | when set, requires API key authentication on all endpoints except `/health` |
| `rate_limit` | int | `0` | per-IP requests per minute; `0` disables rate limiting |

### `database`

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `driver` | string | `memory` | store backend selector |
| `dsn` | string | `""` | database connection string (e.g. PostgreSQL DSN) |

### `adapters`

See [Adapter Configuration](./adapter-config.md).

### `log`

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `level` | string | `info` | `debug`, `info`, `warn`, `error` |
| `format` | string | `text` | `text` or `json` |

## Defaults and fallback behavior

If the file does not exist, the server falls back to the built-in defaults in `internal/config/config.go`.

## Authentication

When `api_key` is set (via YAML or the `WG_API_KEY` environment variable), the server requires authentication on all endpoints except `/health`.

Clients can provide the key using either header:

```bash
# X-API-Key header
curl -H 'X-API-Key: your-secret-key' http://localhost:8080/v1/queues

# Authorization: Bearer header
curl -H 'Authorization: Bearer your-secret-key' http://localhost:8080/v1/queues
```

Configure via YAML:

```yaml
server:
  api_key: "your-secret-key"
```

Or via environment variable:

```bash
WG_API_KEY=your-secret-key ./bin/workergraph-server -config workergraph.yaml
```

Requests without a valid key receive a `401 Unauthorized` response.

## Rate limiting

When `rate_limit` is set to a non-zero value, the server enforces per-IP request throttling using a token-bucket algorithm.

- Each IP address gets a bucket with capacity equal to `rate_limit` (requests per minute).
- Tokens refill at `rate_limit / 60` tokens per second.
- When a bucket is empty, the server returns `429 Too Many Requests`.
- Stale IP entries are cleaned up every 5 minutes.
- The `X-Forwarded-For` header is respected for clients behind a trusted proxy.

Configure via YAML:

```yaml
server:
  rate_limit: 120
```

Or via environment variable:

```bash
WG_RATE_LIMIT=120 ./bin/workergraph-server -config workergraph.yaml
```

Set `rate_limit` to `0` (the default) to disable rate limiting.

## Environment variables in Docker Compose

The repository Compose file sets:

```yaml
environment:
  - WG_DATABASE_DRIVER=memory
  - WG_SERVER_HTTP_ADDR=:8080
  - WG_SERVER_CORS_ORIGINS=http://localhost:3000
```

Environment variables override YAML values. After loading `workergraph.yaml`, the config loader calls `applyEnvOverrides` which reads all `WG_*` variables listed below. Any non-empty variable takes precedence over the corresponding YAML field.

## Environment variable reference

| Variable | Type | Default | Description |
| --- | --- | --- | --- |
| `WG_SERVER_HTTP_ADDR` | string | `:8080` | HTTP listen address |
| `WG_SERVER_CORS_ORIGINS` | string | `http://localhost:3000` | comma-separated CORS allowed origins |
| `WG_DEV_MODE` | bool | `false` | enable development mode: exposes GraphiQL playground and pretty-prints GraphQL responses |
| `WG_API_KEY` | string | `""` | API key for request authentication |
| `WG_RATE_LIMIT` | int | `0` | per-IP requests per minute; `0` disables |
| `WG_DATABASE_DRIVER` | string | `memory` | store backend (`memory` or `postgres`) |
| `WG_DATABASE_DSN` | string | `""` | database connection string (used with `postgres`) |
| `WG_LOG_LEVEL` | string | `info` | log level: `debug`, `info`, `warn`, `error` |
| `WG_LOG_FORMAT` | string | `text` | log format: `text` or `json` |
| `WG_ADAPTERS_SIDEKIQ_ENABLED` | bool | `true` | enable Sidekiq adapter |
| `WG_ADAPTERS_SIDEKIQ_REDIS_ADDR` | string | `localhost:6379` | Redis address for Sidekiq |
| `WG_ADAPTERS_SIDEKIQ_NAMESPACE` | string | `default` | Sidekiq namespace prefix |
| `WG_ADAPTERS_SIDEKIQ_POLL_INTERVAL` | string | `15s` | poll interval (Go duration) |
| `WG_ADAPTERS_SIDEKIQ_WORKSPACE_ID` | string | `demo-sidekiq` | workspace scope for emitted entities |
| `WG_ADAPTERS_CELERY_ENABLED` | bool | `true` | enable Celery adapter |
| `WG_ADAPTERS_CELERY_BROKER_URL` | string | `redis://localhost:6379/0` | Celery broker URL |
| `WG_ADAPTERS_CELERY_RESULT_BACKEND` | string | `redis://localhost:6379/1` | Celery result backend URL |
| `WG_ADAPTERS_CELERY_POLL_INTERVAL` | string | `20s` | poll interval (Go duration) |
| `WG_ADAPTERS_CELERY_WORKSPACE_ID` | string | `demo-celery` | workspace scope for emitted entities |
| `WG_ADAPTERS_BULLMQ_ENABLED` | bool | `true` | enable BullMQ adapter |
| `WG_ADAPTERS_BULLMQ_REDIS_ADDR` | string | `localhost:6379` | Redis address for BullMQ |
| `WG_ADAPTERS_BULLMQ_QUEUE_PREFIX` | string | `bull` | BullMQ queue key prefix |
| `WG_ADAPTERS_BULLMQ_POLL_INTERVAL` | string | `25s` | poll interval (Go duration) |
| `WG_ADAPTERS_BULLMQ_WORKSPACE_ID` | string | `demo-bullmq` | workspace scope for emitted entities |
| `WG_OTEL_ENABLED` | bool | `false` | enable OpenTelemetry tracing (`true`/`false`) |
| `WG_OTEL_ENDPOINT` | string | `""` | OpenTelemetry collector endpoint (e.g., `localhost:4317`) |
| `WG_OTEL_SERVICE_NAME` | string | `""` | service name reported to the OpenTelemetry collector |

### Dashboard

The Next.js dashboard requires the `NEXT_PUBLIC_API_URL` environment variable to connect to the WorkerGraph API server. This variable is set at build time and baked into the client-side JavaScript bundle.

| Variable | Type | Default | Description |
| --- | --- | --- | --- |
| `NEXT_PUBLIC_API_URL` | string | `http://localhost:8080` | Base URL of the WorkerGraph REST API used by the dashboard |

In Docker Compose this is set on the dashboard service:

```yaml
dashboard:
  environment:
    - NEXT_PUBLIC_API_URL=http://localhost:8080
```

For custom deployments, set this to the externally reachable URL of your WorkerGraph server (e.g. `https://wg.example.com`).

:::info Config-only fields

The following fields are available in the YAML configuration but do not currently have environment variable overrides. Set them in `workergraph.yaml` directly.

| YAML path | Type | Default | Description |
| --- | --- | --- | --- |
| `server.mcp_addr` | string | `:8080` | reserved MCP listen address |
| `opentelemetry.sample_rate` | float | `0` | trace sampling rate (`0.0` to `1.0`) |
| `adapters.sidekiq.redis_password` | string | `""` | Redis authentication password for Sidekiq |
| `adapters.sidekiq.redis_db` | int | `0` | Redis database number for Sidekiq |
| `adapters.sidekiq.redis_tls` | bool | `false` | enable TLS for Sidekiq Redis connection |
| `adapters.sidekiq.demo_mode` | bool | `false` | generate synthetic data for demos |
| `adapters.bullmq.redis_password` | string | `""` | Redis authentication password for BullMQ |
| `adapters.bullmq.redis_db` | int | `0` | Redis database number for BullMQ |
| `adapters.bullmq.redis_tls` | bool | `false` | enable TLS for BullMQ Redis connection |
| `adapters.bullmq.demo_mode` | bool | `false` | generate synthetic data for demos |
| `adapters.bullmq.queue_names` | string[] | `[]` | explicit BullMQ queue names to monitor |
| `notifications.alert_routing.enabled` | bool | `false` | enable intelligent alert routing engine |
| `notifications.alert_routing.fatigue_window` | string | `""` | time window for alert fatigue detection (Go duration) |
| `notifications.alert_routing.fatigue_threshold` | int | `0` | number of alerts in window before triggering fatigue suppression |
| `notifications.alert_routing.flapping_threshold` | int | `0` | number of state changes before marking an alert as flapping |
| `notifications.alert_routing.auto_snooze_duration` | string | `""` | duration to auto-snooze fatigued/flapping alerts (Go duration) |
| `notifications.alert_routing.escalation_check` | string | `""` | interval for checking escalation SLA breaches (Go duration) |

:::
