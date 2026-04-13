---
title: Adapters
sidebar_position: 2
---

# Adapters

Adapters are WorkerGraph's ingest layer.

Each adapter knows how to talk to one source system, gather queue and worker signals, and emit normalized envelopes into the control plane.

## Shared interface

Every built-in adapter implements the same Go interface:

```go
package adapter

import (
    "context"
    "time"

    "github.com/workergraph/workergraph/internal/domain"
)

type Adapter interface {
    Name() string
    Kind() string
    Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error)
    Stream(ctx context.Context, sink chan<- domain.Envelope) error
    Health(ctx context.Context) (HealthStatus, error)
}
```

## What an adapter is responsible for

- identify itself with a stable `Name` and `Kind`
- fetch data from a queue or worker system
- emit `domain.Envelope` values for queues, jobs, attempts, and workers
- surface health details for `/health` and `/v1/adapters/health`

## Runtime flow

```mermaid
flowchart LR
  A[Adapter Poll or Stream] --> B[Envelope]
  B --> C[Event Bus]
  C --> D[Normalizer]
  D --> E[Queue / Job / Attempt / Worker stores]
  E --> F[REST / GraphQL / MCP / Dashboard]
```

## Built-in adapters

### Sidekiq

Config fields used by the runtime:

```yaml
adapters:
  sidekiq:
    enabled: true
    redis_addr: localhost:6379
    namespace: default
    poll_interval: 15s
    workspace_id: demo-sidekiq
```

The demo adapter emits:

- queue snapshots
- worker heartbeats
- job enqueue events
- attempt start events

### Celery

```yaml
adapters:
  celery:
    enabled: true
    broker_url: redis://localhost:6379/0
    result_backend: redis://localhost:6379/1
    poll_interval: 20s
    workspace_id: demo-celery
```

The demo adapter emits queue snapshots, worker heartbeats, failed jobs, and failed attempts.

### BullMQ

```yaml
adapters:
  bullmq:
    enabled: true
    redis_addr: localhost:6379
    queue_prefix: bull
    poll_interval: 25s
    workspace_id: demo-bullmq
```

The demo adapter emits a stalled queue, busy workers, failed jobs, and failed attempts.

### Generic adapter

The generic adapter accepts already-normalized envelopes over HTTP and can be embedded independently.

It exposes:

- `POST /ingest` to submit one envelope or an array of envelopes
- `GET /healthz` to verify readiness

## Adapter health

Health status is modeled as:

```go
type HealthStatus struct {
    Healthy     bool      `json:"healthy"`
    Message     string    `json:"message"`
    LastCheckAt time.Time `json:"last_check_at"`
}
```

That exact shape appears in `/health` and `/v1/adapters/health`.

## Polling in the default server

The server builds enabled adapters from config, registers them, then starts periodic polling. In the current runtime:

- Sidekiq interval defaults to `15s`
- Celery interval defaults to `20s`
- BullMQ interval defaults to `25s`

## When to write a custom adapter

Write one when:

- you use a worker system that WorkerGraph does not ship with
- you need richer source metadata than the demo adapters emit
- you want to push your own normalized envelopes from an internal platform

Read [Writing Custom Adapters](../guides/writing-custom-adapters.md) for a concrete implementation.
