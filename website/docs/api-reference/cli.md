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

### `workergraph remediation status`

```bash
./bin/workergraph remediation status --server http://localhost:8080
```

Calls `GET /v1/remediations/loop/status`: reports whether the
[autonomous resolution loop](../guides/autonomous-remediation.md) is
enabled and, if so, the incidents it is currently tracking plus its
progressive trust statistics.

### `workergraph remediation approvals list`

```bash
./bin/workergraph remediation approvals list --server http://localhost:8080
```

Calls `GET /v1/remediations/loop/approvals`: lists remediation plans
currently awaiting human approval before the resolution loop will execute
them.

### `workergraph remediation approvals approve`

```bash
./bin/workergraph remediation approvals approve plan-incident-1-169... \
  --server http://localhost:8080 --approver you@example.com
```

Calls `POST /v1/remediations/loop/approvals/{plan_id}/approve`. Approving a
plan lets the loop execute it on its next poll; it does not execute
anything synchronously.

### `workergraph mcp`

```bash
./bin/workergraph mcp
```

Starts the MCP server in stdio mode.

### `workergraph plugin search`

Search the plugin marketplace for available plugins.

```bash
./bin/workergraph plugin search anomaly
```

Flags:

- `--type` filter by plugin type (`adapter`, `detector`, `notifier`, `playbook`)

Example output:

```text
  anomaly-detector-pro@2.1.0 ✓ — Advanced anomaly detection with ML (detector)
```

### `workergraph plugin list`

List all locally installed plugins.

```bash
./bin/workergraph plugin list
```

Example output:

```text
  kafka-adapter@1.0.0 — Kafka consumer group adapter (adapter)
```

### `workergraph plugin install`

Install a plugin from the marketplace.

```bash
./bin/workergraph plugin install custom-detector@1.0.0
```

The version is optional — omitting it installs `latest`:

```bash
./bin/workergraph plugin install custom-detector
```

### `workergraph apply`

Apply policy resources from a YAML file or directory (GitOps workflow).

```bash
./bin/workergraph apply -f policies/
```

Flags:

- `-f`, `--file` path to a policy YAML file or directory (required)
- `--dry-run` preview changes without applying

Dry-run output shows planned changes:

```text
DRY RUN — no changes applied
  + slo/payments-latency (new)
  ~ policy/retry-limit field=max_retries: 3 → 5
```

### `workergraph drift check`

Check for configuration drift between the live system and a baseline file.

```bash
./bin/workergraph drift check --baseline baseline.json
```

Flags:

- `--server` WorkerGraph server URL (default `http://localhost:8080`)
- `--baseline` path to baseline configuration JSON file (required)

Example output:

```text
⚠ 2 drift(s) detected:
  [high] payments — worker_count: expected=10 actual=3
  [medium] emails — poll_interval: expected=10s actual=30s
```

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
