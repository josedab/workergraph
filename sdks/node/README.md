# @workergraph/sdk

Node.js/TypeScript SDK for the [WorkerGraph](https://github.com/workergraph/workergraph) observability platform.

## Installation

```bash
npm install @workergraph/sdk
```

## Quick Start

```typescript
import { Client } from "@workergraph/sdk";

const client = new Client({
  serverUrl: "http://localhost:8080",
  apiKey: "your-api-key",
  workspaceId: "my-workspace",
});

// List all queues
const queues = await client.listQueues();
console.log(queues.data);

// Get a specific queue
const queue = await client.getQueue("orders");
console.log(queue.data);

// Check server health
const status = await client.health();
```

## Configuration

| Option | Type | Default | Description |
|--------|------|---------|-------------|
| `serverUrl` | `string` | *required* | WorkerGraph server URL |
| `apiKey` | `string` | `""` | API key for authentication |
| `workspaceId` | `string` | `""` | Default workspace ID |
| `timeout` | `number` | `10000` | Request timeout in milliseconds |
| `maxRetries` | `number` | `3` | Max retry attempts for failed requests |
| `retryDelay` | `number` | `1000` | Base delay between retries in milliseconds |

## API Reference

### `listQueues(params?): Promise<PaginatedResponse<Queue>>`

List queues with optional filters.

```typescript
const queues = await client.listQueues({ status: "degraded", limit: 10, offset: 0 });
```

### `getQueue(queueId): Promise<{ data: Queue }>`

Get a single queue by ID.

```typescript
const queue = await client.getQueue("orders");
```

### `listIncidents(params?): Promise<PaginatedResponse<Incident>>`

List incidents with optional filters.

```typescript
const incidents = await client.listIncidents({ status: "open", severity: "critical", limit: 5 });
```

### `listIncidentClusters(): Promise<PaginatedResponse<any>>`

List correlated incident clusters.

```typescript
const clusters = await client.listIncidentClusters();
```

### `createDeployment(deployment): Promise<{ data: Deployment }>`

Record a deployment event.

```typescript
const result = await client.createDeployment({
  service: "payments-api",
  sha: "abc123",
  environment: "production",
});
```

### `listSLOs(): Promise<PaginatedResponse<SLO>>`

List all SLO definitions.

```typescript
const slos = await client.listSLOs();
```

### `createSLO(slo): Promise<{ data: SLO }>`

Create a new SLO.

```typescript
const slo = await client.createSLO({
  name: "Orders P95 Latency",
  queue_id: "orders",
  metric: "latency_p95",
  target: 500,
  window: "7d",
});
```

### `health(): Promise<any>`

Check server health status.

```typescript
const status = await client.health();
```

## Types

### `Queue`

```typescript
interface Queue {
  id: string;
  name: string;
  status: string;
  risk_score: number;
  backlog_depth: number;
  retry_rate: number;
  technology: string;
  environment: string;
}
```

### `Incident`

```typescript
interface Incident {
  id: string;
  inc_type: string;
  severity: string;
  status: string;
  queue_ids: string[];
  fingerprint: string;
  cluster_id: string;
}
```

### `SLO`

```typescript
interface SLO {
  id: string;
  name: string;
  queue_id: string;
  metric: string;
  target: number;
  window: string;
}
```

### `Deployment`

```typescript
interface Deployment {
  id: string;
  service: string;
  sha: string;
  environment: string;
}
```

### `PaginatedResponse<T>`

```typescript
interface PaginatedResponse<T> {
  data: T[];
  total: number;
}
```

### `WorkerGraphError`

```typescript
class WorkerGraphError extends Error {
  statusCode: number;
  message: string;
}
```

## Error Handling

The SDK throws `WorkerGraphError` for API errors. Client errors (4xx) are thrown immediately; server errors (5xx) are retried automatically.

```typescript
import { WorkerGraphError } from "@workergraph/sdk";

try {
  await client.getQueue("missing");
} catch (err) {
  if (err instanceof WorkerGraphError) {
    console.error(`API error (${err.statusCode}): ${err.message}`);
  }
}
```

## Resources

- 📖 [Documentation](https://workergraph.dev)
- 📡 [REST API Reference](https://workergraph.dev/docs/api-reference/rest-api)
- 📝 [Changelog](https://github.com/workergraph/workergraph/blob/main/CHANGELOG.md)
- 🤝 [Contributing](https://github.com/workergraph/workergraph/blob/main/CONTRIBUTING.md)

## License

Apache-2.0
