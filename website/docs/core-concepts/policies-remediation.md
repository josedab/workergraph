---
title: Policies and Remediation
sidebar_position: 5
---

# Policies and Remediation

WorkerGraph separates detection from action.

Detectors create incidents. Policies define guardrails. Remediation plans turn requested actions into auditable steps that can be reviewed and approved.

## Policy model

The runtime policy entity includes:

- `id`
- `workspace_id`
- `action_type`
- `scope`
- `approval_mode`
- `conditions`
- `max_batch_size`

Approval modes are:

- `auto_approve`
- `require_operator`
- `require_owner`
- `require_admin`

## Example authoring format

A common YAML representation for a policy looks like this:

```yaml
workspace_id: demo
action_type: pause_queue
scope: queue
approval_mode: require_owner
max_batch_size: 1
conditions:
  environment: prod
  min_risk_score: 85
  allowed_incident_types:
    - backlog_growth
    - retry_storm
```

That maps directly to the `Policy` entity exposed by `/v1/policies`.

## Remediation plan request flow

You create plans through the REST API:

```bash
curl http://localhost:8080/v1/remediations/plan \
  -H 'Content-Type: application/json' \
  -d '{
    "incident_id": "incident-1",
    "requested_actions": [
      {
        "type": "pause_queue",
        "target": "queue-1",
        "parameters": {"reason": "retry storm containment"}
      },
      {
        "type": "scale_worker_pool",
        "target": "pool-1",
        "parameters": {"desired_capacity": 8, "previous_capacity": 4}
      }
    ]
  }'
```

The current handler validates that:

- `incident_id` is present
- `requested_actions` is non-empty
- the incident exists

## Current approval workflow

The plan generator currently:

1. loads the incident
2. extracts evidence from incident findings
3. converts requested actions into numbered remediation steps
4. generates rollback instructions
5. stores the plan with status `approval_required`
6. appends an audit entry when the audit store is available

## Generated plan shape

```json
{
  "id": "plan_a1b2c3d4e5f60708",
  "workspace_id": "ws-1",
  "incident_id": "incident-1",
  "risk_level": "medium",
  "status": "approval_required",
  "summary": "Execute 2 requested remediation action(s) for incident incident-1.",
  "required_approvals": ["operator", "queue_owner"],
  "steps": [
    {
      "step": 1,
      "action": "pause_queue",
      "target": "queue-1",
      "expected_effect": "Stops new work intake and reduces retry amplification",
      "parameters": {"reason": "retry storm containment"}
    }
  ],
  "rollback": ["resume queue queue-1"],
  "evidence": ["Queue payments retry rate is 35%"],
  "created_by": "api",
  "created_at": "2025-05-02T16:00:00Z"
}
```

## Approving a plan

Approve a stored plan with:

```bash
curl -X POST http://localhost:8080/v1/remediations/plan_123/approve
```

The current implementation simply updates `status` to `approved` and records an audit entry. It does not execute the steps automatically.

## Why this design matters

This keeps WorkerGraph safe for production environments:

- detection stays explainable
- action planning is explicit
- approvals are visible
- rollback is part of the plan, not an afterthought

## Going further: autonomous resolution

The manual flow above always waits for a human to request and approve
actions. If you want WorkerGraph to also *drive* matching playbooks through
to resolution on its own — while still requiring human approval for higher
severities — see [Autonomous Remediation](../guides/autonomous-remediation.md).
It's disabled by default and documents the safety mechanisms and rollout
steps to follow before enabling it in production.
