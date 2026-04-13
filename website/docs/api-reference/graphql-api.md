---
title: GraphQL API
sidebar_position: 2
---

# GraphQL API

WorkerGraph exposes GraphQL at `/graphql` with GraphiQL enabled.

## Endpoint

```text
http://localhost:8080/graphql
```

## Available root queries

- `queues(environment, status, riskLevel)`
- `queue(id)`
- `jobs(queueID, status)`
- `job(id)`
- `workers(poolID, status)`
- `incidents(status, severity)`
- `policies`

## Queue query

```graphql
query {
  queues(environment: "prod", status: "healthy", riskLevel: "high") {
    id
    name
    technology
    status
    riskScore
    backlogDepth
    retryRate
    drainETASeconds
    ownerID
  }
}
```

## Queue detail with nested owner and workers

```graphql
query {
  queue(id: "queue-1") {
    id
    ownerID
    owner {
      id
      teamName
      slackChannel
    }
    workers {
      id
      poolID
      technology
      status
      occupancy
    }
  }
}
```

## Job query with attempts

```graphql
query {
  job(id: "job-1") {
    id
    queueID
    status
    correlationID
    payloadClassification
    attempts {
      id
      jobID
      workerID
      number
      status
      failureReason
    }
  }
}
```

## Incident and policy query

```graphql
query {
  incidents(status: "active", severity: "sev2") {
    id
    type
    severity
    status
    queueIDs
    firstSeenAt
  }
  policies {
    id
    actionType
    scope
    approvalMode
  }
}
```

## Example HTTP request

```bash
curl http://localhost:8080/graphql \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ workers(status:\"busy\") { id poolID status occupancy } }"}'
```

## Example response

```json
{
  "data": {
    "workers": [
      {
        "id": "worker-1",
        "poolID": "pool-1",
        "status": "busy",
        "occupancy": 0.82
      }
    ]
  }
}
```

## Field naming

The GraphQL API uses camelCase field names, even though the REST API uses snake_case JSON keys.

Examples:

- REST `risk_score` -> GraphQL `riskScore`
- REST `queue_id` -> GraphQL `queueID`
- REST `first_seen_at` -> GraphQL `firstSeenAt`
