# WorkerGraph Examples

Each subdirectory contains a Docker Compose scenario for running WorkerGraph with a specific adapter. These examples are designed to help new users get started quickly.

## Quick Start

Pick an adapter and run:

```bash
cd <adapter>/
docker compose up
```

Then open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## Available Examples

| Adapter    | Directory     | Description                              |
|------------|---------------|------------------------------------------|
| Sidekiq    | `sidekiq/`    | Ruby/Redis-based background jobs         |
| Celery     | `celery/`     | Python distributed task queue            |
| BullMQ     | `bullmq/`     | Node.js/Redis job processing            |
| Kubernetes | `kubernetes/` | Kubernetes Job/CronJob monitoring        |
| Temporal   | `temporal/`   | Temporal workflow engine                 |
| SQS        | `sqs/`        | AWS SQS (LocalStack)                    |
| Kafka      | `kafka/`      | Apache Kafka consumer group monitoring   |
| OTEL       | `otel/`       | OpenTelemetry span ingestion             |

## Prerequisites

- Docker and Docker Compose v2+
- At least 2 GB of available memory for most examples

## Notes

- All examples use **demo mode** by default so no external dependencies are required.
- Configuration is passed via environment variables in the compose files.
- The WorkerGraph server is available at `http://localhost:8080` in all examples.
