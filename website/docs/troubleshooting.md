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

---

## Adapter Connection Failures

### Redis-based adapters (Sidekiq, Celery, BullMQ)

**Symptom**: Adapter shows `unhealthy` in `/health` response.

**Common causes and fixes**:

1. **Wrong Redis address**: Verify `WG_ADAPTERS_SIDEKIQ_REDIS_ADDR` (or equivalent) points to the correct host and port.
2. **Redis authentication**: If your Redis instance requires a password, set `redis_password` in `workergraph.yaml` (no env var override exists for this field).
3. **Network/firewall**: Ensure the WorkerGraph process can reach the Redis port. Test with `redis-cli -h <host> -p <port> ping`.
4. **TLS mismatch**: If Redis requires TLS, set `redis_tls: true` in the adapter config.

### Kubernetes adapter

**Symptom**: `connection refused` or `unauthorized` errors.

**Fixes**:

- Verify `WG_ADAPTERS_KUBERNETES_API_SERVER` is reachable from the WorkerGraph host.
- Ensure `WG_ADAPTERS_KUBERNETES_BEARER_TOKEN` is a valid service account token.
- For local development, set `WG_ADAPTERS_KUBERNETES_INSECURE=true` to skip TLS verification.

### Temporal adapter

**Symptom**: `dial tcp: connection refused` to the Temporal frontend.

**Fixes**:

- Verify `WG_ADAPTERS_TEMPORAL_HOST_PORT` (default `localhost:7233`).
- Ensure the Temporal namespace exists (`WG_ADAPTERS_TEMPORAL_NAMESPACE`).
- For testing without a live Temporal cluster, set `WG_ADAPTERS_TEMPORAL_DEMO_MODE=true`.

### SQS adapter

**Symptom**: `NoCredentialProviders` or `AccessDenied` errors.

**Fixes**:

- Ensure AWS credentials are available via environment variables, `~/.aws/credentials`, or IAM role.
- Set `WG_ADAPTERS_SQS_REGION` to match your queue region.
- For LocalStack, set `WG_ADAPTERS_SQS_ENDPOINT=http://localhost:4566`.

### Kafka adapter

**Symptom**: `dial tcp: connection refused` to broker.

**Fixes**:

- Verify `WG_ADAPTERS_KAFKA_BROKERS` is a comma-separated list of reachable broker addresses.
- Ensure the consumer group ID (`WG_ADAPTERS_KAFKA_GROUP_ID`) is allowed by any ACLs.
- For testing, set `WG_ADAPTERS_KAFKA_DEMO_MODE=true`.

---

## PostgreSQL Migration

:::warning
The PostgreSQL driver is currently a stub — all store operations return `errNotImplemented`. These notes are for future reference when the driver is implemented.
:::

**Common gotchas**:

1. **DSN format**: The DSN must be a valid PostgreSQL connection string:
   ```
   postgres://user:password@host:5432/dbname?sslmode=require
   ```
2. **SSL mode**: Production deployments should use `sslmode=require` or `sslmode=verify-full`.
3. **Schema migrations**: When PostgreSQL support is available, migrations will run automatically on startup. Do not manually modify the schema.
4. **Connection pool exhaustion**: Monitor active connections. The default pool size may need tuning for high-throughput deployments.

---

## Dashboard CORS Issues

**Symptom**: Dashboard shows network errors or blank panels; browser console shows `CORS` errors.

**Fixes**:

1. Ensure `WG_SERVER_CORS_ORIGINS` includes the dashboard's origin (e.g. `http://localhost:3000`):
   ```bash
   WG_SERVER_CORS_ORIGINS=http://localhost:3000
   ```
2. If the dashboard is served from a different port or domain, add that origin.
3. Do not use `*` in production — specify exact origins.
4. Verify `NEXT_PUBLIC_API_URL` on the dashboard matches the server's actual address.
5. When using a reverse proxy, ensure it forwards CORS headers correctly and does not add its own `Access-Control-Allow-Origin`.

---

## MCP Server Connection

**Symptom**: MCP client cannot connect or returns empty responses.

**Debugging steps**:

1. **Verify stdio mode**: The MCP server runs via `workergraph mcp` in stdio mode (JSON-RPC over stdin/stdout). It does not listen on a network port.
2. **Test the MCP endpoint**: The `/mcp` HTTP endpoint returns a snapshot payload — it does not support tool calling:
   ```bash
   curl http://localhost:8080/mcp
   ```
3. **Client configuration**: Ensure your MCP client is configured to launch the CLI binary, not connect to an HTTP endpoint:
   ```json
   {
     "command": "./bin/workergraph",
     "args": ["mcp"]
   }
   ```
4. **Debug logging**: Run with `--debug` for verbose MCP protocol output:
   ```bash
   ./bin/workergraph mcp --debug
   ```
5. **Common error**: `tool calling is not supported over HTTP` — this is expected. Use stdio mode for tool-based interactions.
