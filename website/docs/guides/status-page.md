---
title: Status Page
sidebar_position: 10
---

# Status Page

WorkerGraph can generate public status page data from live queue and incident state. This allows you to expose system health to stakeholders, embed status widgets on external sites, and notify subscribers when component statuses change.

## Concepts

### Components

A **component** represents a logical service or subsystem mapped to one or more WorkerGraph queues. Each component has a status derived from its underlying queue health:

| Status | Description |
| --- | --- |
| `operational` | All queues are healthy. |
| `degraded` | One or more queues are degraded or have elevated risk scores. |
| `partial_outage` | Some queues are experiencing outages. |
| `major_outage` | One or more queues are stalled. |
| `under_maintenance` | The component is in a planned maintenance window. |

### Overall Status

The page-level `overall_status` is the worst status across all components. If any component is in `major_outage`, the overall status reflects that.

## Configuration

Create a status page and add components via the API or configuration:

```yaml
statuspage:
  title: "Acme Corp System Status"
  description: "Real-time status of Acme background processing systems"
  logo_url: "https://example.com/logo.png"
  primary_color: "#0066cc"
```

### StatusPageConfig fields

| Field | Type | Description |
| --- | --- | --- |
| `title` | string | The title displayed on the status page. |
| `description` | string | A short description of what the page covers. |
| `logo_url` | string | URL to a logo image. |
| `favicon_url` | string | URL to a favicon. |
| `primary_color` | string | Primary brand color (hex). |

### Adding components

Components map logical services to one or more queue IDs:

```yaml
statuspage:
  components:
    - id: "payments"
      name: "Payment Processing"
      description: "Handles all payment transactions"
      queue_ids: ["queue-payments", "queue-refunds"]

    - id: "notifications"
      name: "Notification Service"
      description: "Email and push notifications"
      queue_ids: ["queue-emails", "queue-push"]
```

## Status Page Data

The status page generator produces a `StatusPage` object with the following structure:

```json
{
  "id": "main",
  "title": "Acme Corp System Status",
  "description": "Real-time status of Acme background processing systems",
  "components": [
    {
      "id": "payments",
      "name": "Payment Processing",
      "status": "operational",
      "queue_ids": ["queue-payments", "queue-refunds"],
      "updated_at": "2026-01-15T10:30:00Z"
    }
  ],
  "incidents": [
    {
      "id": "inc_123",
      "title": "backlog_growth",
      "status": "active",
      "impact": "sev2",
      "created_at": "2026-01-15T09:00:00Z"
    }
  ],
  "overall_status": "operational",
  "updated_at": "2026-01-15T10:30:00Z"
}
```

The `incidents` array includes incidents from the last 24 hours, sorted by most recent first.

## Embeddable Widget

The status page provides a widget endpoint that serves JSON with CORS headers for embedding in external websites:

```
GET /v1/statuspage/{page_id}/widget?type=health
```

The widget endpoint validates the `Origin` header against a configured allowlist. Configure allowed origins to enable cross-origin requests:

```yaml
statuspage:
  allowed_origins:
    - "https://www.example.com"
    - "https://status.example.com"
```

## Subscribers

Users can subscribe to status page updates via email or webhook:

| Field | Type | Description |
| --- | --- | --- |
| `type` | string | Subscriber type: `email` or `webhook`. |
| `target` | string | Email address or webhook URL. |

Webhook subscribers are automatically verified. Email subscribers require verification before receiving notifications. Subscribers are notified when component statuses change.
