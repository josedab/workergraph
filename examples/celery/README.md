# Celery Example

Runs WorkerGraph with the Celery adapter, monitoring a Python distributed task queue environment.

## Prerequisites

- Docker and Docker Compose v2+

## Usage

```bash
docker compose up
```

Open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## What This Demonstrates

- Celery adapter polling via broker and result backend
- Queue discovery and task monitoring
- Worker status and retry rate tracking

## Configuration

The example enables the Celery adapter via environment variables:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_ADAPTERS_CELERY_ENABLED` | `true` | Enable the adapter |
| `WG_ADAPTERS_CELERY_POLL_INTERVAL` | `5s` | Poll frequency |

## Connecting to a Real Celery Instance

Provide your broker and result backend URLs:

```yaml
environment:
  WG_ADAPTERS_CELERY_ENABLED: "true"
  WG_ADAPTERS_CELERY_BROKER_URL: "redis://redis:6379/0"
  WG_ADAPTERS_CELERY_RESULT_BACKEND: "redis://redis:6379/1"
```
