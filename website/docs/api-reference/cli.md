---
title: CLI
sidebar_position: 4
---

# CLI

WorkerGraph ships with a Cobra-based CLI in `cmd/cli`.

## Build it

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
go build -o bin/workergraph ./cmd/cli
```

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

### `workergraph query incidents`

```bash
./bin/workergraph query incidents --server http://localhost:8080 --status active --severity sev2
```

### `workergraph query workers`

```bash
./bin/workergraph query workers --server http://localhost:8080 --status busy --pool-id pool-1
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
WorkerGraph v1.0.0
Build: development
Go: go1.22.0
```
