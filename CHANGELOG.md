# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **SLO Management** — CRUD endpoints for Service Level Objectives (`/v1/slos`).
- **FinOps / Cost Attribution** — Cost tracking per queue and owner with anomaly detection (`/v1/cost/*`).
- **Federation** — Multi-cluster federation with cluster registration, snapshot push, heartbeat, and aggregated health/incidents (`/v1/federation/*`).
- **Playbooks** — Playbook validation and execution tracking (`/v1/playbooks/*`).
- **Deployments** — Deployment event recording for incident correlation (`/v1/deployments`).
- **Workspaces** — Multi-tenant workspace management with invitations (`/v1/workspaces`).
- **API Key Management** — RBAC-enabled API key creation, listing, and revocation (`/v1/api-keys`).
- **SSE Streaming** — Real-time Server-Sent Events stream for incidents and queue updates (`/v1/stream`).
- **Natural Language Query (NLQ)** — Natural language query endpoint and query suggestions (`/v1/query`).
- **Snapshots** — Point-in-time snapshots and diff comparisons (`/v1/snapshot`).
- **Incident Extras** — Root cause analysis, incident clustering, correlations, and incident actions.
- **Queue Extras** — Per-queue metrics and backlog drain forecasting.
- **GraphQL Subscriptions** — SSE-based GraphQL subscriptions for queue status changes, new incidents, and worker pool scaling.
- **MCP Tools** — Added `execute_remediation` and `approve_plan` tools to the MCP server (7 tools total).
- **Kubernetes Adapter** — Adapter for observing Kubernetes Job workloads.
- **Temporal Adapter** — Adapter for observing Temporal workflow queues.
- **SQS Adapter** — Adapter for monitoring AWS SQS queues.
- **Kafka Adapter** — Adapter for monitoring Kafka consumer groups.
- **Native Slack & PagerDuty Notifications** — Direct integration with severity-based routing rules.
- **OTLP Exporter & Receiver** — OpenTelemetry span/metric export and external span ingestion with topology discovery.
- **GitOps Engine** — `apply` command for declarative policy management and `drift check` for configuration drift detection.
- **Plugin System** — Plugin marketplace with search, install, and list commands.

### Changed

- OpenAPI spec license corrected from MIT to Apache-2.0 to match LICENSE file.

### Fixed

- OpenAPI spec now includes all 35+ registered endpoints (previously only 14).

## [0.1.0] - 2025-01-01

### Added

- Multi-system adapters for Sidekiq, Celery, BullMQ, and generic ingest.
- Normalized event model with shared envelope and entity schema.
- Operational graph store for queues, jobs, attempts, workers, pools, and incidents.
- Risk detection engine with detectors for backlog growth, retry storms, stalled queues, heartbeat gaps, and dead-letter surges.
- Read-only MCP server with snapshot and list/query tools.
- REST and GraphQL APIs for operational queries and graph exploration.
- Next.js operator dashboard under `web/dashboard`.
- Policy engine with basic policy and remediation-plan types.
- Audit trail storage as part of data model and REST workflows.
- CLI (`workergraph`) for local operation, queries, and MCP server.
- Docker Compose setup for server, dashboard, and optional PostgreSQL.
- `workergraph.yaml` configuration file with adapter and server settings.
