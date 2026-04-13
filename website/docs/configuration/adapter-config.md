---
title: Adapter Configuration
sidebar_position: 2
---

# Adapter Configuration

WorkerGraph defines typed config blocks for Sidekiq, Celery, and BullMQ adapters.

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

## Poll interval notes

The server converts `poll_interval` values with `time.ParseDuration`, so use values like:

- `5s`
- `15s`
- `1m`

## Workspace IDs

`workspace_id` is important because it scopes emitted entities. If you operate multiple environments or clusters, give each adapter a meaningful workspace id.
