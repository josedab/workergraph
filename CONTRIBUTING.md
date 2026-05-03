# Contributing to WorkerGraph

Thanks for your interest in improving WorkerGraph.

This guide explains how to get a local environment running, how the codebase is organized, and how to contribute changes that are easy to review and maintain.

## Development Setup

### Prerequisites

- Go 1.26+
- Node.js 20+ (for dashboard development)
- Git
- Optional: Docker, Redis, and representative worker systems if you want to test adapters against non-demo sources

### Clone and verify

```bash
git clone https://github.com/workergraph/workergraph.git
cd workergraph

make build
make test
```

### Multi-module workspace

The repository contains a Go workspace (`go.work`) that links the root module and `sdks/go/`. This enables seamless cross-module development without publishing intermediate versions. The `go.work` and `go.work.sum` files are in `.gitignore` since workspace files are local-only by convention.

To recreate the workspace locally:

```bash
go work init . sdks/go
```

### Install git hooks

Two options are available for pre-commit hooks:

**Option A — Makefile hook (recommended):**

```bash
make install-hooks
```

This installs a pre-commit hook that runs `make check` (format check, vet, and tests) before each commit.

**Option B — pre-commit framework:**

```bash
pip install pre-commit
pre-commit install
```

This uses `.pre-commit-config.yaml` which runs `make check-fast` (format check, vet, and short tests).

### Running locally

```bash
# Start the API server
make run

# Query it with the CLI
go run ./cmd/cli query queues

# Start the stdio MCP server
go run ./cmd/cli mcp

# Start the dashboard in development mode
make dashboard-dev
```

## `pkg/` vs `internal/` Boundary

WorkerGraph follows Go's standard module layout:

- **`pkg/`** — Public importable packages. Code here is part of the library's external API surface. External consumers (e.g., the Go SDK at `sdks/go/`) depend on `pkg/sdk/`. Changes to `pkg/` types are breaking changes for downstream users and must be made carefully.
- **`internal/`** — Private implementation packages. Code here is only importable by packages within this module. Adapters, store implementations, API handlers, detection engines, and server wiring all live in `internal/` because they are not meant for external consumption.

**Decision guide:**
- If a type or function is needed by external Go programs importing WorkerGraph as a library → `pkg/`
- If a type or function is only used by the server, CLI, or other internal packages → `internal/`
- Domain types (`internal/domain/`) are internal but are serialized to JSON for the REST/GraphQL APIs. They are not directly importable by external Go code; the SDK in `pkg/sdk/` provides the public Go API.

## Code Organization

```text
cmd/
  cli/                 Cobra-based CLI entrypoint
  server/              HTTP server entrypoint
  adapters/            Standalone adapter entrypoints

web/
  dashboard/           Next.js operator dashboard

internal/
  adapter/             Shared adapter interface and adapter implementations
  api/rest/            REST handlers and router
  api/graphql/         GraphQL schema and resolvers
  api/mcp/             MCP server and tool dispatch
  bus/                 In-memory event bus
  config/              YAML config model and defaults
  detect/              Incident detectors and detection engine
  domain/              Core entities, enums, filters, and API responses
  middleware/          HTTP middleware
  normalize/           Envelope-to-entity normalization logic
  server/              Runtime wiring for adapters, normalization, APIs, and detectors
  store/               Store interfaces and implementations
```

## How to Add an Adapter

1. **Implement the shared interface** in `internal/adapter/`:
   - `Name()`
   - `Kind()`
   - `Poll(ctx, since)`
   - `Stream(ctx, sink)`
   - `Health(ctx)`
2. **Add a package** under `internal/adapter/<name>/`.
3. **Define a config struct** for connection details, polling intervals, and workspace defaults.
4. **Emit normalized envelopes** using `internal/domain.Envelope` with stable IDs, timestamps, source provenance, and useful `SourceMetadata`.
5. **Register the adapter** in `internal/server/buildAdapters` so the server can construct and run it.
6. **Add tests** covering:
   - adapter identity (`Name`, `Kind`)
   - healthy startup / health checks
   - `Poll` behavior and emitted entity types
7. **Document it** in `README.md` if the adapter is user-visible.

### Adapter design guidelines

- Keep adapters read-only by default.
- Prefer deterministic IDs and timestamps where possible.
- Include enough metadata for the normalizer and detectors to infer relationships.
- Avoid leaking source-specific noise when a common representation is available.

## How to Add a Detector

1. Add a new type in `internal/detect/` that implements:

```go
type Detector interface {
    Name() string
    Detect(ctx context.Context, snapshot *Snapshot) ([]domain.Incident, error)
}
```

2. Keep detection logic:
   - deterministic
   - explainable
   - evidence-oriented
3. Populate `domain.Incident` with:
   - `IncType`
   - `Severity`
   - impacted `QueueIDs`
   - `Findings` with concrete evidence references
4. Register the detector in `internal/server.Run` with appropriate thresholds.
5. Add focused tests for both positive detection and non-triggering cases when useful.

## Testing Guidelines

### Required commands

```bash
make test
make build
```

### All Makefile targets

| Target | Description |
| --- | --- |
| `build` | Build all binaries |
| `test` | Run tests with race detection |
| `test-all` | Run all tests (Go + dashboard) |
| `test-integration` | Run integration tests |
| `test-single` | Run a single test (`TEST=TestName PKG=./internal/...`) |
| `test-coverage` | Generate HTML coverage report |
| `test-dashboard` | Run dashboard tests |
| `lint` | Run golangci-lint |
| `lint-all` | Run all linters (Go + dashboard) |
| `fmt` | Format Go source files |
| `vet` | Run go vet |
| `check` | Run format check, vet, and tests |
| `run` | Start the WorkerGraph server |
| `dev` | Start server with hot-reload (requires air) |
| `run-all` | Start server and dashboard together |
| `run-dashboard` | Alias for dashboard-dev |
| `seed` | Start server with demo data |
| `dashboard-dev` | Start dashboard in development mode |
| `docker` | Build Docker images |
| `docker-up` | Start all services with Docker Compose |
| `docker-down` | Stop Docker Compose services |
| `clean` | Remove build artifacts and node_modules |
| `install-hooks` | Install git pre-commit hook |
| `setup` | One-command project bootstrap |
| `doctor` | Check development environment prerequisites |
| `test-watch` | Re-run tests on file changes (requires entr) |
| `validate-api` | Validate OpenAPI spec |
| `graph` | Generate package dependency graph (requires Graphviz) |
| `changelog` | Auto-generate changelog entries |
| `help` | Show available targets |

### Expectations

- Prefer table-driven tests for detectors, filters, and API surfaces.
- Use `httptest` for REST and GraphQL behavior.
- Keep tests deterministic: fixed times, stable IDs, and explicit fixture data.
- Run `gofmt -w` on any modified Go files before opening a PR.
- If you touch adapters, normalization, or detectors, add or update tests in the same PR.

### What to test

- **Domain changes**: serialization, enums, and filters
- **Store changes**: CRUD, filtering, pagination, concurrency safety
- **Adapter changes**: envelopes, health, polling behavior
- **API changes**: status codes, payload shape, filtering behavior
- **Detection changes**: thresholds, severity, evidence, false-positive behavior

## Working with SDKs

The `sdks/` directory contains client SDKs for integrating with WorkerGraph:

| Directory | Description | Test Command |
|-----------|-------------|--------------|
| [`sdks/go`](sdks/go) | Go SDK for the WorkerGraph API | `cd sdks/go && go test ./...` |
| [`sdks/node`](sdks/node) | Node.js/TypeScript SDK | `cd sdks/node && npm test` |
| [`sdks/python`](sdks/python) | Python SDK (zero external dependencies) | `cd sdks/python && python -m pytest` |
| [`sdks/ruby`](sdks/ruby) | Ruby SDK with retry logic and typed models | `cd sdks/ruby && bundle exec rake test` |
| [`sdks/widgets`](sdks/widgets) | Embeddable JS widgets (badges, feeds, gauges) | `cd sdks/widgets && npm run build` |

Each SDK has its own README with setup and usage instructions. When modifying an SDK, please run its tests before opening a PR.

## Pull Request Process

### Commit Message Format

We use [Conventional Commits](https://www.conventionalcommits.org/) to enable automated changelog generation (`make changelog`). Format your commit messages as:

```
type(scope): description
```

Common types: `feat`, `fix`, `docs`, `refactor`, `test`, `chore`. Examples:

```
feat(adapter): add RabbitMQ adapter
fix(detect): correct stale-queue threshold calculation
docs: update API endpoint documentation
```

### Process

1. Open a focused PR with one coherent change set.
2. Include a clear description covering:
   - what changed
   - why it changed
   - how it was tested
3. Update user-facing docs when behavior or commands change.
4. Keep commits and diffs reviewable; large refactors should be broken into smaller steps whenever possible.
5. Be responsive to review feedback and prefer incremental follow-ups over force-fitting unrelated cleanup.

## Code Conventions

### Error handling

Wrap errors with `%w` so callers can use `errors.Is` / `errors.As`:

```go
return fmt.Errorf("parse config: %w", err)
```

### Logging

Use `log/slog` for all logging. Avoid `fmt.Println` or `log.Printf` in library code:

```go
slog.Info("adapter poll completed", "adapter", name, "events", len(envelopes))
```

### Testing

Use table-driven tests for functions with multiple input/output cases:

```go
tests := []struct {
    name string
    input  string
    want   int
}{
    {"empty", "", 0},
    {"single", "a", 1},
}
for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        got := Len(tt.input)
        if got != tt.want {
            t.Errorf("Len(%q) = %d, want %d", tt.input, got, tt.want)
        }
    })
}
```

### Struct validation

Implement a `Validate() error` method on config and domain structs that need it. Collect all errors before returning:

```go
func (c *Config) Validate() error {
    var errs []string
    if c.Addr == "" {
        errs = append(errs, "addr is required")
    }
    if len(errs) > 0 {
        return fmt.Errorf("validation: %s", strings.Join(errs, "; "))
    }
    return nil
}
```

### Formatting

All Go files must be formatted with `gofmt -s`. Run `make check` before opening a PR.

## Suggested PR Checklist

- [ ] `make check` passes (format, vet, tests)
- [ ] `go build ./...` passes
- [ ] Documentation is updated if needed
- [ ] New behavior is covered by tests

## Questions and Discussions

If you are unsure where a change belongs, open an issue or draft PR with your proposed direction. Small design notes in the PR description are much more helpful than large speculative diffs.
