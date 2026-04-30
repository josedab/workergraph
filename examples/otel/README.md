# OTEL Example

Runs WorkerGraph with OpenTelemetry span ingestion enabled, mapping OTel `messaging.*` semantic conventions to WorkerGraph queues and workers.

## Prerequisites

- Docker and Docker Compose v2+

## Usage

```bash
docker compose up
```

Open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## What This Demonstrates

- OpenTelemetry span ingestion via HTTP/JSON
- Mapping `messaging.system` spans to queues
- Mapping `CONSUMER` kind spans to workers
- Automatic technology detection from OTel semantic conventions

## Configuration

The example enables the OTEL adapter via environment variables:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_OTEL_ENABLED` | `true` | Enable OTel span ingestion |
| `WG_OTEL_ENDPOINT` | `localhost:4317` | OTel collector endpoint |
| `WG_OTEL_SERVICE_NAME` | `workergraph` | Service name for OTel spans |

## Sending Test Spans

You can POST OTel spans directly to WorkerGraph:

```bash
curl -X POST http://localhost:8080/v1/otel/spans \
  -H 'Content-Type: application/json' \
  -d '[{
    "trace_id": "abc123",
    "span_id": "span-1",
    "name": "process_order",
    "kind": "CONSUMER",
    "start_time": "2025-01-15T10:00:00Z",
    "end_time": "2025-01-15T10:00:01Z",
    "status": "ok",
    "attributes": {
      "messaging.system": "kafka",
      "messaging.destination.name": "orders",
      "messaging.consumer.group": "order-processor"
    }
  }]'
```
