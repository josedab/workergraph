# WorkerGraph Ruby SDK

Ruby SDK for the [WorkerGraph](https://github.com/workergraph/workergraph) observability platform.

## Installation

Add to your Gemfile:

```ruby
gem "workergraph"
```

Then run:

```bash
bundle install
```

Or install directly:

```bash
gem install workergraph
```

Requires Ruby 3.0+. No external dependencies — uses only the standard library.

## Quick Start

```ruby
require "workergraph"

config = WorkerGraph::Config.new(
  server_url: "http://localhost:8080",
  api_key: "your-api-key",
  workspace_id: "my-workspace"
)
client = WorkerGraph::Client.new(config)

# List all queues
queues = client.list_queues
queues.each { |q| puts "#{q.name}: #{q.status}" }

# Get a specific queue
queue = client.get_queue("orders")
puts queue.risk_score

# Check server health
status = client.health
```

## Configuration

| Option | Type | Default | Description |
|--------|------|---------|-------------|
| `server_url` | `String` | *required* | WorkerGraph server URL |
| `api_key` | `String` | `""` | API key for authentication |
| `workspace_id` | `String` | `""` | Default workspace ID |
| `timeout` | `Integer` | `10` | Request timeout in seconds |
| `max_retries` | `Integer` | `3` | Max retry attempts for failed requests |
| `retry_delay` | `Float` | `1.0` | Base delay between retries in seconds |

## API Reference

### `list_queues(status: nil, limit: nil, offset: nil)`

List queues with optional filters. Returns a `PaginatedResponse` of `Queue` structs.

```ruby
queues = client.list_queues(status: "degraded", limit: 10)
```

### `get_queue(queue_id)`

Get a single queue by ID. Returns a `Queue`.

```ruby
queue = client.get_queue("orders")
```

### `list_incidents(status: nil, severity: nil, limit: nil)`

List incidents with optional filters. Returns a `PaginatedResponse` of `Incident` structs.

```ruby
incidents = client.list_incidents(status: "open", severity: "critical")
```

### `list_incident_clusters`

List correlated incident clusters.

```ruby
clusters = client.list_incident_clusters
```

### `create_deployment(service:, sha:, environment: "", source: "ruby-sdk")`

Record a deployment event.

```ruby
client.create_deployment(
  service: "payments-api",
  sha: "abc123",
  environment: "production"
)
```

### `list_slos`

List all SLO definitions.

```ruby
slos = client.list_slos
```

### `create_slo(name:, queue_id:, metric:, target:, window: "7d")`

Create a new SLO.

```ruby
client.create_slo(
  name: "Orders P95 Latency",
  queue_id: "orders",
  metric: "latency_p95",
  target: 500,
  window: "7d"
)
```

### `health`

Check server health status.

```ruby
status = client.health
```

## Error Handling

The SDK raises `WorkerGraph::APIError` for API errors. Client errors (4xx) are raised immediately; server errors (5xx) are retried automatically.

```ruby
begin
  client.get_queue("missing")
rescue WorkerGraph::APIError => e
  puts "API error (#{e.status_code}): #{e.message}"
end
```

## Resources

- 📖 [Documentation](https://workergraph.dev)
- 📡 [REST API Reference](https://workergraph.dev/docs/api-reference/rest-api)
- 📝 [Changelog](https://github.com/workergraph/workergraph/blob/main/CHANGELOG.md)
- 🤝 [Contributing](https://github.com/workergraph/workergraph/blob/main/CONTRIBUTING.md)

## License

Apache-2.0
