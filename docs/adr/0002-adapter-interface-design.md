# ADR-0002: Adapter Interface Design

## Status

Accepted

## Context

WorkerGraph must integrate with multiple background job technologies (Sidekiq, Celery, BullMQ, Kubernetes Jobs, Temporal, SQS, Kafka). Each technology has vastly different APIs, data models, and transport mechanisms.

We needed a uniform abstraction that:
- Supports both polling and streaming ingestion patterns.
- Normalizes heterogeneous data into a common envelope format.
- Enables health checking for operational dashboards.
- Allows demo/synthetic data generation for each adapter.

## Decision

We define an `adapter.Adapter` interface with four methods:

```go
type Adapter interface {
    Name() string
    Kind() string
    Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error)
    Stream(ctx context.Context, sink chan<- domain.Envelope) error
    Health(ctx context.Context) (HealthStatus, error)
}
```

Each adapter is responsible for:
- Connecting to its backing technology (Redis, HTTP, gRPC, etc.).
- Emitting `domain.Envelope` structs with normalized metadata.
- Supporting a `DemoMode` flag that generates synthetic data without real connections.

Adapters are registered via an `adapter.Registry` and polled by the server's `startPolling()` loop.

## Consequences

### Positive

- Adding a new adapter requires only implementing the interface — no changes to core server code.
- The `Envelope` abstraction decouples ingestion from processing (normalizer, detectors).
- Demo mode allows full end-to-end testing without infrastructure dependencies.
- Health checks integrate naturally into the `/v1/adapters/health` endpoint.

### Negative

- The polling model adds latency compared to push-based approaches.
- `Stream()` is underutilized — most adapters implement it as a polling loop wrapper.
- Each adapter must handle its own connection management and error recovery.

### Neutral

- The `since` parameter in `Poll()` is advisory; adapters may ignore it for snapshot-based polling.
