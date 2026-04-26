---
title: MCP Tools
sidebar_position: 3
---

# MCP Tools

The WorkerGraph MCP server currently exposes ten tools.

## Tool list

### `snapshot`

**Description:** Return a full read-only WorkerGraph snapshot.

**Input schema:**

```json
{"type":"object","properties":{}}
```

### `list_queues`

**Description:** List queues with optional environment, status, technology, limit, and offset filters.

**Input schema:**

```json
{
  "type": "object",
  "properties": {
    "environment": {"type": "string"},
    "status": {"type": "string"},
    "technology": {"type": "string"},
    "limit": {"type": "integer"},
    "offset": {"type": "integer"}
  }
}
```

### `get_queue`

**Description:** Fetch a single queue by id.

**Input schema:**

```json
{
  "type": "object",
  "required": ["id"],
  "properties": {
    "id": {"type": "string"}
  }
}
```

### `list_workers`

**Description:** List workers with optional pool, status, region, technology, limit, and offset filters.

**Input schema:**

```json
{
  "type": "object",
  "properties": {
    "pool_id": {"type": "string"},
    "status": {"type": "string", "enum": ["idle", "busy", "draining", "offline", "unknown"]},
    "region": {"type": "string"},
    "technology": {"type": "string", "enum": ["sidekiq", "celery", "bullmq", "temporal", "sqs", "kafka", "kubernetes_job", "generic"]},
    "limit": {"type": "integer"},
    "offset": {"type": "integer"}
  }
}
```

### `list_incidents`

**Description:** List incidents with optional status, severity, queue_id, limit, and offset filters.

**Input schema:**

```json
{
  "type": "object",
  "properties": {
    "status": {"type": "string", "enum": ["active", "investigating", "mitigating", "resolved"]},
    "severity": {"type": "string", "enum": ["sev1", "sev2", "sev3", "sev4", "sev5"]},
    "queue_id": {"type": "string"},
    "limit": {"type": "integer"},
    "offset": {"type": "integer"}
  }
}
```

### `execute_remediation`

**Description:** Execute a remediation plan by ID with optional dry-run mode.

**Input schema:**

```json
{
  "type": "object",
  "required": ["plan_id"],
  "properties": {
    "plan_id": {"type": "string"},
    "dry_run": {"type": "boolean"}
  }
}
```

### `approve_plan`

**Description:** Approve a pending remediation plan for execution.

**Input schema:**

```json
{
  "type": "object",
  "required": ["plan_id"],
  "properties": {
    "plan_id": {"type": "string"},
    "approver": {"type": "string"}
  }
}
```

### `trace_transaction`

**Description:** Trace a cross-queue transaction by correlation ID, showing timeline with bottleneck highlighting and critical-path analysis.

**Input schema:**

```json
{
  "type": "object",
  "required": ["correlation_id"],
  "properties": {
    "correlation_id": {"type": "string", "description": "The correlation ID linking jobs across queues"}
  }
}
```

### `list_traces`

**Description:** List correlation IDs of cross-queue transactions.

**Input schema:**

```json
{
  "type": "object",
  "properties": {
    "limit": {"type": "integer", "description": "Maximum number of traces to return (default 50)"}
  }
}
```

### `replay_incident`

**Description:** Replay an incident's lifecycle events for time-travel debugging. Returns a timeline of all events related to the incident within the specified time window.

**Input schema:**

```json
{
  "type": "object",
  "required": ["incident_id"],
  "properties": {
    "incident_id": {"type": "string", "description": "The incident ID to replay"},
    "window_minutes": {"type": "integer", "description": "Time window in minutes to search for events (default 60)"}
  }
}
```

## Example tool call

```json
{
  "jsonrpc": "2.0",
  "id": 7,
  "method": "tools/call",
  "params": {
    "name": "list_queues",
    "arguments": {
      "environment": "prod",
      "status": "degraded",
      "limit": 5
    }
  }
}
```

## Example tool result

```json
{
  "jsonrpc": "2.0",
  "id": 7,
  "result": {
    "content": [
      {
        "type": "text",
        "text": "Listed 1 queue(s)."
      }
    ],
    "structuredContent": {
      "data": [
        {
          "id": "queue-1",
          "workspace_id": "ws-1",
          "name": "payments",
          "technology": "sidekiq",
          "environment": "prod",
          "status": "degraded",
          "risk_score": 90,
          "backlog_depth": 12000,
          "retry_rate": 0.34,
          "drain_eta_seconds": 480,
          "owner_id": "payments-team",
          "policy_ids": ["policy-1"],
          "source_metadata": {"service": "payments-worker"},
          "created_at": "2025-05-02T15:55:00Z",
          "updated_at": "2025-05-02T16:00:00Z"
        }
      ],
      "count": 1
    }
  }
}
```

## Snapshot over HTTP

The HTTP `/mcp` endpoint returns a snapshot payload, not JSON-RPC tool dispatch.

```bash
curl http://localhost:8080/mcp | jq
```
