---
id: architecture
title: Architecture
sidebar_position: 7
---

# Architecture

WorkerGraph is organized into seven layers.

```mermaid
flowchart TD
  A[1. Adapter Layer] --> AB[1.5 EventBus]
  AB --> B[2. Normalization Layer]
  B --> C[3. Operational Graph Layer]
  C --> D[4. Query and Policy Layer]
  D --> E[5. Remediation Layer]
  E --> F[6. Presentation Layer]
```

## System Overview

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

## 1. Adapter layer

Packages under `internal/adapter/` talk to source systems and emit normalized envelopes.

## 1.5 EventBus

`internal/bus/bus.go` is an in-process publish/subscribe hub that connects adapters (publishers) to normalizers (subscribers). Each adapter publishes `domain.Envelope` events to the bus, and the normalization layer subscribes to receive them. The bus fans out each envelope to every subscriber channel. If a subscriber's buffer is full the event is dropped and counted. All methods are safe for concurrent use.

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
