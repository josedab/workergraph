---
title: CLI
sidebar_position: 4
---

# CLI

WorkerGraph ships with a Cobra-based CLI in `cmd/cli`.

## Build it

```bash
cd workergraph
go build -o bin/workergraph ./cmd/cli
```

## Global flags

| Flag | Default | Description |
| --- | --- | --- |
| `--debug` | `false` | Enable debug logging for verbose output |

## Commands

### `workergraph serve`

Start the WorkerGraph server.

```bash
./bin/workergraph serve --config workergraph.yaml
```

Flags:

- `--config` path to config file, default `workergraph.yaml`
- `--addr` override HTTP listen address

### `workergraph query queues`

```bash
./bin/workergraph query queues --server http://localhost:8080 --environment prod --status degraded --risk-level high
```

Flags:

- `--server`
- `--environment`
- `--status`
- `--risk-level`
- `--format` output format: `text` (default) or `json`

### `workergraph query incidents`

```bash
./bin/workergraph query incidents --server http://localhost:8080 --status active --severity sev2
```

Flags:

- `--server`
- `--status`
- `--severity`
- `--format` output format: `text` (default) or `json`

### `workergraph query workers`

```bash
./bin/workergraph query workers --server http://localhost:8080 --status busy --pool-id pool-1
```

Flags:

- `--server`
- `--status`
- `--pool-id`
- `--format` output format: `text` (default) or `json`

Use `--format json` for scripting and CI integration:

```bash
./bin/workergraph query queues --server http://localhost:8080 --format json | jq '.[] | .id'
```

### `workergraph adapter list`

```bash
./bin/workergraph adapter list --server http://localhost:8080
```

This calls `/v1/adapters/health` and prints formatted JSON.

### `workergraph mcp`

```bash
./bin/workergraph mcp
```

Starts the MCP server in stdio mode.

### `workergraph version`

```bash
./bin/workergraph version
```

Example output:

```text
WorkerGraph v0.1.0
Build: development
Go: go1.22.0
```
