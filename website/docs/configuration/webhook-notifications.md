---
title: Webhook Notifications
sidebar_position: 3
---

# Webhook Notifications

WorkerGraph can send HTTP webhook notifications when incidents are detected. The webhook subscriber listens on the internal event bus and POSTs a JSON payload to a configurable URL for every incident event.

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
