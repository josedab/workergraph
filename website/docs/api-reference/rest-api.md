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

```json
{
  "data": [
    {
      "id": "inc_backlog_growth_1705312200",
      "workspace_id": "ws-1",
      "type": "backlog_growth",
      "severity": "sev2",
      "status": "active",
      "queue_ids": ["queue-payments"],
      "findings": [
        {
          "summary": "Queue payments backlog depth is 50000 with risk score 92",
          "confidence": 0.92,
          "evidence_refs": ["queue:queue-payments", "metric:backlog_depth:50000"]
        }
      ],
      "first_seen_at": "2025-05-02T15:55:00Z",
      "last_seen_at": "2025-05-02T16:00:00Z"
    }
  ]
}
```

## GET `/v1/incidents/{incident_id}`

```bash
curl http://localhost:8080/v1/incidents/incident-1
```

```json
{
  "data": {
    "id": "inc_backlog_growth_1705312200",
    "workspace_id": "ws-1",
    "type": "backlog_growth",
    "severity": "sev2",
    "status": "active",
    "queue_ids": ["queue-payments"],
    "findings": [
      {
        "summary": "Queue payments backlog depth is 50000 with risk score 92",
        "confidence": 0.92,
        "evidence_refs": ["queue:queue-payments"]
      }
    ],
    "first_seen_at": "2025-05-02T15:55:00Z",
    "last_seen_at": "2025-05-02T16:00:00Z"
  },
  "remediations": [],
  "audit": []
}
```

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

```json
{
  "adapters": {
    "sidekiq": {
      "healthy": true,
      "message": "sidekiq demo adapter connected to localhost:6379",
      "last_check_at": "2025-05-02T16:00:00Z"
    },
    "celery": {
      "healthy": true,
      "message": "celery adapter connected",
      "last_check_at": "2025-05-02T16:00:00Z"
    }
  }
}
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

```json
{
  "id": "plan_1705312200",
  "incident_id": "incident-1",
  "status": "pending_approval",
  "actions": [
    {
      "type": "pause_queue",
      "target": "queue-1",
      "parameters": {"reason": "containment"},
      "status": "pending"
    }
  ],
  "created_at": "2025-05-02T16:00:00Z"
}
```

## POST `/v1/remediations/{id}/approve`

```bash
curl -X POST http://localhost:8080/v1/remediations/plan_123/approve
```

Returns the updated `RemediationPlan` with `status: "approved"`.

```json
{
  "id": "plan_123",
  "incident_id": "incident-1",
  "status": "approved",
  "actions": [
    {
      "type": "pause_queue",
      "target": "queue-1",
      "parameters": {"reason": "containment"},
      "status": "approved"
    }
  ],
  "approved_at": "2025-05-02T16:01:00Z"
}
```

## GET `/v1/remediations/loop/status`

Reports whether the [autonomous resolution loop](../guides/autonomous-remediation.md)
is enabled and, if so, a snapshot of the incidents it is tracking plus its
progressive trust statistics.

```bash
curl http://localhost:8080/v1/remediations/loop/status
```

```json
{
  "enabled": true,
  "active_incidents": {
    "incident-1": {
      "incident_id": "incident-1",
      "phase": "verifying",
      "playbook_name": "backlog-fix",
      "plan_id": "plan-incident-1-1690000000000",
      "retries": 0
    }
  },
  "trust_stats": {"backlog_growth": 2},
  "pending_approvals": 0
}
```

## GET `/v1/remediations/loop/approvals`

Lists remediation plans awaiting human approval before the resolution loop
will execute them (incidents above `auto_approve_max_severity`).

```bash
curl http://localhost:8080/v1/remediations/loop/approvals
```

## POST `/v1/remediations/loop/approvals/{plan_id}/approve`

Approves a pending plan so the loop executes it on its next poll.

```bash
curl -X POST http://localhost:8080/v1/remediations/loop/approvals/plan-incident-1-1690000000000/approve \
  -H 'Content-Type: application/json' \
  -d '{"approver": "you@example.com"}'
```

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

```json
{
  "data": [
    {
      "id": "slo-1",
      "name": "payments-latency",
      "target": 0.999,
      "queue_id": "queue-1",
      "current": 0.995,
      "status": "at_risk",
      "created_at": "2025-05-02T15:00:00Z"
    }
  ]
}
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

```json
{
  "data": [
    {
      "queue_id": "queue-1",
      "queue_name": "payments",
      "cost_per_hour": 2.45,
      "cost_per_job": 0.0012,
      "total_cost_24h": 58.80,
      "efficiency_score": 0.78
    }
  ]
}
```

### GET /v1/cost/owners

Returns cost attribution data grouped by owner.

```bash
curl http://localhost:8080/v1/cost/owners
```

```json
{
  "data": [
    {
      "owner_id": "payments-team",
      "team_name": "Payments",
      "total_cost_24h": 142.50,
      "queue_count": 3,
      "worker_count": 12
    }
  ]
}
```

### GET /v1/cost/anomalies

Returns detected cost anomalies.

```bash
curl http://localhost:8080/v1/cost/anomalies
```

```json
{
  "data": [
    {
      "queue_id": "queue-1",
      "anomaly_type": "cost_spike",
      "expected_cost": 2.00,
      "actual_cost": 8.50,
      "deviation": 3.25,
      "detected_at": "2025-05-02T16:00:00Z"
    }
  ]
}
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

Returns clusters of correlated incidents, grouping incidents that share common root causes or temporal patterns.

```bash
curl http://localhost:8080/v1/incidents/clusters
```

```json
{
  "clusters": [
    {
      "id": "cluster-1",
      "incidents": ["inc-1", "inc-3", "inc-7"],
      "correlation_type": "temporal",
      "confidence": 0.89,
      "summary": "Payment queue cascade affecting 3 services"
    }
  ]
}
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

### POST /v1/playbooks

Register a new playbook from a YAML definition.

```bash
curl -X POST http://localhost:8080/v1/playbooks \
  -H 'Content-Type: application/yaml' \
  -d 'name: restart-workers
trigger:
  incident_type: stalled_queue
  min_severity: sev2
actions:
  - type: restart_workers
    target: pool-1'
```

Returns the registered playbook:

```json
{
  "data": {
    "name": "restart-workers",
    "description": "",
    "version": "",
    "workspace_id": "ws-1",
    "trigger": {
      "incident_type": "stalled_queue",
      "min_severity": "sev2"
    },
    "conditions": [],
    "actions": [
      {"type": "restart_workers", "target": "pool-1"}
    ]
  }
}
```

### GET /v1/playbooks

List all registered playbooks. Results are scoped to the caller's workspace.

```bash
curl http://localhost:8080/v1/playbooks
```

```json
{
  "data": [
    {
      "name": "restart-workers",
      "description": "Restart stalled workers",
      "version": "1.0",
      "trigger": {
        "incident_type": "stalled_queue",
        "min_severity": "sev2"
      },
      "conditions": [],
      "actions": [
        {"type": "restart_workers", "target": "pool-1"}
      ]
    }
  ]
}
```

### POST /v1/playbooks/validate

Validate a playbook definition without executing it.

```bash
curl -X POST http://localhost:8080/v1/playbooks/validate \
  -H 'Content-Type: application/json' \
  -d '{"name":"restart-workers","steps":[{"action":"scale_pool","target":"pool-1"}]}'
```

### GET /v1/playbooks/executions

List playbook executions. Results are scoped to the caller's workspace.

```bash
curl http://localhost:8080/v1/playbooks/executions
```

```json
{
  "data": [
    {
      "id": "exec-1",
      "playbook_name": "restart-workers",
      "incident_id": "incident-1",
      "status": "completed",
      "steps": [
        {
          "step_index": 0,
          "action": "restart_workers",
          "status": "completed",
          "message": "workers restarted"
        }
      ],
      "started_at": "2025-05-02T16:00:00Z",
      "completed_at": "2025-05-02T16:01:00Z",
      "audit_log": []
    }
  ]
}
```

### GET `/v1/playbooks/executions/{exec_id}`

Get a single playbook execution by ID.

```bash
curl http://localhost:8080/v1/playbooks/executions/exec-1
```

```json
{
  "data": {
    "id": "exec-1",
    "playbook_name": "restart-workers",
    "incident_id": "incident-1",
    "status": "waiting_approval",
    "steps": [
      {
        "step_index": 0,
        "action": "pause_queue",
        "status": "completed",
        "message": "queue paused"
      },
      {
        "step_index": 1,
        "action": "wait_for_approval",
        "status": "waiting_approval",
        "message": ""
      }
    ],
    "started_at": "2025-05-02T16:00:00Z",
    "audit_log": [
      {"timestamp": "2025-05-02T16:00:00Z", "actor": "engine", "action": "started", "details": "playbook execution started"}
    ]
  }
}
```

### POST `/v1/playbooks/executions/{exec_id}/approve`

Approve a playbook execution that is waiting for approval. The execution resumes from the next step.

```bash
curl -X POST http://localhost:8080/v1/playbooks/executions/exec-1/approve \
  -H 'Content-Type: application/json' \
  -d '{"approver": "ops-lead"}'
```

```json
{
  "data": {
    "id": "exec-1",
    "status": "running",
    "approved_by": "ops-lead",
    "approved_at": "2025-05-02T16:05:00Z"
  }
}
```

### POST `/v1/playbooks/executions/{exec_id}/reject`

Reject a playbook execution that is waiting for approval. The execution is stopped.

```bash
curl -X POST http://localhost:8080/v1/playbooks/executions/exec-1/reject \
  -H 'Content-Type: application/json' \
  -d '{"rejector": "ops-lead", "reason": "not safe to proceed"}'
```

```json
{
  "data": {
    "id": "exec-1",
    "status": "failed",
    "error": "rejected by ops-lead: not safe to proceed"
  }
}
```

### POST `/v1/playbooks/executions/{exec_id}/rollback`

Rollback a completed or failed playbook execution. Reverses completed steps in reverse order.

```bash
curl -X POST http://localhost:8080/v1/playbooks/executions/exec-1/rollback \
  -H 'Content-Type: application/json' \
  -d '{"actor": "ops-lead"}'
```

```json
{
  "data": {
    "id": "exec-1",
    "status": "rolled_back",
    "rolled_back_by": "ops-lead",
    "rolled_back_at": "2025-05-02T16:10:00Z"
  }
}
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

## Plugins

### GET /v1/plugins

List all installed plugins. Supports optional filtering by type and keyword search.

Query params:

- `type` — plugin type filter (`adapter`, `detector`, `notifier`, `playbook`)
- `q` — keyword search across plugin names and descriptions

```bash
curl "http://localhost:8080/v1/plugins?type=adapter"
```

```json
{
  "data": [
    {
      "name": "kafka-adapter",
      "version": "1.0.0",
      "type": "adapter",
      "description": "Kafka consumer group adapter",
      "author": "workergraph",
      "license": "Apache-2.0",
      "repository": "https://github.com/workergraph/plugin-kafka",
      "min_version": "1.0.0",
      "installed_at": "2025-05-02T16:00:00Z"
    }
  ]
}
```

### POST /v1/plugins

Install a plugin from its manifest. Request body is a JSON plugin manifest (10 MB max).

```bash
curl -X POST http://localhost:8080/v1/plugins \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "custom-detector",
    "version": "1.0.0",
    "type": "detector",
    "description": "Custom anomaly detector",
    "author": "my-team",
    "license": "MIT",
    "repository": "https://github.com/my-team/custom-detector",
    "min_version": "1.0.0",
    "checksum": "sha256:abc123..."
  }'
```

```json
{
  "data": {
    "name": "custom-detector",
    "version": "1.0.0",
    "type": "detector",
    "description": "Custom anomaly detector",
    "author": "my-team"
  },
  "status": "installed"
}
```

### GET /v1/plugins/sdk-info

Returns plugin SDK development information including supported plugin types, manifest schema, available SDKs, and interface contracts.

```bash
curl http://localhost:8080/v1/plugins/sdk-info
```

```json
{
  "data": {
    "plugin_types": ["adapter", "detector", "notifier", "playbook"],
    "manifest_schema": {
      "name": "string (required)",
      "version": "string (required, semver)",
      "type": "string (required: adapter|detector|notifier|playbook)",
      "description": "string",
      "author": "string (required)",
      "license": "string",
      "repository": "string (git URL)",
      "min_version": "string (minimum WorkerGraph version)",
      "checksum": "string (SHA256 of plugin binary)"
    },
    "sdks": {
      "go": {"package": "github.com/workergraph/workergraph/pkg/sdk", "docs": "https://docs.workergraph.dev/sdk/go"},
      "node": {"package": "@workergraph/sdk", "docs": "https://docs.workergraph.dev/sdk/node"},
      "python": {"package": "workergraph-sdk", "docs": "https://docs.workergraph.dev/sdk/python"},
      "ruby": {"package": "workergraph-sdk", "docs": "https://docs.workergraph.dev/sdk/ruby"}
    },
    "interfaces": {
      "adapter": "Adapter interface: Name(), Kind(), Poll(), Stream(), Health()",
      "detector": "Detector interface: Name(), Detect(ctx, snapshot)",
      "notifier": "Notifier interface: Name(), Send(ctx, notification)",
      "playbook": "ActionExecutor: func(ctx, action) (string, error)"
    },
    "registry_url": "https://github.com/workergraph/plugin-registry"
  }
}
```

### GET `/v1/plugins/{name}/{version}`

Get a specific installed plugin by name and version.

```bash
curl http://localhost:8080/v1/plugins/kafka-adapter/1.0.0
```

```json
{
  "data": {
    "name": "kafka-adapter",
    "version": "1.0.0",
    "type": "adapter",
    "description": "Kafka consumer group adapter",
    "author": "workergraph",
    "license": "Apache-2.0",
    "repository": "https://github.com/workergraph/plugin-kafka",
    "min_version": "1.0.0",
    "installed_at": "2025-05-02T16:00:00Z"
  }
}
```

### DELETE `/v1/plugins/{name}/{version}`

Remove an installed plugin.

```bash
curl -X DELETE http://localhost:8080/v1/plugins/kafka-adapter/1.0.0
```

```json
{
  "status": "removed"
}
```

### GET /v1/marketplace/plugins

Search the community plugin registry (marketplace). Returns matching plugins from the remote registry.

Query params:

- `type` — plugin type filter (`adapter`, `detector`, `notifier`, `playbook`)
- `q` — keyword search

```bash
curl "http://localhost:8080/v1/marketplace/plugins?type=detector&q=anomaly"
```

```json
{
  "data": [
    {
      "name": "anomaly-detector-pro",
      "version": "2.1.0",
      "type": "detector",
      "description": "Advanced anomaly detection with ML",
      "author": "community",
      "verified": true
    }
  ]
}
```

---

## Cascade Analysis

### GET `/v1/incidents/{incident_id}/cascade`

Analyze cascading failures for a specific incident. Returns the root cause and downstream cascade chain.

```bash
curl http://localhost:8080/v1/incidents/incident-1/cascade
```

```json
{
  "data": {
    "root_incident_id": "incident-0",
    "root_queue_ids": ["queue-upstream"],
    "cascades": [
      {
        "upstream_incident_id": "incident-0",
        "downstream_incident_id": "incident-1",
        "upstream_queue_ids": ["queue-upstream"],
        "downstream_queue_ids": ["queue-downstream"],
        "score": 0.92,
        "cascade_type": "dependency_failure",
        "explanation": "Upstream queue stall propagated to downstream consumer"
      }
    ],
    "confidence": 0.92,
    "summary": "Root cause identified in upstream queue"
  }
}
```

### GET /v1/correlations/cascades

Analyze all current incidents for cascading failure patterns.

```bash
curl http://localhost:8080/v1/correlations/cascades
```

```json
{
  "data": [
    {
      "upstream_incident_id": "incident-0",
      "downstream_incident_id": "incident-1",
      "upstream_queue_ids": ["queue-upstream"],
      "downstream_queue_ids": ["queue-downstream"],
      "score": 0.92,
      "cascade_type": "dependency_failure",
      "explanation": "Upstream queue stall propagated to downstream consumer"
    }
  ]
}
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

## WebSocket Streaming

### GET /v1/ws

WebSocket endpoint for real-time bidirectional event streaming. Provides the same events as the SSE endpoint but supports dynamic filter updates and ping/pong keepalive.

**Connection:**

```bash
# Using websocat (or any WebSocket client)
websocat ws://localhost:8080/v1/ws

# With initial filters
websocat "ws://localhost:8080/v1/ws?entity_type=incident&severity=sev1"
```

**Connection protocol:**

1. Client sends HTTP upgrade request with `Upgrade: websocket` header
2. Server responds with `101 Switching Protocols`
3. Server sends a connected message: `{"type": "connected", "status": "ok"}`
4. Server streams events as JSON text frames
5. Server sends ping frames every 30 seconds for keepalive

**Query params (initial filters):**

- `entity_type` — filter by entity type (e.g., `incident`, `queue`, `worker`)
- `queue_id` — filter events for a specific queue
- `severity` — filter by incident severity (e.g., `sev1`, `sev2`)

**Dynamic filter updates:**

Send a JSON text frame to update filters at any time:

```json
{
  "entity_type": "incident",
  "queue_id": "queue-1",
  "severity": "sev2"
}
```

Server acknowledges with:

```json
{"type": "filter_updated", "status": "ok"}
```

**Event message format:**

```json
{
  "type": "event",
  "event_id": "evt-123",
  "entity_type": "incident",
  "entity_id": "incident-1",
  "event_type": "created",
  "occurred_at": "2025-05-02T16:00:00Z",
  "data": {"severity": "sev2", "queue_id": "queue-1"}
}
```

**Frame types:**

| Opcode | Type | Direction | Description |
| --- | --- | --- | --- |
| 1 | Text | Both | JSON event data or filter updates |
| 8 | Close | Both | Connection close |
| 9 | Ping | Server→Client | Keepalive (every 30s) |
| 10 | Pong | Client→Server | Keepalive response |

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

---

## War Rooms

### GET /v1/rooms

List active war rooms.

```bash
curl http://localhost:8080/v1/rooms
```

### POST /v1/rooms

Create a new war room for incident coordination.

```bash
curl -X POST http://localhost:8080/v1/rooms \
  -H 'Content-Type: application/json' \
  -d '{"name":"payments-outage","incident_ids":["incident-1"]}'
```

### GET `/v1/rooms/{room_id}`

Get war room details including participants, timeline, and linked incidents.

```bash
curl http://localhost:8080/v1/rooms/room-1
```

### POST `/v1/rooms/{room_id}/annotations`

Add an annotation or note to a war room timeline.

```bash
curl -X POST http://localhost:8080/v1/rooms/room-1/annotations \
  -H 'Content-Type: application/json' \
  -d '{"author":"ops-lead","text":"Identified root cause: database connection pool exhaustion"}'
```

### POST `/v1/rooms/{room_id}/resolve`

Resolve a war room and close out the incident coordination session.

```bash
curl -X POST http://localhost:8080/v1/rooms/room-1/resolve \
  -H 'Content-Type: application/json' \
  -d '{"resolution":"Database connection pool limit increased from 20 to 50"}'
```

### GET `/v1/rooms/{room_id}/report`

Generate a post-mortem report for a war room.

```bash
curl http://localhost:8080/v1/rooms/room-1/report
```

---

## Time-Travel Replay

:::warning Requires time-travel engine
The replay endpoints require the time-travel engine to be enabled. When the engine is not configured, all replay endpoints return **501 Not Implemented**. See [Configuration](../configuration/server-config.md) for setup details.
:::

### POST /v1/replay/sessions

Create a new replay session to time-travel through an incident's lifecycle.

```bash
curl -X POST http://localhost:8080/v1/replay/sessions \
  -H 'Content-Type: application/json' \
  -d '{"incident_id":"incident-1","window_minutes":60}'
```

**Response:**

```json
{
  "data": {
    "id": "rs_1234567890",
    "workspace_id": "ws_123",
    "start_time": "2026-01-01T00:00:00Z",
    "end_time": "2026-01-01T01:00:00Z",
    "steps": [
      {
        "index": 0,
        "timestamp": "2026-01-01T00:00:00Z",
        "event_id": "evt_123",
        "event_type": "worker.assigned",
        "entity_type": "worker",
        "entity_id": "w_123",
        "adapter": "sidekiq"
      }
    ],
    "current_index": 0,
    "total_steps": 10
  }
}
```

### GET `/v1/replay/sessions/{session_id}`

Get the current state of a replay session.

```bash
curl http://localhost:8080/v1/replay/sessions/session-1
```

**Response:**

```json
{
  "data": {
    "id": "rs_1234567890",
    "workspace_id": "ws_123",
    "start_time": "2026-01-01T00:00:00Z",
    "end_time": "2026-01-01T01:00:00Z",
    "steps": [],
    "current_index": 5,
    "total_steps": 10
  }
}
```

### POST `/v1/replay/sessions/{session_id}/forward`

Step forward in the replay timeline.

```bash
curl -X POST http://localhost:8080/v1/replay/sessions/session-1/forward
```

**Response:**

```json
{
  "data": {
    "session_id": "rs_1234567890",
    "step_index": 6,
    "total_steps": 10,
    "current_event": {
      "index": 6,
      "timestamp": "2026-01-01T00:06:00Z",
      "event_id": "evt_129",
      "event_type": "job.completed",
      "entity_type": "job",
      "entity_id": "job_456",
      "adapter": "sidekiq"
    },
    "can_step_forward": true,
    "can_step_backward": true
  }
}
```

### POST `/v1/replay/sessions/{session_id}/backward`

Step backward in the replay timeline.

```bash
curl -X POST http://localhost:8080/v1/replay/sessions/session-1/backward
```

**Response:**

```json
{
  "data": {
    "session_id": "rs_1234567890",
    "step_index": 4,
    "total_steps": 10,
    "current_event": {
      "index": 4,
      "timestamp": "2026-01-01T00:04:00Z",
      "event_id": "evt_127",
      "event_type": "queue.backlog_spike",
      "entity_type": "queue",
      "entity_id": "q_orders",
      "adapter": "sidekiq"
    },
    "can_step_forward": true,
    "can_step_backward": true
  }
}
```

### POST `/v1/replay/sessions/{session_id}/jump`

Jump to a specific point in the replay timeline.

```bash
curl -X POST http://localhost:8080/v1/replay/sessions/session-1/jump \
  -H 'Content-Type: application/json' \
  -d '{"timestamp":"2025-05-02T15:30:00Z"}'
```

**Response:**

```json
{
  "data": {
    "session_id": "rs_1234567890",
    "step_index": 7,
    "total_steps": 10,
    "current_event": {
      "index": 7,
      "timestamp": "2025-05-02T15:30:00Z",
      "event_id": "evt_130",
      "event_type": "incident.resolved",
      "entity_type": "incident",
      "entity_id": "inc_789",
      "adapter": "sidekiq"
    },
    "can_step_forward": true,
    "can_step_backward": true
  }
}
```

---

## Alerts

### GET /v1/alerts/states

List current alert states across all incidents.

```bash
curl http://localhost:8080/v1/alerts/states
```

### POST `/v1/alerts/{incident_id}/acknowledge`

Acknowledge an alert for a specific incident.

```bash
curl -X POST http://localhost:8080/v1/alerts/incident-1/acknowledge \
  -H 'Content-Type: application/json' \
  -d '{"acknowledger":"ops-lead"}'
```

### POST `/v1/alerts/{fingerprint}/snooze`

Snooze alerts matching a specific fingerprint.

```bash
curl -X POST http://localhost:8080/v1/alerts/fp-abc123/snooze \
  -H 'Content-Type: application/json' \
  -d '{"duration_minutes":30}'
```

### GET `/v1/alerts/fatigue/{fingerprint}`

Get alert fatigue analysis for a specific fingerprint, showing frequency and noise metrics.

```bash
curl http://localhost:8080/v1/alerts/fatigue/fp-abc123
```

### GET /v1/alerts/fatigue/report

Aggregated alert fatigue report across all fingerprints, showing the noisiest alerts and overall fatigue score.

```bash
curl http://localhost:8080/v1/alerts/fatigue/report
```

```json
{
  "total_alerts_24h": 342,
  "unique_fingerprints": 18,
  "fatigue_score": 0.73,
  "noisiest": [
    {
      "fingerprint": "fp-abc123",
      "count_24h": 87,
      "description": "Backlog growth on payments queue"
    }
  ]
}
```

---

## Fingerprints

### GET /v1/fingerprints

List known incident fingerprints.

```bash
curl http://localhost:8080/v1/fingerprints
```

### GET `/v1/fingerprints/{id}`

Get a specific fingerprint by ID.

```bash
curl http://localhost:8080/v1/fingerprints/fp-abc123
```

### POST /v1/fingerprints/match

Match an event against known fingerprints.

```bash
curl -X POST http://localhost:8080/v1/fingerprints/match \
  -H 'Content-Type: application/json' \
  -d '{"event_type":"retry_storm","queue_id":"queue-1","severity":"sev2"}'
```

---

## Queue Capacity Planning

### GET `/v1/queues/{queue_id}/capacity-plan`

Get capacity planning recommendations for a specific queue based on current metrics and forecasts.

```bash
curl http://localhost:8080/v1/queues/queue-1/capacity-plan
```

---

## Compliance

### GET /v1/compliance/frameworks

List available compliance frameworks.

```bash
curl http://localhost:8080/v1/compliance/frameworks
```

### GET /v1/compliance/reports

Generate compliance reports against configured frameworks.

```bash
curl http://localhost:8080/v1/compliance/reports
```

---

## Traces

### GET /v1/traces

List correlation IDs of cross-queue transactions.

```bash
curl http://localhost:8080/v1/traces
```

### GET `/v1/traces/{correlation_id}`

Trace a cross-queue transaction by correlation ID, showing timeline with bottleneck highlighting.

```bash
curl http://localhost:8080/v1/traces/corr-1
```

### GET /v1/traces/slos

List all configured transaction SLOs.

```bash
curl http://localhost:8080/v1/traces/slos
```

```json
{
  "slos": [
    {
      "id": "tslo-1",
      "name": "Order processing < 30s",
      "target_latency_ms": 30000,
      "queues": ["orders-ingest", "orders-process", "orders-notify"],
      "compliance": 0.97
    }
  ]
}
```

### POST /v1/traces/slos

Create a new transaction SLO that monitors end-to-end latency across a chain of queues.

```bash
curl -X POST http://localhost:8080/v1/traces/slos \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Order processing < 30s",
    "target_latency_ms": 30000,
    "queues": ["orders-ingest", "orders-process", "orders-notify"]
  }'
```

### GET `/v1/traces/{correlation_id}/flow`

Get the full transaction flow for a correlation ID, including per-hop latency and bottleneck identification.

```bash
curl http://localhost:8080/v1/traces/corr-1/flow
```

```json
{
  "correlation_id": "corr-1",
  "total_duration_ms": 2340,
  "hops": [
    {"queue": "orders-ingest", "entered_at": "2025-05-02T16:00:00Z", "duration_ms": 120},
    {"queue": "orders-process", "entered_at": "2025-05-02T16:00:00Z", "duration_ms": 1980, "bottleneck": true},
    {"queue": "orders-notify", "entered_at": "2025-05-02T16:00:02Z", "duration_ms": 240}
  ]
}
```

---

## Federation Mesh

### GET /v1/federation/mesh/peers

List federation mesh peers.

```bash
curl http://localhost:8080/v1/federation/mesh/peers
```

### POST /v1/federation/mesh/peers

Register a new mesh peer.

```bash
curl -X POST http://localhost:8080/v1/federation/mesh/peers \
  -H 'Content-Type: application/json' \
  -d '{"node_id":"node-2","endpoint":"https://wg-node2.example.com"}'
```

### DELETE `/v1/federation/mesh/peers/{node_id}`

Remove a mesh peer.

```bash
curl -X DELETE http://localhost:8080/v1/federation/mesh/peers/node-2
```

### GET /v1/federation/mesh/leader

Get the current mesh leader.

```bash
curl http://localhost:8080/v1/federation/mesh/leader
```

### GET /v1/federation/mesh/incidents

Get incidents aggregated across the federation mesh.

```bash
curl http://localhost:8080/v1/federation/mesh/incidents
```

### POST /v1/federation/mesh/gossip

Gossip protocol endpoint for mesh state synchronization.

```bash
curl -X POST http://localhost:8080/v1/federation/mesh/gossip \
  -H 'Content-Type: application/json' \
  -d '{"node_id":"node-1","state":{}}'
```

---

## Correlation Graph

### GET `/v1/incidents/{incident_id}/correlation-graph`

Returns the correlation graph for a specific incident, showing related incidents, deployments, and causal relationships as a directed graph.

```bash
curl http://localhost:8080/v1/incidents/inc-1/correlation-graph
```

```json
{
  "incident_id": "inc-1",
  "nodes": [
    {"id": "inc-1", "type": "incident", "label": "Backlog growth on payments"},
    {"id": "deploy-42", "type": "deployment", "label": "payments-v2.3.1"}
  ],
  "edges": [
    {"source": "deploy-42", "target": "inc-1", "relation": "caused_by"}
  ]
}
```

### GET `/v1/correlations/query`

Query correlations across the system with optional filters for time range, severity, and correlation type.

```bash
curl "http://localhost:8080/v1/correlations/query?type=deployment&severity=sev1&since=1h"
```

```json
{
  "correlations": [
    {
      "id": "corr-1",
      "type": "deployment",
      "source_id": "deploy-42",
      "target_id": "inc-1",
      "confidence": 0.92,
      "detected_at": "2025-05-02T16:00:00Z"
    }
  ]
}
```

---

## Chaos Engineering & GameDay

### POST /v1/chaos/faults

Inject a fault into a queue or adapter for chaos testing.

```bash
curl -X POST http://localhost:8080/v1/chaos/faults \
  -H 'Content-Type: application/json' \
  -d '{
    "type": "latency",
    "target": "payments",
    "duration_seconds": 300,
    "parameters": {"latency_ms": 5000}
  }'
```

```json
{
  "id": "fault-1",
  "type": "latency",
  "target": "payments",
  "status": "active",
  "expires_at": "2025-05-02T16:05:00Z"
}
```

### GET /v1/chaos/faults

List all active faults.

```bash
curl http://localhost:8080/v1/chaos/faults
```

### DELETE `/v1/chaos/faults/{id}`

Abort an active fault immediately.

```bash
curl -X DELETE http://localhost:8080/v1/chaos/faults/fault-1
```

### POST /v1/gameday

Create a new GameDay exercise with a sequence of fault scenarios.

```bash
curl -X POST http://localhost:8080/v1/gameday \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Q2 Resilience Test",
    "scenarios": [
      {"type": "latency", "target": "payments", "duration_seconds": 120},
      {"type": "error_rate", "target": "notifications", "duration_seconds": 60}
    ]
  }'
```

```json
{
  "id": "gd-1",
  "name": "Q2 Resilience Test",
  "status": "created",
  "scenarios": 2
}
```

### GET /v1/gameday

List all GameDay exercises.

```bash
curl http://localhost:8080/v1/gameday
```

### GET `/v1/gameday/{id}`

Get details of a specific GameDay exercise.

```bash
curl http://localhost:8080/v1/gameday/gd-1
```

### POST `/v1/gameday/{id}/start`

Start a GameDay exercise, executing its scenarios in sequence.

```bash
curl -X POST http://localhost:8080/v1/gameday/gd-1/start
```

### POST `/v1/gameday/{id}/abort`

Abort a running GameDay exercise and clean up all active faults.

```bash
curl -X POST http://localhost:8080/v1/gameday/gd-1/abort
```
