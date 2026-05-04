# workergraph

Python SDK for the [WorkerGraph](https://github.com/workergraph/workergraph) observability platform.

## Installation

```bash
pip install workergraph
```

Requires Python 3.9+. No external dependencies — uses only the standard library.

## Quick Start

```python
from workergraph import Client, Config

client = Client(Config(
    server_url="http://localhost:8080",
    api_key="your-api-key",
    workspace_id="my-workspace",
))

# List all queues
queues = client.list_queues()
for queue in queues:
    print(f"{queue.name}: {queue.status}")

# Get a specific queue
queue = client.get_queue("orders")
print(queue.risk_score)

# Check server health
status = client.health()
```

## Configuration

| Option | Type | Default | Description |
|--------|------|---------|-------------|
| `server_url` | `str` | *required* | WorkerGraph server URL |
| `api_key` | `str` | `""` | API key for authentication |
| `workspace_id` | `str` | `""` | Default workspace ID |
| `timeout` | `int` | `10` | Request timeout in seconds |
| `max_retries` | `int` | `3` | Max retry attempts for failed requests |
| `retry_delay` | `float` | `1.0` | Base delay between retries in seconds |

## API Reference

### `list_queues(status="", limit=0, offset=0) -> PaginatedResponse`

List queues with optional filters. Returns a `PaginatedResponse` of `Queue` objects.

```python
queues = client.list_queues(status="degraded", limit=10)
```

### `get_queue(queue_id) -> Queue`

Get a single queue by ID. Returns a `Queue`.

```python
queue = client.get_queue("orders")
```

### `list_incidents(status="", severity="", limit=0) -> PaginatedResponse`

List incidents with optional filters. Returns a `PaginatedResponse` of `Incident` objects.

```python
incidents = client.list_incidents(status="open", severity="critical")
```

### `get_incident(incident_id) -> Incident`

Get a single incident by ID. Returns an `Incident`.

```python
incident = client.get_incident("inc-123")
```

### `list_incident_clusters() -> PaginatedResponse`

List correlated incident clusters.

```python
clusters = client.list_incident_clusters()
```

### `create_deployment(service, sha, environment="", source="python-sdk") -> dict`

Record a deployment event.

```python
client.create_deployment(
    service="payments-api",
    sha="abc123",
    environment="production",
)
```

### `list_slos() -> PaginatedResponse`

List all SLO definitions.

```python
slos = client.list_slos()
```

### `create_slo(name, queue_id, metric, target, window="7d") -> dict`

Create a new SLO.

```python
client.create_slo(
    name="Orders P95 Latency",
    queue_id="orders",
    metric="latency_p95",
    target=500,
    window="7d",
)
```

### `health() -> dict`

Check server health status.

```python
status = client.health()
```

## Models

| Model | Fields |
|-------|--------|
| `Queue` | `id`, `name`, `status`, `risk_score`, `backlog_depth`, `retry_rate`, `technology`, `environment` |
| `Incident` | `id`, `inc_type`, `severity`, `status`, `queue_ids`, `fingerprint`, `cluster_id` |
| `SLO` | `id`, `name`, `queue_id`, `metric`, `target`, `window` |
| `Deployment` | `id`, `service`, `sha`, `environment` |
| `PaginatedResponse` | `data` (list), `total` (int) |
| `Config` | `server_url`, `api_key`, `workspace_id`, `timeout`, `max_retries`, `retry_delay` |

## Error Handling

The SDK raises `WorkerGraphError` for API errors. Client errors (4xx) are raised immediately; server errors (5xx) are retried automatically.

```python
from workergraph.client import WorkerGraphError

try:
    client.get_queue("missing")
except WorkerGraphError as e:
    print(f"API error ({e.status_code}): {e}")
```

## Resources

- 📖 [Documentation](https://workergraph.dev)
- 📡 [REST API Reference](https://workergraph.dev/docs/api-reference/rest-api)
- 📝 [Changelog](https://github.com/workergraph/workergraph/blob/main/CHANGELOG.md)
- 🤝 [Contributing](https://github.com/workergraph/workergraph/blob/main/CONTRIBUTING.md)

## License

Apache-2.0
