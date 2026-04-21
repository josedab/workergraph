---
title: REST API
sidebar_position: 1
---

# REST API

WorkerGraph exposes a JSON REST API on the same HTTP server as GraphQL and `/mcp`.

## Base URL

```text
http://localhost:8080
```

## Conventions

- all successful responses are JSON
- error responses use `{code,message,details}`
- pagination uses `limit` and `offset` where supported

Error example:

```json
{
  "code": 400,
  "message": "incident_id is required",
  "details": "Bad Request"
}
```

## GET /health

Returns process-level status and adapter health.

```bash
curl http://localhost:8080/health
```

```json
{
  "status": "ok",
  "generated_at": "2025-05-02T16:00:00Z",
  "adapters": {
    "sidekiq": {
      "healthy": true,
      "message": "sidekiq demo adapter connected to localhost:6379",
      "last_check_at": "2025-05-02T16:00:00Z"
    }
  }
}
```

## GET /v1/queues

Query params:

- `environment`
- `risk_level`
- `status`
- `owner_id`
- `technology`
- `limit`
- `offset`

```bash
curl "http://localhost:8080/v1/queues?environment=prod&status=degraded&limit=10"
```

```json
{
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
  ]
}
```

## GET `/v1/queues/{queue_id}`

Use the queue id returned by the list endpoint.

```bash
curl http://localhost:8080/v1/queues/queue-1
```

```json
{
  "data": {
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
  },
  "owner": {
    "id": "payments-team",
    "workspace_id": "ws-1",
    "team_name": "Payments",
    "slack_channel": "#payments-ops",
    "service_catalog_ref": "",
    "runbook_url": ""
  },
  "policies": [
    {
      "id": "policy-1",
      "workspace_id": "ws-1",
      "action_type": "pause_queue",
      "scope": "queue",
      "approval_mode": "require_owner",
      "conditions": {},
      "max_batch_size": 0
    }
  ]
}
```

## GET `/v1/jobs/{job_id}`

```bash
curl http://localhost:8080/v1/jobs/job-1
```

```json
{
  "job": {
    "id": "job-1",
    "workspace_id": "ws-1",
    "queue_id": "queue-1",
    "job_type": "sync_payments",
    "status": "failed",
    "correlation_id": "corr-1",
    "payload_classification": "restricted",
    "created_at": "2025-05-02T15:50:00Z",
    "updated_at": "2025-05-02T16:00:00Z"
  },
  "attempts": [
    {
      "id": "attempt-1",
      "workspace_id": "ws-1",
      "job_id": "job-1",
      "worker_id": "worker-1",
      "number": 2,
      "status": "failed",
      "started_at": "2025-05-02T15:59:00Z",
      "ended_at": "2025-05-02T16:00:00Z",
      "failure_reason": "timeout",
      "dependency": "payments-db"
    }
  ],
  "queue": {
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
  },
  "owner": {
    "id": "payments-team",
    "workspace_id": "ws-1",
    "team_name": "Payments",
    "slack_channel": "#payments-ops",
    "service_catalog_ref": "",
    "runbook_url": ""
  }
}
```

## GET /v1/workers

Query params:

- `pool_id`
- `status`
- `region`
- `technology`
- `limit`
- `offset`

```bash
curl "http://localhost:8080/v1/workers?status=busy"
```

```json
{
  "data": {
    "workers": [
      {
        "id": "worker-1",
        "workspace_id": "ws-1",
        "pool_id": "pool-1",
        "technology": "sidekiq",
        "host": "worker-1.internal",
        "region": "us-east-1",
        "status": "busy",
        "occupancy": 0.82,
        "last_heartbeat_at": "2025-05-02T16:00:00Z"
      }
    ],
    "pools": [
      {
        "id": "pool-1",
        "workspace_id": "ws-1",
        "service": "pool-1",
        "technology": "sidekiq",
        "environment": "demo",
        "region": "us-east-1",
        "desired_capacity": 1,
        "actual_capacity": 1,
        "status": "healthy"
      }
    ]
  }
}
```

## GET /v1/incidents

Query params:

- `status`
- `severity`
- `queue_id`
- `limit`
- `offset`

```bash
curl "http://localhost:8080/v1/incidents?status=active&severity=sev2"
```

## GET `/v1/incidents/{incident_id}`

```bash
curl http://localhost:8080/v1/incidents/incident-1
```

Response includes `data`, optional `remediations`, and optional `audit` arrays.

## GET /v1/policies

```bash
curl http://localhost:8080/v1/policies
```

Returns:

```json
{
  "data": [
    {
      "id": "policy-1",
      "workspace_id": "ws-1",
      "action_type": "pause_queue",
      "scope": "queue",
      "approval_mode": "require_owner",
      "conditions": {},
      "max_batch_size": 1
    }
  ]
}
```

## GET /v1/adapters/health

```bash
curl http://localhost:8080/v1/adapters/health
```

## GET /metrics

Returns Prometheus-compatible metrics in text exposition format. Useful for scraping with Prometheus or compatible monitoring systems.

```bash
curl http://localhost:8080/metrics
```

```text
# HELP workergraph_queues_total Total number of tracked queues.
# TYPE workergraph_queues_total gauge
workergraph_queues_total 5
# HELP workergraph_incidents_total Total number of tracked incidents.
# TYPE workergraph_incidents_total gauge
workergraph_incidents_total 2
# HELP workergraph_workers_total Total number of tracked workers.
# TYPE workergraph_workers_total gauge
workergraph_workers_total 10
# HELP workergraph_events_dropped_total Total number of dropped events on the event bus.
# TYPE workergraph_events_dropped_total counter
workergraph_events_dropped_total 0
```

## POST /v1/graph/query

Request body maps to `domain.GraphQuery`:

- `entity`
- `filters`
- `include`
- `sort`
- `limit`

```bash
curl http://localhost:8080/v1/graph/query \
  -H 'Content-Type: application/json' \
  -d '{"entity":"queue","limit":10}'
```

Response:

```json
{
  "data": {
    "nodes": [
      {"type": "queue", "id": "queue-1", "attributes": {"name": "payments", "status": "degraded"}},
      {"type": "queue", "id": "queue-2", "attributes": {"name": "emails", "status": "healthy"}}
    ],
    "edges": []
  }
}
```

## POST /v1/remediations/plan

```bash
curl http://localhost:8080/v1/remediations/plan \
  -H 'Content-Type: application/json' \
  -d '{
    "incident_id": "incident-1",
    "requested_actions": [
      {"type": "pause_queue", "target": "queue-1", "parameters": {"reason": "containment"}}
    ]
  }'
```

Returns a `RemediationPlan` object directly.

## POST `/v1/remediations/{id}/approve`

```bash
curl -X POST http://localhost:8080/v1/remediations/plan_123/approve
```

Returns the updated `RemediationPlan` with `status: "approved"`.

## GET `/v1/queues/{queue_id}/metrics`

Returns time-series metrics for a specific queue.

```bash
curl http://localhost:8080/v1/queues/queue-1/metrics
```

## GET `/v1/queues/{queue_id}/forecast`

Returns predicted queue drain time and backlog forecasts.

```bash
curl http://localhost:8080/v1/queues/queue-1/forecast
```

---

## SLO Management

### GET /v1/slos

List all configured SLOs.

```bash
curl http://localhost:8080/v1/slos
```

### POST /v1/slos

Create a new SLO.

```bash
curl -X POST http://localhost:8080/v1/slos \
  -H 'Content-Type: application/json' \
  -d '{"name":"payments-latency","target":0.999,"queue_id":"queue-1"}'
```

### GET `/v1/slos/{slo_id}`

Fetch a single SLO by ID.

```bash
curl http://localhost:8080/v1/slos/slo-1
```

### DELETE `/v1/slos/{slo_id}`

Delete an SLO by ID.

```bash
curl -X DELETE http://localhost:8080/v1/slos/slo-1
```

---

## FinOps / Cost

### GET /v1/cost/queues

Returns cost attribution data per queue.

```bash
curl http://localhost:8080/v1/cost/queues
```

### GET /v1/cost/owners

Returns cost attribution data grouped by owner.

```bash
curl http://localhost:8080/v1/cost/owners
```

### GET /v1/cost/anomalies

Returns detected cost anomalies.

```bash
curl http://localhost:8080/v1/cost/anomalies
```

---

## Federation

### GET /v1/federation/clusters

List all registered federation clusters.

```bash
curl http://localhost:8080/v1/federation/clusters
```

### POST /v1/federation/clusters

Register a new federation cluster.

```bash
curl -X POST http://localhost:8080/v1/federation/clusters \
  -H 'Content-Type: application/json' \
  -d '{"name":"us-east-1","endpoint":"https://wg-east.example.com"}'
```

### POST /v1/federation/snapshots

Push a snapshot from a remote cluster.

```bash
curl -X POST http://localhost:8080/v1/federation/snapshots \
  -H 'Content-Type: application/json' \
  -d '{"cluster_id":"us-east-1","snapshot":{...}}'
```

### POST /v1/federation/heartbeat

Send a heartbeat from a federated cluster.

```bash
curl -X POST http://localhost:8080/v1/federation/heartbeat \
  -H 'Content-Type: application/json' \
  -d '{"cluster_id":"us-east-1"}'
```

### GET /v1/federation/health

Returns aggregated health across all federated clusters.

```bash
curl http://localhost:8080/v1/federation/health
```

### GET /v1/federation/incidents

Returns incidents aggregated across all federated clusters.

```bash
curl http://localhost:8080/v1/federation/incidents
```

---

## Incidents (extended)

### GET `/v1/incidents/{incident_id}/root-cause`

Returns root cause analysis for an incident.

```bash
curl http://localhost:8080/v1/incidents/incident-1/root-cause
```

### GET /v1/incidents/clusters

Returns clusters of correlated incidents.

```bash
curl http://localhost:8080/v1/incidents/clusters
```

### POST `/v1/incidents/{incident_id}/action`

Execute an action on an incident (e.g. acknowledge, escalate, resolve).

```bash
curl -X POST http://localhost:8080/v1/incidents/incident-1/action \
  -H 'Content-Type: application/json' \
  -d '{"action":"acknowledge"}'
```

### GET `/v1/incidents/{incident_id}/correlations`

Returns correlated incidents and deployment events for an incident.

```bash
curl http://localhost:8080/v1/incidents/incident-1/correlations
```

---

## Deployments

### POST /v1/deployments

Record a deployment event for incident correlation.

```bash
curl -X POST http://localhost:8080/v1/deployments \
  -H 'Content-Type: application/json' \
  -d '{"service":"payments-worker","version":"v1.2.3","environment":"prod"}'
```

### GET /v1/deployments

List recorded deployment events.

```bash
curl http://localhost:8080/v1/deployments
```

---

## Workspaces

### POST /v1/workspaces

Create a new workspace.

```bash
curl -X POST http://localhost:8080/v1/workspaces \
  -H 'Content-Type: application/json' \
  -d '{"name":"production","slug":"prod"}'
```

### GET /v1/workspaces

List all workspaces.

```bash
curl http://localhost:8080/v1/workspaces
```

### POST `/v1/workspaces/{workspace_id}/invitations`

Invite a user to a workspace.

```bash
curl -X POST http://localhost:8080/v1/workspaces/ws-1/invitations \
  -H 'Content-Type: application/json' \
  -d '{"email":"user@example.com","role":"viewer"}'
```

---

## Playbooks

### POST /v1/playbooks/validate

Validate a playbook definition without executing it.

```bash
curl -X POST http://localhost:8080/v1/playbooks/validate \
  -H 'Content-Type: application/json' \
  -d '{"name":"restart-workers","steps":[{"action":"scale_pool","target":"pool-1"}]}'
```

### GET /v1/playbooks/executions

List playbook executions.

```bash
curl http://localhost:8080/v1/playbooks/executions
```

---

## API Keys

### POST /v1/api-keys

Create a new API key. Requires authentication and `admin` role when RBAC is enabled.

```bash
curl -X POST http://localhost:8080/v1/api-keys \
  -H 'Content-Type: application/json' \
  -d '{"name":"ci-bot","role":"viewer"}'
```

### GET /v1/api-keys

List all API keys (key values are masked).

```bash
curl http://localhost:8080/v1/api-keys
```

### DELETE `/v1/api-keys/{key_id}`

Revoke an API key by ID.

```bash
curl -X DELETE http://localhost:8080/v1/api-keys/key-1
```

---

## SSE Streaming

### GET /v1/stream

Server-Sent Events stream for real-time incident and queue updates. Connects to the internal event bus and pushes events as they occur.

```bash
curl -N http://localhost:8080/v1/stream
```

Events are delivered in SSE format:

```text
event: incident
data: {"id":"inc-1","type":"backlog_growth","severity":"sev2"}

event: queue
data: {"id":"queue-1","status":"degraded","backlog_depth":15000}
```

---

## Natural Language Query (NLQ)

### POST /v1/query

Execute a natural language query against the operational graph.

```bash
curl -X POST http://localhost:8080/v1/query \
  -H 'Content-Type: application/json' \
  -d '{"query":"show me all degraded queues in production"}'
```

### GET /v1/query/suggestions

Returns suggested queries based on current system state.

```bash
curl http://localhost:8080/v1/query/suggestions
```

---

## Snapshots

### GET /v1/snapshot

Returns a point-in-time snapshot of the entire operational graph.

```bash
curl http://localhost:8080/v1/snapshot
```

### GET /v1/snapshot/diff

Returns a diff between the current state and a previous snapshot.

Query params:

- `since` — RFC 3339 timestamp for the baseline snapshot

```bash
curl "http://localhost:8080/v1/snapshot/diff?since=2025-05-02T15:00:00Z"
```

---

## POST /v1/adapters/register

```bash
curl -X POST http://localhost:8080/v1/adapters/register
```

Current response:

```json
{
  "status": "pending",
  "message": "runtime adapter registration is not implemented yet"
}
```
