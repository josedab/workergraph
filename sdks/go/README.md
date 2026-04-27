# WorkerGraph Go SDK

Go SDK for the [WorkerGraph](https://github.com/workergraph/workergraph) observability platform.

## Installation

```bash
go get github.com/workergraph/workergraph/sdks/go
```

## Quick Start

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"

    wg "github.com/workergraph/workergraph/sdks/go"
)

func main() {
    client, err := wg.NewClient(wg.Config{
        ServerURL:   "http://localhost:8080",
        APIKey:      "your-api-key",
        WorkspaceID: "my-workspace",
    })
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    // Emit a telemetry event
    err = client.EmitEvent(context.Background(), wg.Event{
        Type:    "job.completed",
        QueueID: "orders",
        JobID:   "job-42",
        Status:  "success",
    })
    if err != nil {
        log.Fatal(err)
    }

    // Register a queue
    err = client.RegisterQueue(context.Background(), wg.QueueRegistration{
        ID:          "orders",
        Name:        "Orders Queue",
        Technology:  "sidekiq",
        Environment: "production",
    })
    if err != nil {
        log.Fatal(err)
    }

    fmt.Println("Events emitted and queue registered")
}
```

## Configuration

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `ServerURL` | `string` | *required* | WorkerGraph server URL |
| `APIKey` | `string` | `""` | API key for authentication |
| `WorkspaceID` | `string` | `""` | Default workspace ID |
| `BatchSize` | `int` | `100` | Events buffered before auto-flush |
| `FlushInterval` | `time.Duration` | `5s` | Max time between flushes |
| `Timeout` | `time.Duration` | `10s` | HTTP request timeout |

## API Reference

### `NewClient(cfg Config) (*Client, error)`

Creates a new SDK client. Returns an error if `ServerURL` is empty.

### `EmitEvent(ctx context.Context, event Event) error`

Queues a telemetry event for batched delivery. Events are flushed automatically when `BatchSize` is reached or `FlushInterval` elapses.

```go
client.EmitEvent(ctx, wg.Event{
    Type:     "job.enqueued",
    QueueID:  "emails",
    JobID:    "job-99",
    Metadata: map[string]interface{}{"priority": "high"},
})
```

### `RegisterQueue(ctx context.Context, reg QueueRegistration) error`

Registers a queue with the WorkerGraph server for discovery and monitoring.

```go
client.RegisterQueue(ctx, wg.QueueRegistration{
    ID:          "emails",
    Name:        "Email Queue",
    Technology:  "bullmq",
    Environment: "staging",
})
```

### `SubscribeRemediation(actionType string, cb RemediationCallback)`

Registers a callback invoked when the server issues a remediation action.

```go
client.SubscribeRemediation("pause_queue", func(action, target string, params map[string]interface{}) error {
    log.Printf("Pausing queue %s", target)
    return nil
})
```

### `Flush() error`

Sends all buffered events to the server immediately.

### `Close() error`

Flushes remaining events and stops the client. After `Close()`, `EmitEvent` returns an error.

### `BufferLen() int`

Returns the number of events currently buffered.

## Types

### `Event`

```go
type Event struct {
    Type       string
    QueueID    string
    JobID      string
    WorkerID   string
    Status     string
    Metadata   map[string]interface{}
    OccurredAt time.Time
}
```

### `QueueRegistration`

```go
type QueueRegistration struct {
    ID          string
    Name        string
    Technology  string
    Environment string
}
```

### `RemediationCallback`

```go
type RemediationCallback func(action string, target string, params map[string]interface{}) error
```

## Resources

- 📖 [Documentation](https://workergraph.dev)
- 📡 [REST API Reference](https://workergraph.dev/docs/api-reference/rest-api)
- 📝 [Changelog](https://github.com/workergraph/workergraph/blob/main/CHANGELOG.md)
- 🤝 [Contributing](https://github.com/workergraph/workergraph/blob/main/CONTRIBUTING.md)

## License

Apache-2.0
