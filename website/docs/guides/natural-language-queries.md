---
title: Natural Language Queries
sidebar_position: 8
---

# Natural Language Queries

WorkerGraph includes a built-in natural language query (NLQ) engine that converts conversational text into structured API calls. This allows operators to ask questions about system health in plain English instead of constructing manual API requests.

## API Endpoints

### Query endpoint

```
POST /v1/query
Content-Type: application/json

{
  "query": "show degraded queues in production"
}
```

**Response:**

```json
{
  "query": "show degraded queues in production",
  "intent": "production_queues",
  "confidence": 0.65,
  "data": [ ... ],
  "summary": "Found 3 production queue(s) matching criteria",
  "parsed_at": "2026-01-15T10:30:00Z"
}
```

### Suggestions endpoint

```
GET /v1/query/suggestions?prefix=show
```

Returns autocomplete suggestions matching the given prefix. If no prefix is provided, all available suggestions are returned.

## Supported Query Patterns

The NLQ engine recognizes the following intents based on keyword matching:

| Intent | Keywords | Description |
| --- | --- | --- |
| `list_degraded_queues` | degraded, unhealthy, failing | List queues in degraded state |
| `list_stalled_queues` | stalled, stuck | List queues in stalled state |
| `list_incidents` | incident, alert | List active incidents |
| `retry_rate` | retry rate, retry | Show queues with non-zero retry rates |
| `backlog_status` | backlog, depth, queue size | Show queues with non-empty backlogs |
| `worker_status` | worker, offline, down | Show worker status counts |
| `queue_status` | queue, status, health | Show queue status breakdown |
| `high_risk_queues` | risk, score, risky | List queues with risk score ≥ 70 |
| `critical_incidents` | sev1, critical, p1 | List SEV1 incidents |
| `system_summary` | summary, overview, dashboard | System-wide summary |
| `production_queues` | production, prod, environment | Production queue status |
| `dead_letter_queues` | dead letter, dlq, dead_letter | Queues with dead-lettered messages |
| `capacity_status` | capacity, throughput, drain | Capacity and throughput overview |

## Compound Queries

The NLQ engine supports compound filters for production queue queries. You can combine environment, status, and threshold filters in a single query:

```
show degraded queues in production with retry rate above 20%
```

This filters production queues to only those that are degraded **and** have a retry rate above 20%.

## Example Queries

```text
show degraded queues
incidents in the last hour
what's the retry rate?
worker status
show high risk queues
system summary
dead letter queues
capacity and throughput overview
```

## Response Fields

| Field | Type | Description |
| --- | --- | --- |
| `query` | string | The original query text. |
| `intent` | string | The detected intent (e.g. `list_degraded_queues`). |
| `confidence` | float | Confidence score between 0 and 1. Higher values indicate a stronger keyword match. |
| `data` | any | Structured result data (queues, incidents, counts, etc.). |
| `summary` | string | Human-readable summary of the results. |
| `parsed_at` | string (RFC 3339) | When the query was processed. |

## Unknown Queries

If the engine cannot match any intent, it returns an `unknown` intent with a confidence of `0.0` and a summary suggesting valid query patterns.
