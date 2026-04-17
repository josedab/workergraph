---
id: contributing
title: Contributing
sidebar_position: 10
---

# Contributing

Thanks for contributing to WorkerGraph.

## Local setup

```bash
cd workergraph
make build
make test
```

## Useful commands

```bash
make run
make dashboard-dev
make lint
```

## Additional development targets

| Target | Description |
| --- | --- |
| `make doctor` | Check that all development prerequisites (Go, Node.js, npm, Docker, air, golangci-lint) are installed and meet minimum versions |
| `make seed` | Build and start the server with in-memory store and demo adapters (no Redis needed) |
| `make dev` | Start the server with hot-reload via [air](https://github.com/air-verse/air); falls back to `make run` if air is not installed |
| `make run-all` | Start both the server and dashboard together, with a health-check wait before launching the dashboard |
| `make test-coverage` | Run tests and generate an HTML coverage report at `coverage.html` |
| `make test-integration` | Run integration tests (requires `-tags=integration`) |

## Repository layout

```text
cmd/                entrypoints for server, cli, and adapters
internal/adapter/   adapter interface and implementations
internal/api/       REST, GraphQL, MCP
internal/detect/    detector engine and built-in detectors
internal/normalize/ envelope to entity normalization
internal/store/     store interfaces and implementations
web/dashboard/      Next.js dashboard
website/            Docusaurus docs site
```

## Contribution expectations

- keep changes focused
- add tests for behavior changes
- update docs when user-facing behavior changes
- run `go test ./...` and `go build ./...`
