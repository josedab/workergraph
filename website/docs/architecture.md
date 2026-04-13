---
id: architecture
title: Architecture
sidebar_position: 7
---

# Architecture

WorkerGraph is organized into six layers.

```mermaid
flowchart TD
  A[1. Adapter Layer] --> B[2. Normalization Layer]
  B --> C[3. Operational Graph Layer]
  C --> D[4. Query and Policy Layer]
  D --> E[5. Remediation Layer]
  E --> F[6. Presentation Layer]
```

## 1. Adapter layer

Packages under `internal/adapter/` talk to source systems and emit normalized envelopes.

## 2. Normalization layer

`internal/normalize` converts envelopes into `Queue`, `Job`, `Attempt`, and `Worker` entities.

## 3. Operational graph layer

The in-memory store in `internal/store/memory` maintains the graph and materialized entity views.

## 4. Query and policy layer

REST, GraphQL, and MCP all read from the same stores. Policies also live in the same domain model.

## 5. Remediation layer

The REST API can create remediation plans and approve them. Plans are auditable and approval-oriented.

## 6. Presentation layer

Users consume the system through:

- REST API
- GraphQL API
- MCP server
- CLI
- Next.js dashboard

## Why Go + Next.js

- Go keeps the ingest, normalization, and API paths small and easy to deploy.
- Next.js provides a fast operator UI with typed data-fetching and dark-theme UX.
- Docker and Helm keep deployment straightforward.
