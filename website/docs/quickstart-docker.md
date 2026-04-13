---
id: quickstart-docker
title: Quickstart with Docker Compose
sidebar_position: 3
---

# Quickstart with Docker Compose

This is the recommended way to evaluate WorkerGraph.

## Prerequisites

- Docker Engine
- Docker Compose v2

## Start the stack

From the repository root:

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
docker compose up -d
```

The default `docker-compose.yml` starts:

- `server` on port `8080`
- `dashboard` on port `3000`
- optional `postgres` profile on port `5432`

## What Compose configures

The server container receives these environment variables:

```yaml
environment:
  - WG_DATABASE_DRIVER=memory
  - WG_SERVER_HTTP_ADDR=:8080
  - WG_SERVER_CORS_ORIGINS=http://localhost:3000
  - WG_ADAPTERS_SIDEKIQ_ENABLED=true
  - WG_ADAPTERS_CELERY_ENABLED=true
  - WG_ADAPTERS_BULLMQ_ENABLED=true
```

The server also mounts the repository config file:

```yaml
volumes:
  - ./workergraph.yaml:/etc/workergraph/workergraph.yaml:ro
```

## Verify health

```bash
curl http://localhost:8080/health | jq
```

Check adapter health directly:

```bash
curl http://localhost:8080/v1/adapters/health | jq
```

Expected response shape:

```json
{
  "data": {
    "sidekiq": {
      "healthy": true,
      "message": "sidekiq demo adapter connected to localhost:6379",
      "last_check_at": "2025-05-02T16:00:00Z"
    }
  }
}
```

## Open the dashboard

Visit:

```text
http://localhost:3000
```

The dashboard includes:

- overview
- queues
- workers
- incidents
- policies

## Explore the API

List queues:

```bash
curl http://localhost:8080/v1/queues | jq
```

Queue detail:

```bash
curl http://localhost:8080/v1/queues/demo:default:default | jq
```

Workers:

```bash
curl http://localhost:8080/v1/workers | jq
```

Incidents:

```bash
curl http://localhost:8080/v1/incidents | jq
```

Graph query:

```bash
curl http://localhost:8080/v1/graph/query \
  -H 'Content-Type: application/json' \
  -d '{"entity":"queue"}' | jq
```

## Use the CLI against the running server

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
go run ./cmd/cli query queues --server http://localhost:8080
go run ./cmd/cli query incidents --server http://localhost:8080 --status active
go run ./cmd/cli adapter list --server http://localhost:8080
```

## Shut it down

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
docker compose down --remove-orphans
```

## Start with Postgres profile

The repository includes a `postgres` profile for local testing of an external dependency:

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
docker compose --profile postgres up -d
```

The current OSS server config still defaults to the in-memory store, so treat the Postgres service as an integration placeholder while the persistent store implementation is expanded.
