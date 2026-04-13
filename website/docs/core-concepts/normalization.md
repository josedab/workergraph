---
title: Normalization
sidebar_position: 3
---

# Normalization

Normalization is how WorkerGraph turns source-specific events into one shared operational model.

## The envelope

Every adapter emits `domain.Envelope` values.

```go
package domain

type Envelope struct {
    EventID        string                 `json:"event_id"`
    WorkspaceID    string                 `json:"workspace_id"`
    Source         SourceInfo             `json:"source"`
    EntityType     string                 `json:"entity_type"`
    EntityID       string                 `json:"entity_id"`
    EventType      string                 `json:"event_type"`
    OccurredAt     time.Time              `json:"occurred_at"`
    Normalized     NormalizedData         `json:"normalized"`
    SourceMetadata map[string]interface{} `json:"source_metadata"`
}
```

## Example envelope

```json
{
  "event_id": "sidekiq-job-42",
  "workspace_id": "demo-sidekiq",
  "source": {
    "technology": "sidekiq",
    "adapter_version": "demo",
    "cluster": "local"
  },
  "entity_type": "job",
  "entity_id": "demo-sidekiq:default:job-42",
  "event_type": "job.enqueued",
  "occurred_at": "2025-05-02T16:00:00Z",
  "normalized": {
    "queue_id": "demo-sidekiq:default:default",
    "job_id": "demo-sidekiq:default:job-42",
    "worker_id": "",
    "status": "pending",
    "failure_reason": ""
  },
  "source_metadata": {
    "job_type": "HardJob",
    "correlation_id": "sidekiq-42",
    "payload_classification": "internal"
  }
}
```

## Normalized fields

The `normalized` block carries the cross-system fields WorkerGraph cares about most:

| Field | Meaning |
| --- | --- |
| `queue_id` | canonical queue identity |
| `job_id` | canonical job identity |
| `worker_id` | canonical worker identity |
| `status` | normalized status |
| `failure_reason` | normalized failure explanation |

## How the normalizer behaves

The normalizer dispatches by `entity_type`:

- `queue` -> upserts `Queue`
- `job` -> upserts `Job`
- `attempt` -> upserts `Attempt`
- `worker` -> upserts `Worker`

It then merges metadata into the stored entities.

```mermaid
flowchart TD
  A[Envelope] --> B{entity_type}
  B -->|queue| C[processQueue]
  B -->|job| D[processJob]
  B -->|attempt| E[processAttempt]
  B -->|worker| F[processWorker]
  C --> G[Queue store]
  D --> H[Job store]
  E --> I[Attempt store]
  F --> J[Worker store]
```

## Status mapping

WorkerGraph keeps queue, job, attempt, and worker status separate.

### Queue status

Valid normalized queue states:

- `healthy`
- `degraded`
- `stalled`
- `unknown`

### Job status

Valid normalized job states:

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

### Attempt status

- `running`
- `succeeded`
- `failed`
- `retrying`

### Worker status

- `idle`
- `busy`
- `draining`
- `offline`
- `unknown`

## Event-type inference

If an adapter leaves status blank, the normalizer infers it from `event_type`.

Examples:

- `job.failed` -> `failed`
- `job.completed` -> `succeeded`
- `attempt.retry` -> `retrying`
- `attempt.started` -> `running`

## Source metadata that the normalizer understands

The current implementation reads common keys such as:

- queue metadata: `name`, `environment`, `risk_score`, `backlog_depth`, `retry_rate`, `drain_eta_seconds`, `owner_id`, `policy_ids`
- job metadata: `job_type`, `correlation_id`, `payload_classification`
- attempt metadata: `number`, `started_at`, `failure_reason`, `dependency`
- worker metadata: `pool_id`, `host`, `region`, `occupancy`

## Why the envelope matters

The envelope separates ingest concerns from storage concerns. Adapters can evolve independently as long as they keep producing valid envelopes.
