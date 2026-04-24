# Temporal Example

Runs WorkerGraph with the Temporal adapter in demo mode, simulating Temporal workflow monitoring.

## Prerequisites

- Docker and Docker Compose v2+

## Usage

```bash
docker compose up
```

Open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## What This Demonstrates

- Temporal adapter polling workflow execution status
- Demo mode generating synthetic workflow data (no real Temporal server required)
- Workflow completion rate and task queue monitoring

## Configuration

The example enables the Temporal adapter via environment variables:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_ADAPTERS_TEMPORAL_ENABLED` | `true` | Enable the adapter |
| `WG_ADAPTERS_TEMPORAL_DEMO_MODE` | `true` | Use synthetic data |
| `WG_ADAPTERS_TEMPORAL_POLL_INTERVAL` | `5s` | Poll frequency |

## Connecting to a Real Temporal Server

Disable demo mode and provide your Temporal connection:

```yaml
environment:
  WG_ADAPTERS_TEMPORAL_ENABLED: "true"
  WG_ADAPTERS_TEMPORAL_DEMO_MODE: "false"
  WG_ADAPTERS_TEMPORAL_HOST_PORT: "temporal:7233"
  WG_ADAPTERS_TEMPORAL_NAMESPACE: "default"
```
