# WorkerGraph Protocol SDK

Shared protocol specification for all [WorkerGraph](https://github.com/workergraph/workergraph) SDK implementations.

## Overview

This package defines the canonical protocol that every WorkerGraph SDK (Go, Python, Node.js, Ruby, Java/Kotlin) must conform to. It is not a runnable SDK itself — it serves as the single source of truth for:

- **Event envelope format** — the JSON structure all SDKs emit
- **Required event types** — `job.started`, `job.completed`, `job.failed`, `job.retrying`, `worker.heartbeat`, `queue.snapshot`
- **Required API methods** — client methods every SDK must implement (`list_queues`, `list_incidents`, `emit_event`, etc.)
- **Auto-instrumentation requirements** — per-language middleware patterns
- **Authentication** — Bearer token and workspace ID header conventions
- **Error handling** — retry and backoff policies
- **Conformance test suite** — validation criteria for SDK compliance

## Usage

Refer to [`PROTOCOL.md`](./PROTOCOL.md) when:

1. **Building a new SDK** — implement all required methods and event types
2. **Updating an existing SDK** — ensure changes stay within spec
3. **Running conformance tests** — validate SDK compliance against the specification

## SDK Implementations

| Language | Package | Path |
| --- | --- | --- |
| Go | `workergraph/sdks/go` | [`sdks/go/`](../go/) |
| Python | `workergraph-sdk` | [`sdks/python/`](../python/) |
| Node.js | `@workergraph/sdk` | [`sdks/node/`](../node/) |
| Ruby | `workergraph` | [`sdks/ruby/`](../ruby/) |
| Widgets | `@workergraph/widgets` | [`sdks/widgets/`](../widgets/) |

## Resources

- [Protocol Specification](./PROTOCOL.md)
- [REST API Reference](https://workergraph.io/docs/api-reference/rest-api)
- [Contributing Guide](../../CONTRIBUTING.md)

## License

Apache-2.0 — see [LICENSE](../../LICENSE).
