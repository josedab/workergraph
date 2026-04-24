# Sidekiq Example

Runs WorkerGraph with the Sidekiq adapter in demo mode, simulating a Ruby/Redis-based background job environment.

## Prerequisites

- Docker and Docker Compose v2+

## Usage

```bash
docker compose up
```

Open [http://localhost:8080](http://localhost:8080) to access the WorkerGraph dashboard.

## What This Demonstrates

- Sidekiq adapter polling and queue discovery
- Demo mode generating synthetic job data (no real Redis required)
- Queue backlog, retry rate, and worker status monitoring

## Configuration

The example enables the Sidekiq adapter via environment variables:

| Variable | Value | Description |
|----------|-------|-------------|
| `WG_ADAPTERS_SIDEKIQ_ENABLED` | `true` | Enable the adapter |
| `WG_ADAPTERS_SIDEKIQ_DEMO_MODE` | `true` | Use synthetic data |
| `WG_ADAPTERS_SIDEKIQ_NAMESPACE` | `demo` | Sidekiq namespace |
| `WG_ADAPTERS_SIDEKIQ_POLL_INTERVAL` | `5s` | Poll frequency |

## Connecting to a Real Sidekiq Instance

Disable demo mode and provide your Redis connection:

```yaml
environment:
  WG_ADAPTERS_SIDEKIQ_ENABLED: "true"
  WG_ADAPTERS_SIDEKIQ_DEMO_MODE: "false"
  WG_ADAPTERS_SIDEKIQ_REDIS_ADDR: "redis:6379"
  WG_ADAPTERS_SIDEKIQ_NAMESPACE: "app"
```
