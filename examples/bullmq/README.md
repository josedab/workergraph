# BullMQ Example

Runs WorkerGraph with the BullMQ adapter in demo mode, simulating a Node.js/Redis job processing environment.

## Prerequisites

- Docker and Docker Compose v2+

## Usage

```bash
docker compose up
```

Open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## What This Demonstrates

- BullMQ adapter polling and queue discovery
- Demo mode generating synthetic job data (no real Redis required)
- Queue status, backlog depth, and retry rate monitoring

## Configuration

The example enables the BullMQ adapter via environment variables:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_ADAPTERS_BULLMQ_ENABLED` | `true` | Enable the adapter |
| `WG_ADAPTERS_BULLMQ_DEMO_MODE` | `true` | Use synthetic data |
| `WG_ADAPTERS_BULLMQ_POLL_INTERVAL` | `5s` | Poll frequency |

## Connecting to a Real BullMQ Instance

Disable demo mode and provide your Redis connection:

```yaml
environment:
  WG_ADAPTERS_BULLMQ_ENABLED: "true"
  WG_ADAPTERS_BULLMQ_DEMO_MODE: "false"
  WG_ADAPTERS_BULLMQ_REDIS_ADDR: "redis:6379"
  WG_ADAPTERS_BULLMQ_QUEUE_PREFIX: "bull"
```
