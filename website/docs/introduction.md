---
id: introduction
title: Introduction
sidebar_position: 1
slug: /
---

# Introduction

WorkerGraph is an open-source observability layer for distributed worker systems.

It sits above queue engines such as Sidekiq, Celery, and BullMQ, captures their events, and turns them into one shared operational graph. Instead of switching between vendor-specific dashboards, queue UIs, and ad-hoc scripts, you get one read model for queues, jobs, attempts, workers, pools, incidents, policies, and remediation plans.

## Why WorkerGraph exists

Worker infrastructure is hard to reason about because every system uses different terms, data models, and failure signals:

- Sidekiq exposes queues, retries, and busy workers through Redis-backed conventions.
- Celery spreads task state across brokers, result backends, and heartbeats.
- BullMQ models jobs and worker state differently again.
- Internal platforms usually add even more custom metadata and ownership rules.

WorkerGraph standardizes that variability into a single schema that works for operators, automation, dashboards, and AI agents.

## What WorkerGraph gives you

- **Multi-system adapters** for Sidekiq, Celery, BullMQ, and generic normalized events.
- **A normalized envelope model** that maps source-specific signals into a shared domain.
- **An operational graph** that links queues to jobs, attempts, workers, pools, owners, incidents, and remediation context.
- **A built-in detection engine** for backlog growth, retry storms, stalled queues, heartbeat gaps, and dead-letter surges.
- **Multiple read surfaces** through REST, GraphQL, MCP, CLI, and the Next.js dashboard.
- **Policy-aware remediation planning** with approval-oriented plan generation and audit entries.

## Who it is for

WorkerGraph is built for:

- platform and SRE teams operating worker fleets across multiple stacks
- backend teams that need consistent queue health and ownership context
- organizations adopting AI agents for safe operational read access
- teams that want one place to inspect queue pressure, retry behavior, and worker capacity

## How the model works

WorkerGraph ingests source events, normalizes them, stores the resulting entities, and exposes them through query APIs.

```mermaid
flowchart LR
  A[Sidekiq / Celery / BullMQ / Generic] --> B[Adapters]
  B --> C[Normalized Envelope]
  C --> D[Operational Graph Store]
  D --> E[REST API]
  D --> F[GraphQL API]
  D --> G[MCP Server]
  D --> H[Dashboard]
  D --> I[CLI]
  D --> J[Detection Engine]
  J --> K[Incidents + Remediation Plans]
```

## Core entities

The current OSS build models these first-class entities:

- `Queue`
- `Job`
- `Attempt`
- `Worker`
- `WorkerPool`
- `Dependency`
- `Incident`
- `Policy`
- `RemediationPlan`
- `Deployment`
- `Owner`
- `AuditEntry`

The most common traversal is:

```text
Queue -> Job -> Attempt -> Worker -> WorkerPool
Queue -> Incident -> RemediationPlan
Queue -> Owner
```

## What ships today

In the current repository you can run:

- a Go HTTP server with REST, GraphQL, and `/mcp`
- a Cobra-based CLI with `serve`, `query`, `adapter`, `mcp`, and `version`
- demo adapters that emit realistic queue, worker, job, and attempt events
- a Next.js dashboard under `web/dashboard`
- Docker Compose and Helm packaging

## Start here

If you want a working environment in a few minutes, go straight to [Getting Started](./getting-started.md).

If you want the deployment path first:

- [Docker Compose quickstart](./quickstart-docker.md)
- [Source quickstart](./quickstart-source.md)

If you want to understand the data model first:

- [Operational Graph](./core-concepts/operational-graph.md)
- [Normalization](./core-concepts/normalization.md)
- [Detection Engine](./core-concepts/detection-engine.md)
