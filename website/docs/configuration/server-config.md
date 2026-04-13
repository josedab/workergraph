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

### `database`

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `driver` | string | `memory` | store backend selector |
| `dsn` | string | `""` | backend connection string placeholder |

### `adapters`

See [Adapter Configuration](./adapter-config.md).

### `log`

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| `level` | string | `info` | `debug`, `info`, `warn`, `error` |
| `format` | string | `text` | `text` or `json` |

## Defaults and fallback behavior

If the file does not exist, the server falls back to the built-in defaults in `internal/config/config.go`.

## Environment variables in Docker Compose

The repository Compose file sets:

```yaml
environment:
  - WG_DATABASE_DRIVER=memory
  - WG_SERVER_HTTP_ADDR=:8080
  - WG_SERVER_CORS_ORIGINS=http://localhost:3000
```

These are useful deployment hints, but the current OSS config loader reads YAML directly; it does not parse those environment variables into the config struct itself.
