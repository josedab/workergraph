---
title: Writing Custom Detectors
sidebar_position: 5
---

# Writing Custom Detectors

Custom detectors let you teach WorkerGraph about your own operational heuristics.

## Detector interface

```go
package detect

import (
    "context"

    "github.com/workergraph/workergraph/internal/domain"
)

type Detector interface {
    Name() string
    Detect(ctx context.Context, snapshot *Snapshot) ([]domain.Incident, error)
}
```

## Minimal detector example

```go
package detect

import (
    "context"
    "fmt"
    "time"

    "github.com/workergraph/workergraph/internal/domain"
)

type HighOccupancyDetector struct {
    threshold float64
}

func NewHighOccupancyDetector(threshold float64) *HighOccupancyDetector {
    if threshold <= 0 {
        threshold = 0.9
    }
    return &HighOccupancyDetector{threshold: threshold}
}

func (d *HighOccupancyDetector) Name() string { return "high_worker_occupancy" }

func (d *HighOccupancyDetector) Detect(_ context.Context, snapshot *Snapshot) ([]domain.Incident, error) {
    now := time.Now().UTC()
    incidents := make([]domain.Incident, 0)

    for _, worker := range snapshot.Workers {
        if worker.Occupancy < d.threshold {
            continue
        }
        incidents = append(incidents, domain.Incident{
            ID:          fmt.Sprintf("inc_high_occupancy_%d", now.UnixNano()),
            WorkspaceID: worker.WorkspaceID,
            IncType:     domain.IncidentTypeDependencyFailure,
            Severity:    domain.IncidentSeveritySEV3,
            Status:      domain.IncidentStatusActive,
            FirstSeenAt: now,
            Findings: []domain.Finding{{
                Summary:      fmt.Sprintf("Worker %s occupancy is %.0f%%", worker.ID, worker.Occupancy*100),
                Confidence:   0.9,
                EvidenceRefs: []string{fmt.Sprintf("worker:%s", worker.ID)},
            }},
        })
    }

    return incidents, nil
}
```

## Registering the detector

```go
engine := detect.NewEngine(queueStore, workerStore, incidentStore, time.Minute)
engine.Register(NewHighOccupancyDetector(0.9))
```

## Guidelines

A good detector is:

- deterministic
- explainable
- evidence-based
- conservative about severity
- easy to tune with thresholds

## What to include in findings

Always include:

- a short summary
- a confidence score
- evidence references such as `queue:<id>` or `worker:<id>`
