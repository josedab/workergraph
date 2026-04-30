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

### Temporal

```yaml
adapters:
  temporal:
    enabled: true
    host_port: localhost:7233
    namespace: default
    poll_interval: 15s
    workspace_id: temporal-prod
    demo_mode: false
```

The Temporal adapter maps workflows to queues and activity workers to WorkerGraph workers. It polls the Temporal frontend service for workflow execution status and task queue backlogs.

### SQS

```yaml
adapters:
  sqs:
    enabled: true
    region: us-east-1
    queue_urls:
      - https://sqs.us-east-1.amazonaws.com/123456789/my-queue
    poll_interval: 30s
    workspace_id: sqs-prod
    demo_mode: false
```

The SQS adapter monitors AWS SQS queues, tracking message counts, in-flight messages, and dead-letter queue depth. Demo mode generates synthetic SQS data without connecting to AWS.

### Kafka

```yaml
adapters:
  kafka:
    enabled: true
    brokers:
      - localhost:9092
    group_id: workergraph-consumer
    topics:
      - my-topic
    poll_interval: 15s
    workspace_id: kafka-prod
    demo_mode: false
```

The Kafka adapter monitors consumer group lag, partition assignment, and topic throughput. It maps consumer groups to worker pools and topics to queues.

### Kubernetes

```yaml
adapters:
  kubernetes:
    enabled: true
    api_server: https://kubernetes.default.svc
    bearer_token: ""
    namespace: default
    poll_interval: 30s
    workspace_id: k8s-prod
    insecure: false
```

The Kubernetes adapter maps K8s Jobs to queues and Pods to workers. It polls the Kubernetes API for job status, pod health, and container restart counts.

### OTEL

The OTEL adapter ingests OpenTelemetry spans tagged with `messaging.*` semantic conventions and maps them to WorkerGraph entities. It exposes an HTTP endpoint for receiving spans:

- Spans with `messaging.system` attributes are mapped to queues
- `CONSUMER` kind spans are mapped to workers
- The `messaging.destination.name` attribute determines the queue identity

```yaml
otel:
  enabled: true
  endpoint: localhost:4317
  service_name: workergraph
```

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
- Temporal interval defaults to `15s`
- SQS interval defaults to `15s`
- Kafka interval defaults to `15s`
- Kubernetes interval defaults to `30s`

## When to write a custom adapter

Write one when:

- you use a worker system that WorkerGraph does not ship with
- you need richer source metadata than the demo adapters emit
- you want to push your own normalized envelopes from an internal platform

Read [Writing Custom Adapters](../guides/writing-custom-adapters.md) for a concrete implementation.
