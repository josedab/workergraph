# Kafka Example

Runs WorkerGraph with the Kafka adapter in demo mode, simulating Apache Kafka consumer group monitoring.

## Prerequisites

- Docker and Docker Compose v2+

## Usage

```bash
docker compose up
```

Open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## What This Demonstrates

- Kafka adapter polling consumer group lag and partition status
- Demo mode generating synthetic consumer group data (no real Kafka required)
- Topic monitoring and consumer health tracking

## Configuration

The example enables the Kafka adapter via environment variables:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_ADAPTERS_KAFKA_ENABLED` | `true` | Enable the adapter |
| `WG_ADAPTERS_KAFKA_DEMO_MODE` | `true` | Use synthetic data |
| `WG_ADAPTERS_KAFKA_POLL_INTERVAL` | `5s` | Poll frequency |

## Connecting to a Real Kafka Cluster

Disable demo mode and provide your broker addresses:

```yaml
environment:
  WG_ADAPTERS_KAFKA_ENABLED: "true"
  WG_ADAPTERS_KAFKA_DEMO_MODE: "false"
  WG_ADAPTERS_KAFKA_BROKERS: "kafka:9092"
  WG_ADAPTERS_KAFKA_GROUP_ID: "workergraph"
  WG_ADAPTERS_KAFKA_TOPICS: "orders,payments"
```
