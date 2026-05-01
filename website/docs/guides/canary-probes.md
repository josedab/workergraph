---
title: Canary Probes
sidebar_position: 9
---

# Canary Probes

WorkerGraph can inject synthetic canary jobs into your queues to proactively monitor processing health. Canary probes detect issues—such as stalled consumers or elevated latency—before they affect real workloads.

## How It Works

1. **Configure** a probe for each queue you want to monitor
2. **Inject** — WorkerGraph periodically enqueues a small synthetic job
3. **Measure** — the framework tracks whether the job completes and how long it takes
4. **Score** — a health score is computed from recent probe results
5. **Alert** — if a queue fails multiple consecutive probes, an alert is triggered

## ProbeConfig

Each canary probe is defined with a `ProbeConfig`:

| Field | Type | Default | Description |
| --- | --- | --- | --- |
| `queue_id` | string | *(required)* | The queue to probe. |
| `queue_name` | string | `""` | Human-readable queue name for display. |
| `technology` | string | `""` | Queue technology (e.g. `sidekiq`, `celery`, `bullmq`). |
| `interval` | duration | `1m` | How often to inject a canary probe. |
| `timeout` | duration | `30s` | Maximum time to wait for probe completion. |
| `payload_size` | int | `64` | Size of the synthetic payload in bytes. |

### Example YAML configuration

```yaml
canary:
  probes:
    - queue_id: "queue-payments"
      queue_name: "Payments"
      technology: "sidekiq"
      interval: 30s
      timeout: 10s
      payload_size: 128

    - queue_id: "queue-emails"
      queue_name: "Email Sender"
      technology: "celery"
      interval: 1m
      timeout: 30s
```

## Probe Statuses

Each probe injection produces a result with one of the following statuses:

| Status | Description |
| --- | --- |
| `pending` | Probe has been injected but not yet completed. |
| `success` | Probe was processed successfully within the timeout. |
| `failed` | Probe encountered an error during processing. |
| `timeout` | Probe did not complete within the configured timeout. |

## Health Scores

WorkerGraph computes a `QueueHealthScore` from the last 100 probe results for each queue:

| Field | Type | Description |
| --- | --- | --- |
| `health_score` | float | Weighted score from 0–1 (0.7 × success rate + 0.3 × latency score). |
| `success_rate` | float | Fraction of recent probes that succeeded. |
| `avg_latency` | duration | Mean latency of successful probes. |
| `p95_latency` | duration | 95th percentile latency of successful probes. |
| `consecutive_fails` | int | Current streak of consecutive probe failures. |
| `total_probes` | int | Total number of probes injected for this queue. |

## Alerts

When a queue accumulates **3 or more consecutive probe failures**, the canary framework fires an alert with severity `high`. Alerts include:

- The queue ID and name
- The number of consecutive failures
- A `canary_failure` type for routing through the [notification system](../configuration/webhook-notifications.md)

You can register a custom alert callback to route canary alerts to your preferred notification channels.

## Monitoring Results

Probe results can be retrieved via the API to inspect recent canary activity for any configured queue. Each result includes the probe ID, queue ID, status, latency, injection time, and completion time.
