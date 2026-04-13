---
id: getting-started
title: Getting Started
sidebar_position: 2
---

# Getting Started

This guide gets WorkerGraph running in about five minutes.

The fastest path is Docker Compose. If you want a local development workflow, use the source path instead.

## What you will have when you finish

- WorkerGraph API listening on `http://localhost:8080`
- GraphQL endpoint at `http://localhost:8080/graphql`
- MCP snapshot endpoint at `http://localhost:8080/mcp`
- Dashboard listening on `http://localhost:3000`

## Option 1: Docker Compose (recommended)

From the repository root, run:

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
docker compose up -d
```

Verify the backend is healthy:

```bash
curl http://localhost:8080/health
```

Expected shape:

```json
{
  "status": "ok",
  "generated_at": "2025-05-02T16:00:00Z",
  "adapters": {
    "bullmq": {
      "healthy": true,
      "message": "bullmq demo adapter connected to localhost:6379",
      "last_check_at": "2025-05-02T16:00:00Z"
    },
    "celery": {
      "healthy": true,
      "message": "celery demo adapter connected to redis://localhost:6379/0",
      "last_check_at": "2025-05-02T16:00:00Z"
    },
    "sidekiq": {
      "healthy": true,
      "message": "sidekiq demo adapter connected to localhost:6379",
      "last_check_at": "2025-05-02T16:00:00Z"
    }
  }
}
```

List queues:

```bash
curl http://localhost:8080/v1/queues
```

Open the dashboard:

```text
http://localhost:3000
```

## Option 2: Run from source

Build and start the Go server:

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
go build -o bin/workergraph-server ./cmd/server
./bin/workergraph-server -config workergraph.yaml
```

In another shell, start the dashboard:

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph/web/dashboard
npm install
NEXT_PUBLIC_API_URL=http://localhost:8080 npm run dev
```

Then open `http://localhost:3000`.

## First checks

### Check queues

```bash
curl "http://localhost:8080/v1/queues?limit=5"
```

### Check workers

```bash
curl "http://localhost:8080/v1/workers?limit=5"
```

### Check incidents

```bash
curl "http://localhost:8080/v1/incidents?status=active"
```

### Check GraphQL

```bash
curl http://localhost:8080/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ queues { id name status riskScore } }"}'
```

## What is running in the demo

The default runtime wires in demo Sidekiq, Celery, and BullMQ adapters. They continuously emit queue snapshots, worker heartbeats, job events, and attempts. That means you get realistic-looking demo data immediately without external systems.

## Next steps

- Follow the [Docker Compose quickstart](./quickstart-docker.md) for a fuller local workflow.
- Read [Connecting Adapters](./guides/connecting-adapters.md) to understand adapter config.
- Read [Using the Dashboard](./guides/using-the-dashboard.md) for UI navigation.
- Read [REST API](./api-reference/rest-api.md) if you want to automate queries.
