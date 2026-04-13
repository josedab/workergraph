---
slug: building-operational-graph-go
title: "Building an Operational Graph for Worker Infrastructure in Go"
authors:
  - name: WorkerGraph Team
    title: Maintainers
tags: [go, architecture, operational-graph, technical]
description: "How we designed WorkerGraph's architecture: adapter interfaces, normalization pipeline, detection engine, and why Go was the right choice."
---

Worker infrastructure has an annoying habit of spanning three kinds of complexity at once.

The runtime is heterogeneous. The signals are messy. The incidents are relational.

That combination is why we built WorkerGraph around an operational graph instead of another worker dashboard. We wanted a system that could ingest events from Sidekiq, Celery, BullMQ, and eventually stranger in-house setups, normalize them into a stable model, detect queue-specific failure patterns, and expose the result to humans and agents without translating the same concepts over and over.

Go turned out to be a good fit for that job. Not because Go is magical. It is not. It is because WorkerGraph needs a small, explicit, concurrent service that speaks HTTP, JSON, GraphQL, JSON-RPC, and a few queue backends without turning into a framework science project.

This post walks through the current architecture using the real code in the repository: adapters, envelopes, normalization, entity relationships, detectors, and the API surface that sits on top.

## Why Go was the right compromise

We wanted a single binary, straightforward concurrency, predictable runtime behavior, and an easy path to shipping infrastructure software that operators can understand. Go gives us those defaults.

It also imposes discipline. Interfaces stay small. JSON handling is boring. The standard library is good enough for a lot of the plumbing. Shipping one process that polls adapters, normalizes events, runs detectors, and serves APIs feels natural in Go.

There are costs. The code is more explicit than a Python prototype would be. GraphQL requires more boilerplate than we would like. Generic data wrangling is less fluid than in a dynamic language. We accepted those tradeoffs because the operational surface matters more than cleverness.

## The adapter contract stays intentionally narrow

The system starts with adapters. They are the boundary between queue-specific reality and WorkerGraph’s normalized model.

The core interface is small on purpose:

```go
type Adapter interface {
Name() string
Kind() string
Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error)
Stream(ctx context.Context, sink chan<- domain.Envelope) error
Health(ctx context.Context) (HealthStatus, error)
}
```

A few things are doing real work here.

`Name()` and `Kind()` keep adapter identity explicit. `Poll()` supports incremental collection, which is practical for systems where event streaming is awkward or unavailable. `Stream()` keeps the door open for backends that can push. `Health()` makes adapters observable in their own right, which matters when the ingestion layer fails before the queue layer does.

This is not a giant plugin framework. That is deliberate.

We wanted the interface to be stable enough that each adapter can focus on extracting queue/job/worker events, not on re-implementing orchestration. The `Registry` in the same package handles registration, list operations, and health fan-out. That keeps adapter lifecycle concerns out of the domain model.

There is a tradeoff here: supporting both `Poll()` and `Stream()` broadens the surface a bit. Some adapters will only ever use one mode well. We are okay with that. Worker infrastructure is not uniform, and pretending otherwise would only move complexity into hidden places.

## The envelope is the lingua franca

Every adapter emits the same domain envelope:

```go
type Envelope struct {
EventID        string                 `json:"event_id"`
WorkspaceID    string                 `json:"workspace_id"`
Source         SourceInfo             `json:"source"`
EntityType     string                 `json:"entity_type"`
EntityID       string                 `json:"entity_id"`
EventType      string                 `json:"event_type"`
OccurredAt     time.Time              `json:"occurred_at"`
Normalized     NormalizedData         `json:"normalized"`
SourceMetadata map[string]interface{} `json:"source_metadata"`
}
```

We like this structure because it separates three concerns cleanly:

1. **Event identity and timing** via `EventID`, `OccurredAt`, and `WorkspaceID`.
2. **Operational normalization** via `EntityType`, `EntityID`, and the `Normalized` block.
3. **Source-specific detail** via `Source` and `SourceMetadata`.

The important architectural choice is that we do not try to flatten everything into generic metrics at ingestion time. That approach throws away too much context too early. Instead, the envelope keeps enough source information around to support better normalization decisions later.

There is one honest downside: `EntityType` and `EventType` are still stringly typed. That keeps adapters flexible, but it also means we rely on careful conventions and parsing logic downstream. If we decide the set of entity/event types is stable enough, we may harden that part of the model further.

## Normalization is where the architecture earns its keep

Adapters are about extraction. Normalization is about making queue operations queryable.

The server wires the flow together like this:

```go
eventBus := bus.New(256)
normalizer := normalize.New(queues, jobs, attempts, workers)
subscription := eventBus.Subscribe()
go func() {
for {
select {
case <-ctx.Done():
return
case envelope, ok := <-subscription:
if !ok {
return
}
if err := normalizer.Process(ctx, envelope); err != nil && !errors.Is(err, context.Canceled) {
logger.Error("failed to normalize envelope", "event_id", envelope.EventID, "event_type", envelope.EventType, "error", err)
}
}
}
}()
```

That is a compact pipeline:

**adapter -> event bus -> normalizer -> store**

The `Normalizer` itself uses a switch on entity type and writes into entity-specific stores:

```go
func (n *Normalizer) Process(ctx context.Context, envelope domain.Envelope) error {
switch envelope.EntityType {
case "queue":
if n.queues == nil {
return fmt.Errorf("normalize: queue store is nil")
}
return n.processQueue(ctx, envelope)
case "job":
if n.jobs == nil {
return fmt.Errorf("normalize: job store is nil")
}
return n.processJob(ctx, envelope)
case "attempt":
if n.attempts == nil {
return fmt.Errorf("normalize: attempt store is nil")
}
return n.processAttempt(ctx, envelope)
case "worker":
if n.workers == nil {
return fmt.Errorf("normalize: worker store is nil")
}
return n.processWorker(ctx, envelope)
default:
return nil
}
}
```

We chose a direct approach instead of a generic reflection-heavy mapper. The code is slightly longer. It is also easier to reason about when a real event arrives malformed at 3 a.m.

The queue path shows the style clearly:

```go
queue := domain.Queue{
ID:              firstString(envelope.EntityID, envelope.Normalized.QueueID),
WorkspaceID:     firstString(envelope.WorkspaceID, existing.WorkspaceID),
Name:            firstString(stringMeta(envelope.SourceMetadata, "name", "queue_name", "queue"), existing.Name, envelope.EntityID),
Technology:      firstTechnology(envelope.Source.Technology, existing.Technology),
Environment:     firstString(stringMeta(envelope.SourceMetadata, "environment", "env"), existing.Environment, envelope.Source.Cluster),
Status:          parseQueueStatus(firstString(envelope.Normalized.Status, stringMeta(envelope.SourceMetadata, "status"), string(existing.Status))),
RiskScore:       firstFloat(floatMeta(envelope.SourceMetadata, "risk_score"), existing.RiskScore),
BacklogDepth:    firstInt(intMeta(envelope.SourceMetadata, "backlog_depth"), existing.BacklogDepth),
RetryRate:       firstFloat(floatMeta(envelope.SourceMetadata, "retry_rate"), existing.RetryRate),
DrainETASeconds: firstInt(intMeta(envelope.SourceMetadata, "drain_eta_seconds"), existing.DrainETASeconds),
OwnerID:         firstString(stringMeta(envelope.SourceMetadata, "owner_id"), existing.OwnerID),
PolicyIDs:       firstStringSlice(stringSliceMeta(envelope.SourceMetadata, "policy_ids"), existing.PolicyIDs),
}
```

This is where WorkerGraph stops being a collector and becomes a model.

A Sidekiq event can call the queue name one thing. A BullMQ payload can call it another. A custom adapter can stick richer context into metadata. The normalizer merges that into one queue object with meaningful operational fields.

The tradeoffs are worth stating out loud.

- The helper pattern (`firstString`, `firstFloat`, `firstInt`) keeps code readable, but it means zero values can be ambiguous. Sometimes `0` means “unset.” Sometimes it means “real measured zero.”
- The parser functions are explicit and resilient, but they require constant maintenance as new statuses appear.
- Unknown entity types are ignored right now. That is pragmatic during development, though production systems may eventually want stricter handling.

## The “graph” is in the entity relationships

We call WorkerGraph an operational graph because the domain model is built around connected operational entities rather than isolated records.

The relationships are encoded in the entities themselves:

```go
type Job struct {
ID          string    `json:"id"`
WorkspaceID string    `json:"workspace_id"`
QueueID     string    `json:"queue_id"`
JobType     string    `json:"job_type"`
Status      JobStatus `json:"status"`
}

type Attempt struct {
ID          string        `json:"id"`
WorkspaceID string        `json:"workspace_id"`
JobID       string        `json:"job_id"`
WorkerID    string        `json:"worker_id"`
Number      int           `json:"number"`
Status      AttemptStatus `json:"status"`
}

type Worker struct {
ID          string       `json:"id"`
WorkspaceID string       `json:"workspace_id"`
PoolID      string       `json:"pool_id"`
Technology  Technology   `json:"technology"`
Status      WorkerStatus `json:"status"`
}
```

That might look ordinary, but it is the foundation of the product. Queue incidents are rarely about a single metric. They are about connected state across queue, job, attempt, worker, pool, dependency, owner, incident, and policy.

The API layer reinforces those edges. In GraphQL, for example, queues resolve owners and workers, while jobs resolve attempts:

```go
"owner":   {Type: ownerType, Resolve: s.resolveQueueOwner},
"workers": {Type: gql.NewList(workerType), Resolve: s.resolveQueueWorkers},
...
"attempts": {Type: gql.NewList(attemptType), Resolve: s.resolveJobAttempts},
```

That is the graph. Not a flashy graph database pitch. Just explicit operational relationships exposed consistently.

An honest note: we are not storing this in a dedicated graph database today. The current implementation uses memory-backed stores and relationship resolution by IDs. That is simpler, easier to test, and sufficient for the current product stage. If scale or traversal complexity demands a different storage model later, we have a clean domain layer to build from.

## Detection is heuristic by design

Once the entities are normalized, the detection engine can reason over a snapshot of the system.

The server registers detectors like this:

```go
engine := detect.NewEngine(queues, workers, incidents, 10*time.Second)
engine.Register(detect.NewBacklogGrowthDetector(15))
engine.Register(detect.NewRetryStormDetector(0.25))
engine.Register(detect.NewStalledQueueDetector(15, 60))
engine.Register(detect.NewHeartbeatGapDetector(45 * time.Second))
engine.Register(detect.NewDeadLetterSurgeDetector(nil, 5))
```

We prefer detectors that are legible.

The retry storm detector maps retry rate to severity and confidence:

```go
confidence := math.Min(0.99, 0.65+(queue.RetryRate/2))
findings := []domain.Finding{{
Summary:      fmt.Sprintf("Queue %s retry rate is %.0f%%", queueLabel(queue), queue.RetryRate*100),
Confidence:   confidence,
EvidenceRefs: []string{fmt.Sprintf("queue:%s", queue.ID), fmt.Sprintf("metric:retry_rate:%.4f", queue.RetryRate), fmt.Sprintf("metric:backlog_depth:%d", queue.BacklogDepth)},
}}
```

The backlog detector does something similar with backlog size and risk score:

```go
confidence := math.Min(0.99, 0.7+(math.Min(ratio, 10)/20)+(queue.RiskScore/200))
findings := []domain.Finding{{
Summary:      fmt.Sprintf("Queue %s backlog depth is %d with risk score %.0f", queueLabel(queue), queue.BacklogDepth, queue.RiskScore),
Confidence:   confidence,
EvidenceRefs: []string{fmt.Sprintf("queue:%s", queue.ID), fmt.Sprintf("metric:backlog_depth:%d", queue.BacklogDepth), fmt.Sprintf("metric:risk_score:%.2f", queue.RiskScore)},
}}
```

We like this approach for three reasons.

First, it is operationally transparent. Engineers can inspect why an incident was produced.

Second, it is adjustable. Thresholds are arguments, not buried in a black box.

Third, it creates incident records with evidence, not just alerts with strings.

The downside is obvious: heuristics are not universal truth. A `0.25` retry threshold or a backlog threshold of `15` may be perfect for a demo and wrong for a large production environment. That is okay. We would rather start with explicit detectors that can be tuned than jump straight to opaque anomaly detection and lose trust.

## The API surface reflects three distinct consumers

WorkerGraph exposes REST, GraphQL, and MCP because those surfaces serve different operational jobs.

The HTTP server mounts them together:

```go
restHandler := rest.NewHandler(queues, jobs, attempts, workers, pools, incidents, policies, remediations, deployments, owners, audit, graph, registry)
restRouter := rest.NewRouter(restHandler, cfg.Server.CORSOrigins)
graphqlServer := graphqlapi.NewServer(queues, jobs, attempts, workers, pools, incidents, policies, owners)
mcpServer := mcp.NewServer(queues, jobs, attempts, workers, incidents, policies, owners)

mux := http.NewServeMux()
mux.Handle("/graphql", graphqlServer.Handler())
mux.Handle("/mcp", mcpServer.HTTPHandler())
mux.Handle("/", restRouter)
```

### REST with chi

REST is the low-friction operational interface. We used `chi` because it stays close to the standard library and keeps routing dead simple:

```go
r := chi.NewRouter()
r.Get("/v1/queues", h.ListQueues)
r.Get("/v1/queues/{queue_id}", h.GetQueue)
r.Get("/v1/jobs/{job_id}", h.GetJob)
r.Get("/v1/workers", h.ListWorkers)
r.Get("/v1/incidents", h.ListIncidents)
r.Get("/health", h.HealthCheck)
```

That is good for scripts, dashboards, health checks, and infrastructure integration.

### GraphQL with graphql-go

GraphQL is for relationship-heavy reads. Queue owners, queue workers, job attempts, and filtered list operations fit naturally there. We used `graphql-go` because it is stable, plain Go, and predictable enough for the current schema.

The tradeoff is verbosity. There is no escaping it. Every object and resolver is explicit. We accepted that because the upside is a strongly-shaped API for clients that want to traverse operational relationships instead of piecing them together manually.

### MCP over JSON-RPC

MCP is the newest surface and, in some ways, the most interesting one. AI agents do not want dashboards. They want tools with typed arguments and structured results. WorkerGraph’s domain model maps neatly onto that need.

The current MCP server intentionally keeps the tool set read-only and narrow. That constraint is a feature, not a bug.

## What we would keep, and what we would change

We are happy with a few parts of this architecture.

- The adapter contract is small.
- The envelope keeps source detail without sacrificing a shared model.
- Normalization is explicit enough to debug.
- Incidents carry evidence, not just severity labels.
- Multiple API surfaces sit on the same domain core instead of inventing parallel models.

We also know where the rough edges are.

- The current stores are in-memory, which is fine for development and demos but not the final persistence story.
- Entity and event typing can be tightened further.
- Zero-value merging in the normalizer is useful and slightly dangerous.
- GraphQL resolver boilerplate adds drag.
- Detector thresholds need environment-aware tuning over time.

That is normal. Infrastructure systems get shaped by contact with real incidents.

## The architecture works because it stays close to the problem

The tempting mistake in worker observability is to treat queues as a subset of generic telemetry. We do not think that holds up under operational pressure.

Worker systems have their own objects, their own failure patterns, and their own relationships. The architecture in WorkerGraph reflects that belief end to end:

- adapters emit envelopes
- envelopes normalize into operational entities
- entities form a graph of queue/job/attempt/worker/owner relationships
- detectors turn state into evidence-backed incidents
- APIs expose the same model to humans, dashboards, and agents

That is why Go felt right for this project. It encouraged us to keep the architecture explicit, composable, and inspectable.

In infrastructure, that is usually a better bet than being clever.
