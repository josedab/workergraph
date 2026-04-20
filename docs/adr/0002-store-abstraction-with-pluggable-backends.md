# ADR-0002: Store Abstraction with Pluggable Backends

## Status

Accepted

## Context

WorkerGraph needs persistent storage for queues, jobs, workers, incidents,
policies, and other domain entities. We want to support both a zero-dependency
in-memory mode for local development and single-binary deployments, and a
PostgreSQL mode for production durability and scalability. The data access
layer should not leak backend-specific details into handlers or the detection
engine.

## Decision

We define fine-grained store interfaces in `internal/store/` (e.g.,
`QueueStore`, `JobStore`, `IncidentStore`) with method signatures that accept
`context.Context` and return domain types. Two implementations exist:

- **`memory.Store`** — in-process maps protected by `sync.RWMutex`, suitable
  for development, demos, and CI tests.
- **`postgres.Store`** — backed by PostgreSQL with automatic schema migrations
  via `Migrate(ctx)`.

The server selects the backend at startup based on the `database.driver`
configuration value. All handlers and engines depend only on the interfaces.

## Consequences

- New storage backends (e.g., SQLite, DynamoDB) can be added without modifying
  business logic.
- The in-memory store makes the server runnable with zero external dependencies.
- The interface-per-entity pattern results in many small interfaces, which is
  idiomatic Go but increases the surface area of the store contract.
- PostgreSQL-specific features (transactions, advisory locks) are not exposed
  through the generic interface and must be handled within the postgres package.
