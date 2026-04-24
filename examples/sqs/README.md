# SQS Example

Runs WorkerGraph with the SQS adapter in demo mode, simulating AWS SQS queue monitoring.

## Prerequisites

- Docker and Docker Compose v2+

## Usage

```bash
docker compose up
```

Open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## What This Demonstrates

- SQS adapter polling queue depth and message metrics
- Demo mode generating synthetic queue data (no real AWS required)
- Queue backlog and consumer health monitoring

## Configuration

The example enables the SQS adapter via environment variables:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_ADAPTERS_SQS_ENABLED` | `true` | Enable the adapter |
| `WG_ADAPTERS_SQS_DEMO_MODE` | `true` | Use synthetic data |
| `WG_ADAPTERS_SQS_REGION` | `us-east-1` | AWS region |
| `WG_ADAPTERS_SQS_POLL_INTERVAL` | `5s` | Poll frequency |

## Connecting to Real SQS Queues

Disable demo mode and provide your queue URLs:

```yaml
environment:
  WG_ADAPTERS_SQS_ENABLED: "true"
  WG_ADAPTERS_SQS_DEMO_MODE: "false"
  WG_ADAPTERS_SQS_REGION: "us-east-1"
  WG_ADAPTERS_SQS_QUEUE_URLS: "https://sqs.us-east-1.amazonaws.com/123456789/my-queue"
```

For local development with LocalStack, set `WG_ADAPTERS_SQS_ENDPOINT=http://localhost:4566`.
