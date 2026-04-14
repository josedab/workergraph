# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
