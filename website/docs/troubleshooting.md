---
id: troubleshooting
title: Troubleshooting
sidebar_position: 9
---

# Troubleshooting

## The API is not reachable

Check the server first:

```bash
curl http://localhost:8080/health
```

If that fails, restart the server or Docker Compose stack.

## The dashboard is blank

Verify the dashboard points to the correct API:

```bash
echo $NEXT_PUBLIC_API_URL
```

Then confirm the API returns queue data:

```bash
curl http://localhost:8080/v1/queues
```

## I do not see any incidents

The demo runtime only creates incidents when thresholds are crossed. Wait for the adapters and detector loop to run, then check again:

```bash
curl http://localhost:8080/v1/incidents
```

## GraphQL returns errors

Make sure you are using camelCase field names such as `riskScore`, `queueID`, and `firstSeenAt`.

## FAQ

### Does WorkerGraph mutate queue systems?

No. The current OSS runtime is read-focused. Remediation planning exists, but action execution is not automatic.

### Does `/mcp` support tool calling over HTTP?

No. Tool calling is currently implemented through stdio JSON-RPC. `/mcp` returns a snapshot payload.

### Can I register adapters dynamically?

Not yet. `POST /v1/adapters/register` currently returns a pending placeholder response.

## Limits and quotas

The following hard limits apply across the system:

| Limit | Value | Source | Description |
| --- | --- | --- | --- |
| GraphQL query depth | 10 | `internal/api/graphql/graphql.go` | Maximum nesting depth of GraphQL selection sets |
| GraphQL list cap | 500 | `internal/api/graphql/graphql.go` | Maximum items returned by any GraphQL list resolver |
| GraphQL request body | 1 MB | `internal/api/graphql/graphql.go` | Maximum request body size for GraphQL queries |
| Audit log entries | 10,000 | `internal/store/memory/audit_store.go` | Maximum entries in the in-memory audit log (oldest discarded first) |
| Rate limit cleanup | 5 min | `internal/middleware/middleware.go` | Interval for purging stale per-IP rate-limit buckets |
