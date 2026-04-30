---
title: Adapter Configuration
sidebar_position: 2
---

# Adapter Configuration

WorkerGraph defines typed config blocks for Sidekiq, Celery, BullMQ, Kubernetes, Temporal, SQS, Kafka, and OTEL adapters.

## Sidekiq config

```yaml
adapters:
  sidekiq:
    enabled: true
    redis_addr: localhost:6379
    namespace: default
    poll_interval: 15s
    workspace_id: demo-sidekiq
```

| Key | Type | Description |
| --- | --- | --- |
| `enabled` | bool | enable or disable adapter startup |
| `redis_addr` | string | Redis address used by the adapter |
| `namespace` | string | Sidekiq namespace prefix |
| `poll_interval` | string | Go duration string such as `15s` |
| `workspace_id` | string | namespace used for emitted entity ids |

## Celery config

```yaml
adapters:
  celery:
    enabled: true
    broker_url: redis://localhost:6379/0
    result_backend: redis://localhost:6379/1
    poll_interval: 20s
    workspace_id: demo-celery
```

| Key | Type | Description |
| --- | --- | --- |
| `enabled` | bool | enable or disable adapter startup |
| `broker_url` | string | Celery broker URL (e.g. Redis or AMQP) |
| `result_backend` | string | Celery result backend URL |
| `poll_interval` | string | Go duration string such as `20s` |
| `workspace_id` | string | namespace used for emitted entity ids |

## BullMQ config

```yaml
adapters:
  bullmq:
    enabled: true
    redis_addr: localhost:6379
    queue_prefix: bull
    poll_interval: 25s
    workspace_id: demo-bullmq
```

| Key | Type | Description |
| --- | --- | --- |
| `enabled` | bool | enable or disable adapter startup |
| `redis_addr` | string | Redis address used by the adapter |
| `queue_prefix` | string | BullMQ queue key prefix |
| `poll_interval` | string | Go duration string such as `25s` |
| `workspace_id` | string | namespace used for emitted entity ids |

## Poll interval notes

The server converts `poll_interval` values with `time.ParseDuration`, so use values like:

- `5s`
- `15s`
- `1m`

## Workspace IDs

`workspace_id` is important because it scopes emitted entities. If you operate multiple environments or clusters, give each adapter a meaningful workspace id.

## Kubernetes config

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

| Key | Type | Description |
| --- | --- | --- |
| `enabled` | bool | enable or disable adapter startup |
| `api_server` | string | Kubernetes API server URL |
| `bearer_token` | string | Bearer token for authentication (leave empty for in-cluster auth) |
| `namespace` | string | Kubernetes namespace to watch for jobs |
| `poll_interval` | string | Go duration string such as `30s` |
| `workspace_id` | string | namespace used for emitted entity ids |
| `insecure` | bool | skip TLS verification (not recommended for production) |

## Temporal config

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

| Key | Type | Description |
| --- | --- | --- |
| `enabled` | bool | enable or disable adapter startup |
| `host_port` | string | Temporal frontend service address |
| `namespace` | string | Temporal namespace to observe |
| `poll_interval` | string | Go duration string such as `15s` |
| `workspace_id` | string | namespace used for emitted entity ids |
| `demo_mode` | bool | when true, generates synthetic workflow data instead of connecting to a real Temporal cluster |

## SQS config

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

| Key | Type | Description |
| --- | --- | --- |
| `enabled` | bool | enable or disable adapter startup |
| `region` | string | AWS region for the SQS queues |
| `queue_urls` | []string | list of SQS queue URLs to monitor |
| `poll_interval` | string | Go duration string such as `30s` |
| `workspace_id` | string | namespace used for emitted entity ids |
| `demo_mode` | bool | when true, generates synthetic SQS data instead of connecting to AWS |

## Kafka config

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

| Key | Type | Description |
| --- | --- | --- |
| `enabled` | bool | enable or disable adapter startup |
| `brokers` | []string | list of Kafka broker addresses |
| `group_id` | string | consumer group ID to monitor |
| `topics` | []string | list of Kafka topics to observe |
| `poll_interval` | string | Go duration string such as `15s` |
| `workspace_id` | string | namespace used for emitted entity ids |
| `demo_mode` | bool | when true, generates synthetic Kafka data instead of connecting to real brokers |

## OTEL config

```yaml
otel:
  enabled: true
  endpoint: localhost:4317
  service_name: workergraph
  sample_rate: 1.0
```

| Key | Type | Description |
| --- | --- | --- |
| `enabled` | bool | enable or disable OpenTelemetry span ingestion |
| `endpoint` | string | gRPC endpoint for the OTel collector (e.g. `localhost:4317`) |
| `service_name` | string | service name reported in OTel spans |
| `sample_rate` | float64 | sampling rate for span ingestion (0.0–1.0, where 1.0 means ingest all spans) |

### Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `WG_OTEL_ENABLED` | `false` | Enable OTel span ingestion |
| `WG_OTEL_ENDPOINT` | `localhost:4317` | OTel collector endpoint |
| `WG_OTEL_SERVICE_NAME` | `workergraph` | Service name for OTel |
