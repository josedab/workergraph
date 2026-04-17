---
id: quickstart-source
title: Quickstart from Source
sidebar_position: 4
---

# Quickstart from Source

Use this path when you want to hack on WorkerGraph itself.

## Prerequisites

- Go 1.26+
- Node.js 20+
- npm

## Build the Go server

```bash
cd workergraph
go build -o bin/workergraph-server ./cmd/server
```

Run it with the repository config:

```bash
cd workergraph
./bin/workergraph-server -config workergraph.yaml
```

Or skip the build step during development:

```bash
cd workergraph
go run ./cmd/server -config workergraph.yaml
```

## Start the dashboard

In a second terminal:

```bash
cd workergraph/web/dashboard
npm install
NEXT_PUBLIC_API_URL=http://localhost:8080 npm run dev
```

## Verify the running system

Health:

```bash
curl http://localhost:8080/health
```

Queues:

```bash
curl http://localhost:8080/v1/queues
```

GraphQL:

```bash
curl http://localhost:8080/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ incidents(status:\"active\") { id severity status } }"}'
```

Dashboard:

```text
http://localhost:3000
```

## Build the CLI

```bash
cd workergraph
go build -o bin/workergraph ./cmd/cli
./bin/workergraph version
```

## Common development commands

```bash
cd workergraph
make build
make test
make lint
make dashboard-dev
```

## Notes about the development runtime

- The server uses the in-memory store by default.
- Demo adapters emit data continuously, so the UI and APIs stay populated.
- `/graphql` and `/mcp` are served by the same Go process as the REST API.
