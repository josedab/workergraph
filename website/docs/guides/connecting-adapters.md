---
title: Connecting Adapters
sidebar_position: 1
---

# Connecting Adapters

WorkerGraph loads Sidekiq, Celery, BullMQ, Kubernetes, Temporal, SQS, and Kafka adapters from `workergraph.yaml`.

## Base pattern

```yaml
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

  kubernetes:
    enabled: true
    namespace: default
    poll_interval: 10s
    workspace_id: demo-kubernetes

  temporal:
    enabled: true
    host_port: localhost:7233
    namespace: default
    poll_interval: 10s
    workspace_id: demo-temporal

  sqs:
    enabled: true
    region: us-east-1
    poll_interval: 10s
    workspace_id: demo-sqs

  kafka:
    enabled: true
    brokers:
      - localhost:9092
    group_id: workergraph
    poll_interval: 10s
    workspace_id: demo-kafka
```

## Sidekiq

Use when your queues are backed by Redis and Sidekiq semantics.

```yaml
adapters:
  sidekiq:
    enabled: true
    redis_addr: redis.internal:6379
    namespace: app
    poll_interval: 15s
    workspace_id: prod-sidekiq
```

Verify:

```bash
curl http://localhost:8080/v1/adapters/health | jq '.data.sidekiq'
```

## Celery

Use when your workers report through a Celery broker and result backend.

```yaml
adapters:
  celery:
    enabled: true
    broker_url: redis://redis.internal:6379/0
    result_backend: redis://redis.internal:6379/1
    poll_interval: 20s
    workspace_id: prod-celery
```

Verify:

```bash
curl http://localhost:8080/v1/adapters/health | jq '.data.celery'
```

## BullMQ

Use when your worker system is BullMQ-based.

```yaml
adapters:
  bullmq:
    enabled: true
    redis_addr: redis.internal:6379
    queue_prefix: bull
    poll_interval: 25s
    workspace_id: prod-bullmq
```

Verify:

```bash
curl http://localhost:8080/v1/adapters/health | jq '.data.bullmq'
```

## Kubernetes

Use when monitoring Kubernetes Jobs and CronJobs.

```yaml
adapters:
  kubernetes:
    enabled: true
    api_server: https://kubernetes.default.svc
    bearer_token: ""
    namespace: default
    poll_interval: 10s
    workspace_id: prod-kubernetes
    insecure: false
```

When running inside the cluster, leave `api_server` and `bearer_token` empty to use in-cluster config. Set `insecure: true` only for local development.

Verify:

```bash
curl http://localhost:8080/v1/adapters/health | jq '.data.kubernetes'
```

## Temporal

Use when monitoring Temporal workflows.

```yaml
adapters:
  temporal:
    enabled: true
    host_port: temporal.internal:7233
    namespace: default
    poll_interval: 10s
    workspace_id: prod-temporal
```

Verify:

```bash
curl http://localhost:8080/v1/adapters/health | jq '.data.temporal'
```

## SQS

Use when monitoring AWS SQS queues.

```yaml
adapters:
  sqs:
    enabled: true
    region: us-east-1
    queue_urls:
      - https://sqs.us-east-1.amazonaws.com/123456789/my-queue
    poll_interval: 10s
    workspace_id: prod-sqs
```

AWS credentials are resolved via the standard SDK chain (environment variables, instance profile, etc.). For local development with LocalStack, set `endpoint`:

```yaml
adapters:
  sqs:
    enabled: true
    region: us-east-1
    endpoint: http://localhost:4566
    poll_interval: 5s
    workspace_id: dev-sqs
    demo_mode: true
```

Verify:

```bash
curl http://localhost:8080/v1/adapters/health | jq '.data.sqs'
```

## Kafka

Use when monitoring Kafka consumer groups.

```yaml
adapters:
  kafka:
    enabled: true
    brokers:
      - kafka.internal:9092
    group_id: workergraph
    topics:
      - orders
      - payments
    poll_interval: 10s
    workspace_id: prod-kafka
```

Verify:

```bash
curl http://localhost:8080/v1/adapters/health | jq '.data.kafka'
```

## Generic adapter

The repository also includes a generic adapter package for webhook-style ingest of normalized envelopes.

Minimal ingest example:

```bash
curl http://localhost:9000/ingest \
  -H 'Content-Type: application/json' \
  -d '{
    "event_id": "generic-1",
    "workspace_id": "external-demo",
    "source": {
      "technology": "generic",
      "adapter_version": "push/v1",
      "cluster": "external"
    },
    "entity_type": "queue",
    "entity_id": "external:queue:payments",
    "event_type": "queue.snapshot",
    "occurred_at": "2025-05-02T16:00:00Z",
    "normalized": {
      "queue_id": "external:queue:payments",
      "status": "degraded"
    },
    "source_metadata": {
      "name": "payments",
      "environment": "prod",
      "risk_score": 91,
      "backlog_depth": 12000,
      "retry_rate": 0.34,
      "drain_eta_seconds": 480
    }
  }'
```

## Recommended rollout order

1. connect one adapter in one environment
2. confirm `/health` and `/v1/adapters/health`
3. confirm queue, worker, and incident data in the dashboard
4. add ownership and policies
5. expand to more systems
