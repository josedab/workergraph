# WorkerGraph

> OSS observability and AI-readable interface layer for distributed worker pools.

[![CI](https://github.com/workergraph/workergraph/actions/workflows/ci.yml/badge.svg)](https://github.com/workergraph/workergraph/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/workergraph/workergraph)](https://goreportcard.com/report/github.com/workergraph/workergraph)
[![Coverage](https://img.shields.io/badge/coverage-%E2%89%A575%25-brightgreen)](https://github.com/workergraph/workergraph/actions/workflows/ci.yml)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go)](go.mod)

## What is WorkerGraph?

WorkerGraph is the operational readability layer for job infrastructure. It sits above queues, schedulers, and distributed worker fleets and translates their noisy internals into a structured model that both humans and AI agents can understand.

Today, the repository provides the core control-plane building blocks: demo adapters, a normalized event model, an in-memory graph-oriented store, detection engines, REST and GraphQL query APIs, a read-only MCP surface, and a CLI for local operation and exploration.

## Key Features

- **Multi-System Adapters** — Available today for **Sidekiq**, **Celery**, **BullMQ**, **Temporal**, **SQS**, **Kafka**, **Kubernetes**, and **OTEL**, plus a **generic ingest adapter** for normalized webhook-style events.
- **Normalized Event Model** — A shared envelope and entity schema for queues, jobs, attempts, workers, incidents, and remediation state.
- **Operational Graph** — Query relationships between queues, jobs, attempts, workers, pools, and incidents through the graph store and APIs.
- **Risk Detection** — Built-in detectors for backlog growth, retry storms, stalled queues, heartbeat gaps, and dead-letter surges.
- **AI-Ready MCP Server** — Read-only Model Context Protocol interface with snapshot and list/query tools for agents.
- **REST & GraphQL APIs** — HTTP APIs for operational queries, drill-downs, and graph exploration.
- **Dashboard** — A Next.js dashboard is included under `web/dashboard` and can run locally or via Docker Compose.
- **Policy Engine** — Basic policy and remediation-plan types exist today, with richer governance workflows on the roadmap.
- **Audit Trail** — Audit entry storage is part of the data model and REST workflows.

## Dashboard Preview

<p align="center">
  <img src="docs/assets/dashboard-screenshot.png" alt="WorkerGraph Dashboard" width="800" />
</p>

> The dashboard provides a real-time view of queues, workers, incidents, and policies.
> To capture a fresh screenshot, run `make run` and `cd web/dashboard && npm run dev`, then visit `http://localhost:3000`.

## Architecture

WorkerGraph is composed of six primary layers:

1. **Adapter layer** for ingesting worker-system events and metadata.
2. **Normalization layer** for translating source-specific semantics into a common model.
3. **Operational graph layer** for representing entity relationships and incident context.
4. **Query and policy layer** for powering APIs, dashboards, and agent tools.
5. **Remediation layer** for planning and optionally executing safe actions.
6. **Presentation layer** for human operators and AI agents.

```text
+--------------------------------------------------------------------------------+
|                               WorkerGraph Control Plane                        |
+--------------------------------------------------------------------------------+
| UI Dashboard | REST API | GraphQL API | MCP Server | Webhooks | SSE/Streaming |
+-------------------------+----------------------------+---------------------------+
                          |                            |
                          v                            v
                  +---------------+           +-------------------+
                  | Query Service |<--------->| Policy / Auth     |
                  +-------+-------+           +---------+---------+
                          |                             |
                          v                             v
               +----------------------+      +----------------------+
               | Operational Graph DB |      | Audit / Evidence Log |
               +----------+-----------+      +----------+-----------+
                          ^                             ^
                          |                             |
               +----------+-----------+      +----------+-----------+
               | Normalization Engine |<-----| Detection Engine      |
               +----------+-----------+      +----------------------+
                          ^
                          |
    +---------------------------------------------------------------------------------+
    |                        Event Bus / Ingest Pipeline                          |
    +----+--------+--------+----------+------+-------+------+------+------+------+
         ^        ^        ^          ^      ^       ^      ^      ^      ^
         |        |        |          |      |       |      |      |      |
    +----+---+ +--+----+ +-+-----+ +-+------+-+ +---+--+ +-+---+ ++---------+ +-+-----+
    | Sidekiq| | Celery| | BullMQ| | Temporal | | SQS  | |Kafka| |Kubernetes| | OTEL  |
    | Adapter| |Adapter| |Adapter| | Adapter  | |Adapt.| |Adapt| | Adapter  | |Adapter|
    +--------+ +-------+ +-------+ +----------+ +------+ +-----+ +----------+ +-------+
```

## Quick Start

### Using Docker Compose

```bash
git clone https://github.com/workergraph/workergraph.git
cd workergraph
docker compose up -d --build
```

Available endpoints:

- Dashboard: http://localhost:3000
- API: http://localhost:8080
- GraphQL: http://localhost:8080/graphql
- Health: http://localhost:8080/health
- MCP snapshot endpoint: http://localhost:8080/mcp

### From Source

```bash
# Clone
git clone https://github.com/workergraph/workergraph.git
cd workergraph

# Build
make build

# Run server
./bin/workergraph-server -config workergraph.yaml

# Or use Go directly
make run
```

### CLI

```bash
# Start the server
./bin/workergraph serve --config workergraph.yaml --addr :8080

# Query queues
./bin/workergraph query queues --status degraded
# Example output:
#   ID         NAME       STATUS    RISK   BACKLOG  TECHNOLOGY
#   queue-1    payments   degraded  90.0   12000    sidekiq
#   queue-3    emails     degraded  75.0   8500     celery

# Query incidents
./bin/workergraph query incidents --severity sev1
# Example output:
#   ID              TYPE            SEVERITY  STATUS  QUEUES
#   inc_retry_001   retry_storm     sev1      active  queue-1
#   inc_backlog_02  backlog_growth  sev1      active  queue-3

# Query workers
./bin/workergraph query workers --status busy
# Example output:
#   ID         POOL      HOST                STATUS  OCCUPANCY  TECHNOLOGY
#   worker-1   pool-1    worker-1.internal   busy    0.82       sidekiq
#   worker-4   pool-2    worker-4.internal   busy    0.95       celery

# List registered adapters
./bin/workergraph adapter list --server http://localhost:8080

# Start MCP server (stdio mode)
./bin/workergraph mcp
# Starts a JSON-RPC stdio server for AI agent integration
```

## API Reference

### REST API

| Endpoint | Method | Description |
| --- | --- | --- |
| `/health` | GET | Liveness and adapter health summary |
| `/v1/queues` | GET | List queues with environment, risk, owner, status, and technology filters |
| `/v1/queues/{queue_id}` | GET | Fetch queue detail, owner, and policy context |
| `/v1/jobs/{job_id}` | GET | Fetch a job and its attempts |
| `/v1/workers` | GET | List workers and associated pools |
| `/v1/incidents` | GET | List incidents with status, severity, and queue filters |
| `/v1/incidents/{incident_id}` | GET | Fetch incident detail, remediation plans, and audit entries |
| `/v1/policies` | GET | List configured policies |
| `/v1/adapters/health` | GET | Inspect registered adapter health |
| `/metrics` | GET | Prometheus-compatible operational metrics |
| `/v1/graph/query` | POST | Execute graph queries against the operational graph |
| `/v1/remediations/plan` | POST | Create a remediation plan |
| `/v1/remediations/{id}/approve` | POST | Approve a remediation plan |

### GraphQL

WorkerGraph exposes a GraphQL endpoint at `/graphql`.

```graphql
query {
  queues(environment: "prod", status: "degraded") {
    id
    name
    technology
    status
    workers {
      id
      host
      status
    }
  }

  incidents(status: "active") {
    id
    severity
    queueIDs
  }
}
```

### MCP Tools

The stdio MCP server supports the following read-only tools today:

| Tool | Purpose |
| --- | --- |
| `snapshot` | Return a full WorkerGraph snapshot |
| `list_queues` | List queues with optional filters |
| `get_queue` | Fetch a queue by id |
| `list_workers` | List workers with optional filters |
| `list_incidents` | List incidents with optional filters |

## Configuration

WorkerGraph loads `workergraph.yaml` when present and otherwise falls back to sane defaults.

```yaml
server:
  http_addr: ":8080"          # REST, GraphQL, and /mcp HTTP listener
  mcp_addr: ":8080"           # Reserved for future dedicated MCP transport config
  cors_origins:                # Browser access policy for the REST API
    - "*"

database:
  driver: memory               # Current OSS default store
  dsn: ""                      # Placeholder for persistent backends
  # NOTE: The "postgres" driver is a stub — all operations return "not implemented".
  # Use "memory" for all current deployments.

adapters:
  sidekiq:
    enabled: true
    redis_addr: localhost:6379
    namespace: default
    poll_interval: 15s
    workspace_id: demo-sidekiq

  celery:
    enabled: true
    broker_url: redis://localhost:6379/0
    result_backend: redis://localhost:6379/1
    poll_interval: 20s
    workspace_id: demo-celery

  bullmq:
    enabled: true
    redis_addr: localhost:6379
    queue_prefix: bull
    poll_interval: 25s
    workspace_id: demo-bullmq

log:
  level: info                  # debug, info, warn, error
  format: text                 # text or json
```

## Adapters

WorkerGraph currently includes:

- **Sidekiq adapter** — emits queue, worker, job, and attempt snapshots from a Ruby worker ecosystem model.
- **Celery adapter** — models Python task queues and worker heartbeats.
- **BullMQ adapter** — models Node.js queue, worker, and retry behavior.
- **Temporal adapter** — observes Temporal workflow queues and worker health.
- **SQS adapter** — monitors AWS SQS queues and message processing.
- **Kafka adapter** — monitors Kafka consumer groups and lag metrics.
- **Kubernetes adapter** — observes Kubernetes Job workloads and pod lifecycle.
- **OTEL adapter** — ingests OpenTelemetry spans and metrics with topology discovery.
- **Generic adapter** — accepts externally-produced normalized envelopes over HTTP and feeds them into WorkerGraph.

All adapters implement the shared `internal/adapter.Adapter` interface:

- `Name()`
- `Kind()`
- `Poll(ctx, since)`
- `Stream(ctx, sink)`
- `Health(ctx)`

## Development

```bash
# Build binaries
make build

# Run tests with race detection and coverage
make test

# Run integration tests
make test-integration

# Run golangci-lint
make lint

# Format Go source files
make fmt

# Run go vet
make vet

# Start the API server
make run

# Start server with hot-reload (requires air)
make dev

# Start the dashboard in development mode
make dashboard-dev

# Run dashboard tests
make test-dashboard

# Start server and dashboard together
make run-all

# Start server with demo data (no Redis needed)
make seed

# Run format check, vet, and tests
make check

# Generate HTML coverage report
make test-coverage

# Run a single test (e.g. make test-single TEST=TestName PKG=./internal/...)
make test-single TEST=TestName PKG=./internal/...

# Install git pre-commit hook
make install-hooks

# One-command project bootstrap (doctor + build + hooks)
make setup

# Check development environment prerequisites
make doctor

# Build Docker images
make docker

# Start all services with Docker Compose
make docker-up

# Stop Docker Compose services
make docker-down

# Remove build artifacts and node_modules
make clean
```

Code is organized around adapters, normalization, detection, API surfaces, stores, and the Next.js dashboard. See [CONTRIBUTING.md](CONTRIBUTING.md) for implementation guidance.

## Roadmap

Derived from the product requirements document (`docs/PRD.md`):

- **Phase 0 — Research and Design Partner Discovery**: normalize the model and validate operating pain points.
- **Phase 1 — OSS Alpha**: adapter SDK, Sidekiq/Celery/BullMQ adapters, queue inventory, read-only APIs, MCP server, and initial detectors.
- **Phase 2 — OSS Beta**: graph query API, ownership mapping, policy model v1, time-travel incident view, and production deployment docs.
- **Phase 3 — Cloud Early Access**: hosted control plane, long retention, anomaly detection, and better multi-cluster support.
- **Phase 4 — Controlled Remediation**: remediation planner, approval workflows, executors, and richer audit exports.
- **Phase 5 — Expansion**: simulation, capacity planning, and broader company-operations graph features.

## Troubleshooting

### Port 8080 already in use

If `make run` fails with "address already in use", another process is listening on port 8080:

```bash
# Find the process
lsof -i :8080
# Kill it, or use a different port
go run ./cmd/server -config workergraph.yaml -addr :9090
```

### Go version too old

WorkerGraph requires Go 1.26+. Run `go version` to check. If your version is older, download the latest from https://go.dev/dl/.

### Node.js version mismatch for dashboard

The dashboard requires Node.js 20+. Use the `.nvmrc` file for automatic version switching:

```bash
nvm use        # reads .nvmrc automatically
cd web/dashboard && npm install && npm run dev
```

### Redis connection errors on startup

The default `workergraph.yaml` enables adapters that reference `localhost:6379`. If you don't have Redis running, that's fine — the built-in demo adapters generate synthetic data without requiring a real Redis instance. Run `make seed` to start with demo data and no external dependencies.

### Tests show 0% coverage for node_modules

If `go test ./...` picks up Go files from `web/dashboard/node_modules/`, use `make test` instead, which automatically excludes `node_modules` paths. Alternatively:

```bash
go test $(go list ./... | grep -v /node_modules/)
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Apache 2.0 — see [LICENSE](LICENSE).
