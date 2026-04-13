---
title: Writing Custom Adapters
sidebar_position: 4
---

# Writing Custom Adapters

A custom adapter is the right choice when WorkerGraph needs to ingest a worker system that is not covered by the built-in adapters.

## Step 1: Implement the interface

```go
package myadapter

import (
    "context"
    "time"

    "github.com/workergraph/workergraph/internal/adapter"
    "github.com/workergraph/workergraph/internal/domain"
)

type Adapter struct{}

func (a *Adapter) Name() string { return "my-adapter" }
func (a *Adapter) Kind() string { return string(domain.TechnologyGeneric) }

func (a *Adapter) Poll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
    now := time.Now().UTC()
    return []domain.Envelope{
        {
            EventID:     "my-adapter-queue-1",
            WorkspaceID: "demo",
            Source: domain.SourceInfo{
                Technology:     domain.TechnologyGeneric,
                AdapterVersion: "v1",
                Cluster:        "local",
            },
            EntityType: "queue",
            EntityID:   "demo:queue:critical",
            EventType:  "queue.snapshot",
            OccurredAt: now,
            Normalized: domain.NormalizedData{
                QueueID: "demo:queue:critical",
                Status:  string(domain.QueueStatusDegraded),
            },
            SourceMetadata: map[string]interface{}{
                "name":              "critical",
                "environment":       "prod",
                "risk_score":        87.0,
                "backlog_depth":     3200,
                "retry_rate":        0.18,
                "drain_eta_seconds": 240,
                "owner_id":          "platform",
            },
        },
    }, nil
}

func (a *Adapter) Stream(ctx context.Context, sink chan<- domain.Envelope) error {
    go func() {
        ticker := time.NewTicker(15 * time.Second)
        defer ticker.Stop()
        var since time.Time
        for {
            events, err := a.Poll(ctx, since)
            since = time.Now().UTC()
            if err == nil {
                for _, event := range events {
                    select {
                    case <-ctx.Done():
                        return
                    case sink <- event:
                    }
                }
            }
            select {
            case <-ctx.Done():
                return
            case <-ticker.C:
            }
        }
    }()
    return nil
}

func (a *Adapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
    select {
    case <-ctx.Done():
        return adapter.HealthStatus{}, ctx.Err()
    default:
    }
    return adapter.HealthStatus{Healthy: true, Message: "my adapter healthy", LastCheckAt: time.Now().UTC()}, nil
}
```

## Step 2: Register it

Add it to server startup in `internal/server/buildAdapters` or register it in your own embedding runtime:

```go
registry := adapter.NewRegistry()
if err := registry.Register(&myadapter.Adapter{}); err != nil {
    panic(err)
}
```

## Step 3: Emit stable identities

Use deterministic IDs whenever possible.

Good examples:

- `prod:payments:default`
- `prod:payments:job-12345`
- `prod:payments:worker-2`

## Step 4: Include enough metadata

Adapters are most useful when they emit:

- queue name
- environment
- risk and backlog metrics
- retry rate
- worker pool id
- correlation ids
- payload classification
- failure reason

## Step 5: Test it

At minimum, test:

- `Name()` and `Kind()`
- `Health()`
- emitted envelopes from `Poll()`
- mapping coverage for queue, job, attempt, and worker events
