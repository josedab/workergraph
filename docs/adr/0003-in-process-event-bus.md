# ADR-0003: In-Process Event Bus

## Status

Accepted

## Context

Adapter poll results need to be distributed to multiple consumers: the
normalizer (which writes to stores), the detection engine (which generates
incidents), the metrics recorder, and SSE/GraphQL subscription endpoints.
We needed a pub/sub mechanism that is simple, low-latency, and does not
require external infrastructure.

## Decision

We implement an in-process event bus (`internal/bus/`) using a buffered Go
channel. The bus supports a single publisher (`Publish`) and multiple
subscribers via `Subscribe()`, which returns a dedicated channel. The bus
has a configurable buffer size (default 256) and tracks dropped events when
subscribers fall behind.

Key design choices:
- **Buffered channel with drop semantics** — a slow subscriber does not block
  the publisher or other subscribers. Drops are counted and exposed via the
  `/health` endpoint.
- **Fan-out via goroutines** — each published event is delivered to all active
  subscriber channels.
- **Graceful shutdown** — `Close()` closes all subscriber channels, allowing
  consumers to drain and exit.

## Consequences

- Zero external dependencies for event distribution; the entire system runs in
  a single process.
- Not suitable for multi-instance deployments without adding an external
  message broker (e.g., Redis Pub/Sub, NATS). This is an intentional trade-off
  for simplicity in the current single-server architecture.
- The drop-on-full policy means transient subscriber slowdowns can cause data
  loss. The `Dropped()` counter makes this observable.
- Event replay is supported separately via `replay.EventLog`, which persists
  events with a configurable retention window.
