# ADR-0001: Adapter Pattern for Queue Technologies

## Status

Accepted

## Context

WorkerGraph must integrate with multiple background-job queue technologies
(Sidekiq, Celery, BullMQ, Kubernetes Jobs, Temporal, SQS, Kafka) without
coupling the core domain to any single implementation. Each technology exposes
different APIs, data models, and polling semantics, but the normalizer and
detection engine need a uniform event stream.

## Decision

We adopt the **adapter pattern** via the `adapter.Adapter` interface defined in
`internal/adapter/`. Each technology implements `Poll(ctx, since) ([]Envelope, error)`
and `Name() string`. Adapters are registered with an `adapter.Registry` at
startup and polled on independent intervals. Raw technology-specific data is
converted into canonical `domain.Envelope` events before entering the event bus.

Key design choices:
- **Pull-based polling** rather than push webhooks, so WorkerGraph works without
  requiring configuration changes on the monitored systems.
- **Adapter Registry** allows runtime health checks and future hot-reloading.
- **Envelope normalization** happens outside adapters, in the `normalize` package,
  keeping adapters focused on data extraction.

## Consequences

- Adding a new queue technology requires only a new adapter package implementing
  the `Adapter` interface—no changes to the core domain or detection engine.
- The pull-based model introduces polling latency (configurable per adapter).
- All adapters share the same `Envelope` schema, so technology-specific fields
  must be mapped into generic metadata maps.
