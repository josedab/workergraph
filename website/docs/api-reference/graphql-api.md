---
title: GraphQL API
sidebar_position: 2
---

# GraphQL API

WorkerGraph exposes GraphQL at `/graphql` with GraphiQL enabled.

## Endpoint

```text
http://localhost:8080/graphql
```

## Available root queries

| Query | Arguments | Description |
|-------|-----------|-------------|
| `queues` | `environment`, `status`, `riskLevel` | List queues. `riskLevel` filters by risk tier: `"low"`, `"medium"`, `"high"`, `"critical"` |
| `queue` | `id` | Fetch a single queue by ID |
| `jobs` | `queueID`, `status` | List jobs, optionally filtered by queue and status |
| `job` | `id` | Fetch a single job by ID |
| `workers` | `poolID`, `status` | List workers, optionally filtered by pool and status |
| `incidents` | `status`, `severity` | List incidents, optionally filtered by status and severity |
| `policies` | — | List all configured policies |

## Queue query

```graphql
query {
  queues(environment: "prod", status: "healthy", riskLevel: "high") {
    id
    name
    technology
    status
    riskScore
    backlogDepth
    retryRate
    drainETASeconds
    ownerID
  }
}
```

Example response:

```json
{
  "data": {
    "queues": [
      {
        "id": "queue-1",
        "name": "payments",
        "technology": "sidekiq",
        "status": "healthy",
        "riskScore": 85,
        "backlogDepth": 1200,
        "retryRate": 0.05,
        "drainETASeconds": 120,
        "ownerID": "payments-team"
      }
    ]
  }
}
```

## Queue detail with nested owner and workers

```graphql
query {
  queue(id: "queue-1") {
    id
    ownerID
    owner {
      id
      teamName
      slackChannel
    }
    workers {
      id
      poolID
      technology
      status
      occupancy
    }
  }
}
```

Example response:

```json
{
  "data": {
    "queue": {
      "id": "queue-1",
      "ownerID": "payments-team",
      "owner": {
        "id": "payments-team",
        "teamName": "Payments",
        "slackChannel": "#payments-ops"
      },
      "workers": [
        {
          "id": "worker-1",
          "poolID": "pool-1",
          "technology": "sidekiq",
          "status": "busy",
          "occupancy": 0.82
        }
      ]
    }
  }
}
```

## Job query with attempts

```graphql
query {
  job(id: "job-1") {
    id
    queueID
    status
    correlationID
    payloadClassification
    attempts {
      id
      jobID
      workerID
      number
      status
      failureReason
    }
  }
}
```

Example response:

```json
{
  "data": {
    "job": {
      "id": "job-1",
      "queueID": "queue-1",
      "status": "failed",
      "correlationID": "corr-1",
      "payloadClassification": "restricted",
      "attempts": [
        {
          "id": "attempt-1",
          "jobID": "job-1",
          "workerID": "worker-1",
          "number": 2,
          "status": "failed",
          "failureReason": "timeout"
        }
      ]
    }
  }
}
```

## Incident and policy query

```graphql
query {
  incidents(status: "active", severity: "sev2") {
    id
    type
    severity
    status
    queueIDs
    firstSeenAt
  }
  policies {
    id
    actionType
    scope
    approvalMode
  }
}
```

Example response:

```json
{
  "data": {
    "incidents": [
      {
        "id": "inc_backlog_growth_1705312200",
        "type": "backlog_growth",
        "severity": "sev2",
        "status": "active",
        "queueIDs": ["queue-payments"],
        "firstSeenAt": "2025-05-02T15:55:00Z"
      }
    ],
    "policies": [
      {
        "id": "policy-1",
        "actionType": "pause_queue",
        "scope": "queue",
        "approvalMode": "require_owner"
      }
    ]
  }
}
```

## Example HTTP request

```bash
curl http://localhost:8080/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ workers(status:\"busy\") { id poolID status occupancy } }"}'
```

## Example response

```json
{
  "data": {
    "workers": [
      {
        "id": "worker-1",
        "poolID": "pool-1",
        "status": "busy",
        "occupancy": 0.82
      }
    ]
  }
}
```

## Operational limits

The GraphQL endpoint enforces the following limits to prevent resource exhaustion:

| Limit | Value | Description |
| --- | --- | --- |
| Max query depth | 10 | Maximum nesting depth of selection sets. Queries exceeding this return a `400` error. |
| Default list limit | 500 | Maximum items returned by any list resolver (`queues`, `jobs`, `workers`, `incidents`, `policies`). |
| Request body size | 1 MB | Maximum request body size. Requests exceeding this return a `413` error. |

## Type reference

### Owner

| Field | Type | Description |
| --- | --- | --- |
| `id` | String | Unique owner identifier |
| `teamName` | String | Name of the owning team |
| `slackChannel` | String | Slack channel for notifications |

### Worker

| Field | Type | Description |
| --- | --- | --- |
| `id` | String | Unique worker identifier |
| `poolID` | String | ID of the worker pool this worker belongs to |
| `technology` | String | Worker technology (sidekiq, celery, bullmq) |
| `host` | String | Hostname where the worker runs |
| `region` | String | Deployment region of the worker |
| `status` | String | Current status (idle, busy, offline) |
| `occupancy` | Float | Current occupancy ratio (0.0–1.0) |

### Attempt

| Field | Type | Description |
| --- | --- | --- |
| `id` | String | Unique attempt identifier |
| `jobID` | String | ID of the parent job |
| `workerID` | String | ID of the worker that executed this attempt |
| `number` | Int | Attempt number (1-based) |
| `status` | String | Attempt status (running, completed, failed) |
| `failureReason` | String | Reason for failure, if applicable |

### Queue

| Field | Type | Description |
| --- | --- | --- |
| `id` | String | Unique queue identifier |
| `name` | String | Human-readable queue name |
| `technology` | String | Worker technology (sidekiq, celery, bullmq) |
| `environment` | String | Deployment environment (e.g. prod, staging) |
| `status` | String | Current queue status (healthy, degraded, stalled) |
| `riskScore` | Int | Computed risk score (0–100) |
| `backlogDepth` | Int | Number of jobs waiting to be processed |
| `retryRate` | Float | Ratio of retried jobs (0.0–1.0) |
| `drainETASeconds` | Int | Estimated seconds to drain the backlog |
| `ownerID` | String | ID of the owning team |
| `owner` | Owner | Resolved owner for this queue |
| `workers` | [Worker] | Workers processing this queue |

### Job

| Field | Type | Description |
| --- | --- | --- |
| `id` | String | Unique job identifier |
| `queueID` | String | ID of the queue this job belongs to |
| `jobType` | String | Application-defined job type |
| `status` | String | Current job status (pending, running, completed, failed) |
| `correlationID` | String | Correlation ID for tracing across systems |
| `payloadClassification` | String | Classification of the job payload |
| `attempts` | [Attempt] | Execution attempts for this job |

### Incident

| Field | Type | Description |
| --- | --- | --- |
| `id` | String | Unique incident identifier |
| `type` | String | Incident type (e.g. backlog_growth, retry_storm) |
| `severity` | String | Severity level (sev1–sev5) |
| `status` | String | Current status (active, resolved) |
| `queueIDs` | [String] | IDs of affected queues |
| `firstSeenAt` | String | Timestamp when the incident was first detected (RFC 3339) |

### Policy

| Field | Type | Description |
| --- | --- | --- |
| `id` | String | Unique policy identifier |
| `actionType` | String | Type of action this policy controls |
| `scope` | String | Scope of the policy (e.g. queue, global) |
| `approvalMode` | String | Approval mode (auto, manual, approval_required) |

## Field naming

The GraphQL API uses camelCase field names, even though the REST API uses snake_case JSON keys.

Examples:

- REST `risk_score` -> GraphQL `riskScore`
- REST `queue_id` -> GraphQL `queueID`
- REST `first_seen_at` -> GraphQL `firstSeenAt`

---

## Subscriptions (SSE)

WorkerGraph supports GraphQL subscriptions over Server-Sent Events (SSE). The subscription endpoint is at `/graphql/stream`.

### Endpoint

```text
POST http://localhost:8080/graphql/stream
Content-Type: application/json
```

### Available subscriptions

| Subscription | Entity Type | Description |
| --- | --- | --- |
| `queueStatusChanged` | queue | Fires when a queue status changes |
| `newIncident` | incident | Fires when a new incident is detected |
| `workerPoolScaled` | worker | Fires when a worker pool scales |

If no specific subscription is requested, all events are streamed.

### Example: Subscribe to queue status changes

```bash
curl -N -X POST http://localhost:8080/graphql/stream \
  -H 'Content-Type: application/json' \
  -d '{"query":"subscription { queueStatusChanged { queueId status eventType occurredAt metadata } }"}'
```

Response (SSE stream):

```text
event: next
data: {"data":{"queueStatusChanged":{"queueId":"queue-1","status":"degraded","eventType":"queue.status_changed","occurredAt":"2025-05-02T16:00:00Z","metadata":{}}}}

: heartbeat
```

### Example: Subscribe to new incidents

```bash
curl -N -X POST http://localhost:8080/graphql/stream \
  -H 'Content-Type: application/json' \
  -d '{"query":"subscription { newIncident { incidentId eventType occurredAt metadata } }"}'
```

### Example: Subscribe to all events

```bash
curl -N -X POST http://localhost:8080/graphql/stream \
  -H 'Content-Type: application/json' \
  -d '{"query":""}'
```

Response includes generic events:

```text
event: next
data: {"data":{"event":{"entityType":"queue","entityId":"queue-1","eventType":"queue.updated","occurredAt":"2025-05-02T16:00:00Z","metadata":{}}}}
```

### Connection behavior

- **Heartbeat**: A `: heartbeat` comment is sent every 15 seconds to keep the connection alive.
- **Content-Type**: Responses use `text/event-stream`.
- **Caching**: `Cache-Control: no-cache` is set to prevent buffering.
- **Termination**: The stream ends when the client disconnects or the server shuts down.
