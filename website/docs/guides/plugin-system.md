---
title: Plugin System
sidebar_position: 6
---

# Plugin System

WorkerGraph provides an extensible plugin system that allows you to add custom adapters, detectors, notifiers, and playbook actions without modifying the core codebase.

## Architecture

The plugin system consists of three components:

1. **Plugin Registry** — manages installed plugins on the local server
2. **Marketplace** — a community registry for discovering and sharing plugins
3. **Plugin SDKs** — libraries for building plugins in Go, Node.js, Python, and Ruby

## Plugin Types

| Type | Interface | Purpose |
| --- | --- | --- |
| `adapter` | `Name()`, `Kind()`, `Poll()`, `Stream()`, `Health()` | Connect to job queue backends (e.g., custom message brokers) |
| `detector` | `Name()`, `Detect(ctx, snapshot)` | Custom anomaly detection logic |
| `notifier` | `Name()`, `Send(ctx, notification)` | Custom notification channels |
| `playbook` | `func(ctx, action) (string, error)` | Custom playbook action executors |

## Plugin Manifest

Every plugin is described by a manifest — a JSON or YAML document with the plugin's metadata and compatibility requirements.

```yaml
name: my-custom-detector
version: 1.2.0
type: detector
description: Detects unusual retry patterns using ML
author: my-team
license: MIT
repository: https://github.com/my-team/retry-detector
min_version: 1.0.0
checksum: sha256:abc123def456...
```

### Manifest Fields

| Field | Required | Description |
| --- | --- | --- |
| `name` | ✅ | Unique plugin name |
| `version` | ✅ | Semantic version (e.g., `1.2.0`) |
| `type` | ✅ | One of: `adapter`, `detector`, `notifier`, `playbook` |
| `description` | | Human-readable description |
| `author` | ✅ | Author or organization name |
| `license` | | SPDX license identifier |
| `repository` | | Git repository URL |
| `homepage` | | Project homepage URL |
| `min_version` | | Minimum compatible WorkerGraph version |
| `compatibility` | | List of compatible WorkerGraph versions |
| `checksum` | | SHA256 hash of the plugin binary for verification |

## Installing Plugins

### Via REST API

```bash
curl -X POST http://localhost:8080/v1/plugins \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "my-custom-detector",
    "version": "1.2.0",
    "type": "detector",
    "description": "Detects unusual retry patterns",
    "author": "my-team",
    "min_version": "1.0.0"
  }'
```

The server validates the manifest and registers the plugin. The request body is limited to 10 MB.

### Listing Installed Plugins

```bash
# List all plugins
curl http://localhost:8080/v1/plugins

# Filter by type
curl "http://localhost:8080/v1/plugins?type=detector"

# Search by keyword
curl "http://localhost:8080/v1/plugins?q=retry"
```

### Getting Plugin Details

```bash
curl http://localhost:8080/v1/plugins/my-custom-detector/1.2.0
```

### Removing Plugins

```bash
curl -X DELETE http://localhost:8080/v1/plugins/my-custom-detector/1.2.0
```

## Marketplace

The marketplace is a community registry where you can discover and share plugins.

### Searching the Marketplace

```bash
# Search by type
curl "http://localhost:8080/v1/marketplace/plugins?type=adapter"

# Search by keyword
curl "http://localhost:8080/v1/marketplace/plugins?q=kafka"

# Combine filters
curl "http://localhost:8080/v1/marketplace/plugins?type=detector&q=anomaly"
```

Marketplace results include a `verified` field indicating whether the plugin has been reviewed by the WorkerGraph team.

## SDK Information

The SDK info endpoint provides everything you need to start developing plugins:

```bash
curl http://localhost:8080/v1/plugins/sdk-info
```

This returns:

- **Supported plugin types** and their interfaces
- **Manifest schema** with field descriptions
- **Available SDKs** for Go, Node.js, Python, and Ruby
- **Registry URL** for publishing plugins

## Developing a Plugin

### 1. Choose a Plugin Type

Decide which interface your plugin should implement based on what it does:

- **Adapter** — polls or streams data from a job queue backend
- **Detector** — analyzes system snapshots to detect anomalies
- **Notifier** — sends notifications through a custom channel
- **Playbook action** — executes a custom action in automated playbooks

### 2. Implement the Interface

#### Go Example (Detector)

```go
package main

import (
    "context"
    "github.com/workergraph/workergraph/pkg/sdk"
)

type RetryDetector struct{}

func (d *RetryDetector) Name() string {
    return "retry-pattern-detector"
}

func (d *RetryDetector) Detect(ctx context.Context, snapshot sdk.Snapshot) ([]sdk.Finding, error) {
    var findings []sdk.Finding
    for _, q := range snapshot.Queues {
        if q.RetryRate > 0.5 {
            findings = append(findings, sdk.Finding{
                Summary:    "Abnormal retry rate detected",
                Confidence: 0.9,
            })
        }
    }
    return findings, nil
}
```

### 3. Create a Manifest

Create a `plugin.yaml` manifest file describing your plugin (see [Manifest Fields](#manifest-fields) above).

### 4. Install and Test

Install your plugin locally to test:

```bash
curl -X POST http://localhost:8080/v1/plugins \
  -H 'Content-Type: application/json' \
  -d @plugin.json
```

### 5. Publish to the Registry

Once tested, publish to the community registry at [github.com/workergraph/plugin-registry](https://github.com/workergraph/plugin-registry).

## Available SDKs

| Language | Package | Documentation |
| --- | --- | --- |
| Go | `github.com/workergraph/workergraph/pkg/sdk` | [docs.workergraph.dev/sdk/go](https://docs.workergraph.dev/sdk/go) |
| Node.js | `@workergraph/sdk` | [docs.workergraph.dev/sdk/node](https://docs.workergraph.dev/sdk/node) |
| Python | `workergraph-sdk` | [docs.workergraph.dev/sdk/python](https://docs.workergraph.dev/sdk/python) |
| Ruby | `workergraph-sdk` | [docs.workergraph.dev/sdk/ruby](https://docs.workergraph.dev/sdk/ruby) |
