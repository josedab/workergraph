---
id: contributing
title: Contributing
sidebar_position: 10
---

# Contributing

Thanks for contributing to WorkerGraph.

## Local setup

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
make build
make test
```

## Useful commands

```bash
make run
make dashboard-dev
make lint
```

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
