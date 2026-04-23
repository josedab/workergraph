---
title: Playbooks
sidebar_position: 7
---

# Playbooks

Playbooks are automated response plans that execute predefined actions when incidents match specific criteria. They enable teams to codify operational runbooks as YAML and let WorkerGraph execute them automatically.

## How Playbooks Work

1. **Define** a playbook in YAML with triggers, conditions, and actions
2. **Register** the playbook with the WorkerGraph server
3. **Match** — when an incident fires, the engine evaluates all registered playbooks
4. **Execute** — matching playbooks run their actions sequentially
5. **Approve/Reject** — actions requiring human approval pause execution until approved
6. **Rollback** — completed executions can be rolled back if needed

## YAML Format

```yaml
name: handle-backlog-growth
description: Pause queue and notify when backlog grows out of control
version: "1.0"

trigger:
  incident_type: backlog_growth
  min_severity: sev2
  queue_pattern: "payments-*"

conditions:
  - field: backlog_depth
    operator: gt
    value: "10000"

actions:
  - type: pause_queue
    target: "{{queue_id}}"
    parameters:
      reason: "automated containment"
  - type: wait_for_approval
    parameters:
      message: "Queue paused. Approve to proceed with worker restart."
  - type: restart_workers
    target: "{{pool_id}}"
  - type: notify_slack
    parameters:
      channel: "#ops-alerts"
      message: "Playbook completed: backlog containment for {{queue_name}}"

escalation:
  after: "15m"
  channels:
    - pagerduty
    - slack
  message: "Playbook did not resolve incident within 15 minutes"
```

## Playbook Fields

### Top-level

| Field | Required | Description |
| --- | --- | --- |
| `name` | ✅ | Unique playbook name |
| `description` | | Human-readable description |
| `version` | | Version string for tracking changes |
| `trigger` | ✅ | Conditions that activate this playbook |
| `conditions` | | Additional prerequisites before execution |
| `actions` | ✅ | Ordered list of actions to execute |
| `escalation` | | Escalation policy if playbook cannot resolve the incident |

### Trigger

The trigger determines which incidents activate this playbook.

| Field | Description |
| --- | --- |
| `incident_type` | Incident type to match (e.g., `backlog_growth`, `retry_storm`, `stalled_queue`, `heartbeat_gap`, `dead_letter_surge`, `deploy_correlation`, `dependency_failure`) |
| `min_severity` | Minimum severity level (`sev1` through `sev5`; `sev1` is most severe) |
| `queue_pattern` | Optional glob pattern to match against queue names |

### Conditions

Conditions are evaluated after trigger matching. All conditions must be true for the playbook to execute.

| Field | Description |
| --- | --- |
| `field` | The field to evaluate (e.g., `backlog_depth`, `retry_rate`) |
| `operator` | Comparison operator (`gt`, `lt`, `eq`, `gte`, `lte`) |
| `value` | Value to compare against (as string) |

### Actions

Actions are executed sequentially in the order listed.

| Action Type | Description |
| --- | --- |
| `pause_queue` | Pause a queue to stop processing |
| `resume_queue` | Resume a paused queue |
| `scale_workers` | Scale a worker pool up or down |
| `restart_workers` | Restart workers in a pool |
| `notify_slack` | Send a Slack notification |
| `notify_pagerduty` | Create a PagerDuty incident |
| `wait_for_approval` | Pause execution until a human approves or rejects |
| `run_diagnostic` | Run a diagnostic check |
| `create_incident` | Create a new incident |
| `resolve_incident` | Resolve an existing incident |

Each action has:
- `type` (required) — the action type from the table above
- `target` — the target entity (queue ID, pool ID, etc.)
- `parameters` — key-value parameters specific to the action
- `wait_for` — optional duration to wait after the action completes

### Escalation

If the playbook cannot resolve the incident within the specified time, escalation kicks in.

| Field | Description |
| --- | --- |
| `after` | Duration before escalation (Go duration format, e.g., `15m`, `1h`) |
| `channels` | Notification channels to escalate to (e.g., `pagerduty`, `slack`) |
| `message` | Escalation message |

## Playbook Lifecycle

### Registering a Playbook

```bash
curl -X POST http://localhost:8080/v1/playbooks \
  -H 'Content-Type: application/yaml' \
  -d @playbook.yaml
```

### Validating Without Registering

```bash
curl -X POST http://localhost:8080/v1/playbooks/validate \
  -H 'Content-Type: application/yaml' \
  -d @playbook.yaml
```

Returns `{"valid": true, "playbook": {...}}` on success or `{"valid": false, "error": "..."}` on failure.

### Listing Playbooks

```bash
curl http://localhost:8080/v1/playbooks
```

### Monitoring Executions

```bash
# List all executions
curl http://localhost:8080/v1/playbooks/executions

# Get a specific execution
curl http://localhost:8080/v1/playbooks/executions/exec-1
```

## Execution Status Flow

```text
pending → running → completed
                  → failed
                  → waiting_approval → (approve) → running → completed
                                     → (reject)  → failed
completed/failed → (rollback) → rolled_back
```

### Approving an Execution

When a playbook reaches a `wait_for_approval` action, execution pauses. A human must approve or reject:

```bash
# Approve
curl -X POST http://localhost:8080/v1/playbooks/executions/exec-1/approve \
  -H 'Content-Type: application/json' \
  -d '{"approver": "ops-lead"}'

# Reject
curl -X POST http://localhost:8080/v1/playbooks/executions/exec-1/reject \
  -H 'Content-Type: application/json' \
  -d '{"rejector": "ops-lead", "reason": "not safe during peak hours"}'
```

### Rolling Back

Completed or failed executions can be rolled back. The engine reverses completed steps in reverse order:

- `pause_queue` → `resume_queue`
- `resume_queue` → `pause_queue`
- `scale_workers` → reverse scale operation
- Other actions → no automatic rollback

```bash
curl -X POST http://localhost:8080/v1/playbooks/executions/exec-1/rollback \
  -H 'Content-Type: application/json' \
  -d '{"actor": "ops-lead"}'
```

## Audit Trail

Every execution maintains a full audit log of actions taken, including:

- Execution start/completion
- Individual step results
- Approval/rejection decisions with actor identity
- Rollback actions

Access the audit log through the execution detail endpoint:

```bash
curl http://localhost:8080/v1/playbooks/executions/exec-1 | jq '.data.audit_log'
```

## Best Practices

1. **Start with `wait_for_approval`** — add approval gates before destructive actions until you gain confidence
2. **Use conditions** — add conditions to prevent playbooks from running in unexpected situations
3. **Set escalation policies** — always define an escalation path for when automation fails
4. **Version your playbooks** — use the `version` field to track changes
5. **Test with `validate`** — validate playbooks before registering them in production
