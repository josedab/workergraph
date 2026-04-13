---
title: Detection Engine
sidebar_position: 4
---

# Detection Engine

WorkerGraph ships with a built-in detection engine that scans queue and worker state and creates incidents.

## Built-in detectors

- `BacklogGrowthDetector`
- `RetryStormDetector`
- `StalledQueueDetector`
- `HeartbeatGapDetector`
- `DeadLetterSurgeDetector`

## Engine flow

```mermaid
flowchart LR
  A[Queues + Workers snapshot] --> B[Detector Engine]
  B --> C[Backlog Growth]
  B --> D[Retry Storm]
  B --> E[Stalled Queue]
  B --> F[Heartbeat Gap]
  B --> G[Dead Letter Surge]
  C --> H[Incident store]
  D --> H
  E --> H
  F --> H
  G --> H
```

## Detector thresholds and severity rules

### BacklogGrowthDetector

Default trigger conditions in code:

- backlog depth `>= 10000`
- risk score `> 70`

Severity mapping:

- `sev1` when backlog ratio `>= 10x` threshold or risk score `>= 95`
- `sev2` when backlog ratio `>= 5x` threshold or risk score `>= 90`
- `sev3` when backlog ratio `>= 2x` threshold or risk score `>= 80`
- otherwise `sev4`

Pseudocode:

```text
if backlog_depth < 10000 or risk_score <= 70:
  no incident
ratio = backlog_depth / 10000
severity = sev4
if ratio >= 10 or risk_score >= 95: severity = sev1
else if ratio >= 5 or risk_score >= 90: severity = sev2
else if ratio >= 2 or risk_score >= 80: severity = sev3
confidence = min(0.99, 0.7 + min(ratio,10)/20 + risk_score/200)
```

### RetryStormDetector

Default trigger condition:

- retry rate `>= 0.30`

Severity mapping:

- `sev1` at `>= 0.75`
- `sev2` at `>= 0.50`
- `sev3` at `>= 0.40`
- otherwise `sev4`

### StalledQueueDetector

Default trigger condition:

- queue status is `stalled`
- or backlog depth `>= 1000` and drain ETA `>= 3600` seconds

Severity mapping promotes if backlog or drain time grows significantly.

### HeartbeatGapDetector

Default trigger condition:

- last heartbeat gap `> 5m`
- if heartbeat timestamp is missing, it counts as above threshold

Severity mapping:

- `sev1` at `>= 6x` threshold
- `sev2` at `>= 3x` threshold
- otherwise `sev3`

### DeadLetterSurgeDetector

Default trigger condition:

- dead-lettered job count `>= 25`

Severity mapping:

- `sev1` at `>= 4x` threshold
- `sev2` at `>= 2x` threshold
- otherwise `sev3`

If a `JobStore` is available, the detector counts jobs with status `dead_lettered`. Otherwise it falls back to queue metadata keys such as `dead_lettered_count`.

## Incident payload shape

Each detector creates `domain.Incident` values with:

- `inc_type`
- `severity`
- `status`
- `queue_ids`
- `first_seen_at`
- `findings`

Each finding includes:

- `summary`
- `confidence`
- `evidence_refs`

Example:

```json
{
  "id": "inc_retry_storm_1746201600000000000",
  "workspace_id": "demo-celery",
  "inc_type": "retry_storm",
  "severity": "sev3",
  "status": "active",
  "queue_ids": ["demo-celery:celery:default"],
  "first_seen_at": "2025-05-02T16:00:00Z",
  "resolved_at": "0001-01-01T00:00:00Z",
  "findings": [
    {
      "summary": "Queue celery retry rate is 35%",
      "confidence": 0.825,
      "evidence_refs": [
        "queue:demo-celery:celery:default",
        "metric:retry_rate:0.3500",
        "metric:backlog_depth:16"
      ]
    }
  ]
}
```

## Runtime intervals

The default server runs the engine every `10s`. It then registers additional tuned detectors:

- backlog threshold `15`
- retry threshold `0.25`
- stalled thresholds `15` backlog and `60` seconds drain ETA
- heartbeat threshold `45s`
- dead-letter threshold `5`

That tuning makes the local demo environment visibly generate incidents.
