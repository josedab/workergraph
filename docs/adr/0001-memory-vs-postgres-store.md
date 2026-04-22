# ADR-0001: Memory vs PostgreSQL Store

## Status

Accepted

## Context

WorkerGraph needs a persistence layer for queues, jobs, workers, incidents, policies, and other domain entities. We needed to decide between:

1. **Memory-only store** — fast, zero dependencies, ideal for development and demos.
2. **PostgreSQL store** — durable, production-grade, supports concurrent access.
3. **Both, with runtime selection** — flexibility at the cost of maintaining two implementations.

Key considerations:
- New users and contributors need a zero-friction setup experience.
- Production deployments require durable storage with ACID guarantees.
- The store interfaces are already defined; implementations are swappable.

## Decision

We implement **both** a memory store and a PostgreSQL store, selected at runtime via the `database.driver` configuration field. The memory store is the default when no PostgreSQL DSN is provided.

Both stores implement the same set of `store.*Store` interfaces (QueueStore, JobStore, etc.), ensuring identical behavior regardless of backend.

## Consequences

### Positive

- Zero-dependency onboarding: `go run` just works with the memory store.
- Production readiness: PostgreSQL provides durability, indexing, and horizontal read scaling.
- Interface-driven design makes adding new backends (e.g., SQLite) straightforward.

### Negative

- Two implementations to maintain and keep in sync.
- Memory store is not suitable for multi-instance deployments (no shared state).
- PostgreSQL store requires migration management.

### Neutral

- The graceful fallback (warn and use memory if DSN is missing) keeps the UX smooth.
