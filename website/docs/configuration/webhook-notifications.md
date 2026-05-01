---
title: Webhook Notifications
sidebar_position: 3
---

# Webhook Notifications

WorkerGraph can send HTTP webhook notifications when incidents are detected. The notification system supports generic webhooks, native Slack integration, PagerDuty integration, and severity-based routing rules. The webhook subscriber listens on the internal event bus and POSTs a JSON payload to a configurable URL for every incident event.

## Configuration

Add a `webhook` section to your `workergraph.yaml`:

```yaml
webhook:
  url: "https://your-service.example.com/hooks/workergraph"
  headers:
    Authorization: "Bearer your-webhook-secret"
    X-Custom-Header: "custom-value"
  timeout: 10s
```

### Fields

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `url` | string | *(required)* | The endpoint that receives POST requests for each incident event. |
| `headers` | map[string]string | `{}` | Custom HTTP headers added to every webhook request. Use this for authentication tokens or routing metadata. |
| `timeout` | duration | `10s` | HTTP client timeout for each webhook delivery attempt. |

## Payload format

Each webhook request is an HTTP POST with `Content-Type: application/json` and a `User-Agent: WorkerGraph-Webhook/1.0` header.

```json
{
  "event_type": "incident.created",
  "timestamp": "2025-01-15T10:30:00Z",
  "incident": {
    "id": "inc_backlog_growth_1705312200000000000",
    "workspace_id": "demo-sidekiq",
    "type": "backlog_growth",
    "severity": "sev2",
    "status": "active",
    "queue_ids": ["queue-payments"],
    "findings": [
      {
        "summary": "Queue payments backlog depth is 50000 with risk score 92",
        "confidence": 0.92,
        "evidence_refs": [
          "queue:queue-payments",
          "metric:backlog_depth:50000",
          "metric:risk_score:92.00"
        ]
      }
    ],
    "first_seen_at": "2025-01-15T10:30:00Z"
  }
}
```

### Payload fields

| Field | Type | Description |
| --- | --- | --- |
| `event_type` | string | The type of event (e.g. `incident.created`, `incident.updated`). |
| `timestamp` | string (RFC 3339) | When the event occurred. |
| `incident` | object | The incident that triggered the notification. Contains `id`, `workspace_id`, and other incident fields. |

## Delivery behavior

- **Filtering**: Only `incident` entity-type envelopes trigger a webhook. All other event types are silently skipped.
- **Error handling**: Failed deliveries (network errors or HTTP status ≥ 300) are logged at ERROR level but do not halt the subscriber. The subscriber continues processing subsequent events.
- **No retries**: The current implementation does not retry failed deliveries. If your endpoint is temporarily unavailable, those notifications will be lost.
- **Blocking**: The subscriber processes events sequentially. A slow webhook endpoint will delay processing of subsequent events.
- **Shutdown**: The subscriber stops when its context is cancelled or the event channel is closed.

## Example: Slack integration

You can point the webhook at a Slack incoming webhook URL (via a thin proxy) or use a service like Zapier to route notifications:

```yaml
webhook:
  url: "https://hooks.slack.com/services/T00/B00/xxxx"
  headers: {}
  timeout: 5s
```

## Example: PagerDuty integration

Route high-severity incidents to PagerDuty using a custom header for authentication:

```yaml
webhook:
  url: "https://events.pagerduty.com/v2/enqueue"
  headers:
    Authorization: "Token token=your-pagerduty-token"
  timeout: 10s
```

---

## Native Notification Channels

In addition to generic webhooks, WorkerGraph supports native Slack and PagerDuty integration with severity-based routing. These are configured under the `notifications` top-level key in `workergraph.yaml`.

### Full notifications configuration

```yaml
notifications:
  slack:
    enabled: true
    webhook_url: "https://hooks.slack.com/services/T00/B00/xxxx"
    channel: "#ops-alerts"
    bot_token: "xoxb-your-bot-token"

  pagerduty:
    enabled: true
    routing_key: "your-pagerduty-integration-key"

  opsgenie:
    enabled: true
    api_key: "your-opsgenie-api-key"

  webhook:
    enabled: true
    url: "https://your-service.example.com/hooks/workergraph"
    headers:
      Authorization: "Bearer your-webhook-secret"

  routing:
    - severity: sev1
      channels: ["slack", "pagerduty"]
    - severity: sev2
      channels: ["slack", "pagerduty"]
    - severity: sev3
      channels: ["slack"]
    - severity: sev4
      channels: ["webhook"]
```

### Slack configuration

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `enabled` | bool | `false` | Enable or disable Slack notifications. |
| `webhook_url` | string | *(required)* | Slack incoming webhook URL. |
| `channel` | string | `""` | Default Slack channel for notifications. Overrides the webhook default if set. |
| `bot_token` | string | `""` | Slack bot token for richer integration (e.g. posting to specific channels). |

### PagerDuty configuration

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `enabled` | bool | `false` | Enable or disable PagerDuty notifications. |
| `routing_key` | string | *(required)* | PagerDuty Events API v2 integration/routing key. |

### OpsGenie configuration

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `enabled` | bool | `false` | Enable or disable OpsGenie notifications. |
| `api_key` | string | *(required)* | OpsGenie API key for the Alerts API v2. |
| `api_url` | string | `https://api.opsgenie.com` | OpsGenie API base URL. Use `https://api.eu.opsgenie.com` for EU accounts. |
| `timeout` | duration | `10s` | HTTP client timeout for OpsGenie API calls. |

OpsGenie alerts are created with an alias based on the workspace and incident ID for automatic deduplication. Incident severity is mapped to OpsGenie priority levels:

| Severity | Priority |
| --- | --- |
| sev1 | P1 |
| sev2 | P2 |
| sev3 | P3 |
| sev4 | P4 |
| sev5 | P5 |

#### Example: OpsGenie setup

```yaml
notifications:
  opsgenie:
    enabled: true
    api_key: "your-opsgenie-api-key"
    api_url: "https://api.opsgenie.com"
    timeout: 10s

  routing:
    - severity: sev1
      channels: ["opsgenie", "slack"]
    - severity: sev2
      channels: ["opsgenie", "slack"]
```

### Alertmanager configuration

WorkerGraph includes a built-in alert manager with deduplication, snooze, severity-based routing, and maintenance windows. This is configured under the `alertmanager` key.

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `dedup_window` | duration | `15m` | Time window for alert deduplication. Duplicate alerts within this window are suppressed. |
| `default_snooze` | duration | `30m` | Default snooze duration when snoozing an alert without specifying a duration. |
| `routing_rules` | []RoutingRule | sev1/2→pagerduty+slack, sev3→slack, sev4/5→webhook | Severity-to-channel routing rules. |
| `maintenance_windows` | []MaintenanceWindow | `[]` | Time windows during which alerts are automatically muted. |

#### Maintenance windows

| Field | Type | Description |
| --- | --- | --- |
| `name` | string | Human-readable name for the maintenance window. |
| `start_time` | string (RFC 3339) | When the window starts. |
| `end_time` | string (RFC 3339) | When the window ends. |
| `queue_ids` | []string | Optional list of queue IDs to scope the window to. If empty, applies globally. |

#### Example: Alertmanager with maintenance window

```yaml
alertmanager:
  dedup_window: 15m
  default_snooze: 30m
  routing_rules:
    - severity: sev1
      channels: ["pagerduty", "slack", "opsgenie"]
    - severity: sev2
      channels: ["slack", "opsgenie"]
    - severity: sev3
      channels: ["slack"]
  maintenance_windows:
    - name: "Planned deployment"
      start_time: "2026-01-15T02:00:00Z"
      end_time: "2026-01-15T04:00:00Z"
      queue_ids: ["queue-payments"]
```

The alert manager supports the following alert lifecycle states: `pending` → `firing` → `acknowledged` / `snoozed` → `resolved`. Alerts can be acknowledged, snoozed, or resolved via the API.

### Routing rules

Routing rules map incident severity levels to notification channels. Each rule specifies which channels should receive notifications for a given severity.

| Field | Type | Description |
| --- | --- | --- |
| `severity` | string | Incident severity to match (e.g. `sev1`, `sev2`, `sev3`, `sev4`, `sev5`). |
| `channels` | []string | List of notification channels to activate. Valid values: `"slack"`, `"pagerduty"`, `"opsgenie"`, `"webhook"`. |

When an incident is detected, WorkerGraph looks up the matching routing rule by severity and sends notifications to all configured channels in the rule. If no routing rule matches, the default behavior is to send to all enabled channels.

---

## Escalation Rules

WorkerGraph supports multi-level escalation chains that automatically escalate unacknowledged alerts based on SLA timers. Escalation chains are configured under the `escalation` top-level key.

### Escalation chain configuration

```yaml
escalation:
  chains:
    - id: critical
      name: "Critical Incidents"
      severity: ["sev1"]
      repeat_after: 1h
      levels:
        - level: 1
          name: "L1 - On-Call Engineer"
          channels: ["pagerduty", "slack"]
          sla_duration: 5m
          auto_escalate: true
        - level: 2
          name: "L2 - Team Lead"
          channels: ["pagerduty", "slack", "phone"]
          sla_duration: 15m
          auto_escalate: true
        - level: 3
          name: "L3 - Engineering Manager"
          channels: ["pagerduty", "slack", "phone", "email"]
          sla_duration: 30m
          auto_escalate: true

    - id: high
      name: "High Severity"
      severity: ["sev2"]
      repeat_after: 2h
      levels:
        - level: 1
          name: "L1 - On-Call Engineer"
          channels: ["slack"]
          sla_duration: 15m
          auto_escalate: true
        - level: 2
          name: "L2 - Team Lead"
          channels: ["pagerduty", "slack"]
          sla_duration: 30m
          auto_escalate: true

    - id: medium
      name: "Medium Severity"
      severity: ["sev3", "sev4"]
      repeat_after: 8h
      levels:
        - level: 1
          name: "L1 - Team Channel"
          channels: ["slack"]
          sla_duration: 1h
          auto_escalate: true
        - level: 2
          name: "L2 - On-Call Engineer"
          channels: ["slack", "email"]
          sla_duration: 4h
          auto_escalate: false
```

### Escalation chain fields

| Field | Type | Description |
| --- | --- | --- |
| `id` | string | Unique identifier for the escalation chain. |
| `name` | string | Human-readable name for the chain. |
| `severity` | []string | List of severity levels this chain applies to (e.g. `sev1`, `sev2`). |
| `repeat_after` | duration | Re-notify the highest escalation level after this duration if the alert remains unacknowledged. |
| `levels` | []EscalationLevel | Ordered list of escalation levels. |

### Escalation level fields

| Field | Type | Description |
| --- | --- | --- |
| `level` | int | Escalation level number (1 = first responder). |
| `name` | string | Human-readable name for the level. |
| `channels` | []string | Notification channels to use at this level. |
| `sla_duration` | duration | Time to wait before escalating to the next level. |
| `auto_escalate` | bool | Whether to automatically escalate when the SLA duration is breached. |

### Alert suppression

Suppression rules prevent alerts from firing during planned maintenance or known-issue windows:

```yaml
escalation:
  suppressions:
    - id: maintenance-window
      name: "Planned deployment window"
      match_severity: ["sev3", "sev4"]
      match_types: ["backlog_growth"]
      match_queues: ["queue-payments"]
      duration: 2h
      reason: "Scheduled maintenance"
      created_by: "ops-team"
```

| Field | Type | Description |
| --- | --- | --- |
| `id` | string | Unique identifier for the suppression rule. |
| `name` | string | Human-readable name. |
| `match_severity` | []string | Severity levels to suppress. |
| `match_types` | []string | Incident types to suppress (e.g. `backlog_growth`, `retry_storm`). |
| `match_queues` | []string | Queue ID patterns to suppress. |
| `duration` | duration | How long the suppression lasts. |
| `reason` | string | Reason for the suppression. |
| `created_by` | string | Who created the suppression. |

---

## Advanced Alert Routing

The alert routing engine provides context-aware routing with fatigue detection, flapping suppression, and SLA-based escalation. Configure it under the `alert_routing` key.

### Alert routing configuration

```yaml
alert_routing:
  fatigue_window: 15m
  flapping_threshold: 5
  auto_snooze_duration: 30m
  escalation_check: 1m
  rules:
    - id: critical-payments
      name: "Critical payment alerts"
      severity: ["sev1", "sev2"]
      incident_types: ["backlog_growth", "retry_storm"]
      queue_patterns: ["payment"]
      team_owners: ["payments-team"]
      channels: ["pagerduty", "slack"]
      escalate_after: 10m
      escalate_to: ["phone", "email"]
      snooze_duration: 30m
```

### Alert routing config fields

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `fatigue_window` | duration | `15m` | Time window for counting alert frequency. |
| `flapping_threshold` | int | `5` | Number of alerts within the fatigue window that triggers flapping detection. |
| `auto_snooze_duration` | duration | `30m` | Duration to auto-snooze a flapping alert. |
| `escalation_check` | duration | `1m` | How often the engine checks for alerts needing escalation. |

### Advanced routing rule fields

| Field | Type | Description |
| --- | --- | --- |
| `id` | string | Unique rule identifier. |
| `name` | string | Human-readable rule name. |
| `severity` | []string | Match alerts with these severity levels. |
| `incident_types` | []string | Match alerts with these incident types. |
| `queue_patterns` | []string | Match alerts for queues containing these substrings. |
| `team_owners` | []string | Match alerts owned by these teams. |
| `channels` | []string | Notification channels to route to. |
| `escalate_after` | duration | Time before escalating unacknowledged alerts. |
| `escalate_to` | []string | Additional channels to notify on escalation. |
| `snooze_duration` | duration | Manual snooze duration for this rule. |
| `labels` | map[string]string | Arbitrary labels for rule metadata. |

### Flapping detection

When an alert fires more than `flapping_threshold` times within a `fatigue_window`, the routing engine detects it as flapping and auto-snoozes it for `auto_snooze_duration`. This prevents alert fatigue from noisy, oscillating alerts.

### Default routing

When no routing rules match an alert, the engine falls back to default routing:

- **sev1/sev2**: routes to `slack` and `pagerduty`
- **sev3–sev5**: routes to `slack` only
