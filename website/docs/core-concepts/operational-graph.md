---
title: Operational Graph
sidebar_position: 1
---

# Operational Graph

The WorkerGraph data model is graph-shaped on purpose.

Operational questions about worker systems are almost always relationship questions:

- Which queue does this failed job belong to?
- Which worker handled the last attempt?
- Which pool is saturated?
- Which owner should approve a remediation?
- Which incident is linked to the affected queue?

## Entity model

```mermaid
graph TD
  Q[Queue] --> J[Job]
  J --> A[Attempt]
  A --> W[Worker]
  W --> WP[WorkerPool]
  Q --> O[Owner]
  Q --> I[Incident]
  I --> RP[RemediationPlan]
  RP --> P[Policy]
  J --> D[Dependency]
```

## Core entities and fields

### Queue

Represents a logical work stream.

| Field | Type |
| --- | --- |
| `id` | string |
| `workspace_id` | string |
| `name` | string |
| `technology` | string |
| `environment` | string |
| `status` | `healthy|degraded|stalled|unknown` |
| `risk_score` | number |
| `backlog_depth` | integer |
| `retry_rate` | number |
| `drain_eta_seconds` | integer |
| `owner_id` | string |
| `policy_ids` | string[] |
| `source_metadata` | object |
| `created_at` / `updated_at` | RFC3339 timestamp |

### Job

Represents a unit of work in a queue.

| Field | Type |
| --- | --- |
| `id` | string |
| `workspace_id` | string |
| `queue_id` | string |
| `job_type` | string |
| `status` | normalized lifecycle state |
| `correlation_id` | string |
| `payload_classification` | string |
| `created_at` / `updated_at` | RFC3339 timestamp |

### Attempt

Represents one execution attempt of a job.

| Field | Type |
| --- | --- |
| `id` | string |
| `workspace_id` | string |
| `job_id` | string |
| `worker_id` | string |
| `number` | integer |
| `status` | `running|succeeded|failed|retrying` |
| `started_at` / `ended_at` | RFC3339 timestamp |
| `failure_reason` | string |
| `dependency` | string |

### Worker

Represents a process or runtime instance that executes attempts.

| Field | Type |
| --- | --- |
| `id` | string |
| `workspace_id` | string |
| `pool_id` | string |
| `technology` | string |
| `host` | string |
| `region` | string |
| `status` | `idle|busy|draining|offline|unknown` |
| `occupancy` | number |
| `last_heartbeat_at` | RFC3339 timestamp |

### WorkerPool

Represents a group of workers.

| Field | Type |
| --- | --- |
| `id` | string |
| `workspace_id` | string |
| `service` | string |
| `technology` | string |
| `environment` | string |
| `region` | string |
| `desired_capacity` | integer |
| `actual_capacity` | integer |
| `status` | `healthy|degraded|scaling|offline` |

### Dependency

Represents an upstream or downstream dependency referenced by job execution.

### Incident

Represents a detected operational risk.

| Field | Type |
| --- | --- |
| `id` | string |
| `workspace_id` | string |
| `inc_type` | incident type |
| `severity` | `sev1` to `sev5` |
| `status` | `active|investigating|mitigating|resolved` |
| `queue_ids` | string[] |
| `first_seen_at` / `resolved_at` | RFC3339 timestamp |
| `findings` | finding[] |

### Policy

Represents a remediation guardrail.

### RemediationPlan

Represents a proposed action plan linked to an incident.

### Deployment, Owner, AuditEntry

These entities add release context, ownership routing, and a traceable audit trail.

## Lifecycle state normalization

Jobs normalize into these lifecycle states:

- `pending`
- `scheduled`
- `running`
- `blocked`
- `retrying`
- `succeeded`
- `failed`
- `dead_lettered`
- `cancelled`
- `unknown_source_state`

```mermaid
stateDiagram-v2
  [*] --> pending
  pending --> scheduled
  scheduled --> running
  running --> succeeded
  running --> failed
  failed --> retrying
  retrying --> running
  failed --> dead_lettered
  running --> cancelled
  pending --> blocked
```

## What the graph query API returns

The in-memory graph store returns graph nodes and edges.

Example request:

```bash
curl http://localhost:8080/v1/graph/query \
  -H 'Content-Type: application/json' \
  -d '{"entity":"queue"}'
```

Example response shape:

```json
{
  "data": {
    "nodes": [
      {
        "type": "queue",
        "id": "demo:default:default",
        "attributes": {
          "name": "default",
          "status": "degraded"
        }
      }
    ],
    "edges": []
  }
}
```

## Why this model matters

A graph lets WorkerGraph answer operational questions without teaching every tool every vendor-specific concept. The APIs stay stable while adapters evolve independently.
