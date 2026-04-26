# WorkerGraph — Product Requirements Document

> **OSS observability and AI-readable interface layer for distributed worker pools — makes job infrastructure legible to AI agents and on-call engineers alike.**

| Field | Value |
|---|---|
| **Product Name** | WorkerGraph |
| **Category** | AI OS for Companies |
| **Overall Score** | 7.8 / 10 |
| **Version** | 1.0 |
| **Status** | Draft |
| **Last Updated** | 2026-05-02 |
| **One-Liner** | OSS observability and AI-readable interface layer for distributed worker pools. |
| **Primary Narrative** | The connective layer that turns job infrastructure into a structured, queryable operational system for humans and agents. |

## Score Breakdown

| Dimension | Score | Notes |
|---|---:|---|
| RFS Alignment | 8.0 | Strong fit with the “AI OS for Companies” thesis: makes an opaque operational subsystem legible to AI. |
| Skill Fit | 9.5 | Deep founder credibility from large-scale worker consolidation, queue design, and distributed systems experience. |
| OSS Traction | 7.5 | Strong infra/devtools appeal, especially among platform engineering and SRE communities. |
| Solo Feasibility | 8.5 | Thin control plane + adapters + query API is realistic as an OSS-first wedge. |
| Market Size | 7.0 | Narrower than generic observability, but valuable with strong expansion into remediation and governance. |

---

## Table of Contents

1. [Executive Summary](#1-executive-summary)
2. [Problem Statement](#2-problem-statement)
3. [Vision & Strategic Goals](#3-vision--strategic-goals)
4. [Target Users & Personas](#4-target-users--personas)
5. [User Stories & Use Cases](#5-user-stories--use-cases)
6. [Functional Requirements](#6-functional-requirements)
7. [Non-Functional Requirements](#7-non-functional-requirements)
8. [Technical Architecture](#8-technical-architecture)
9. [API Design](#9-api-design)
10. [Data Model](#10-data-model)
11. [Security Considerations](#11-security-considerations)
12. [Performance Requirements & SLAs](#12-performance-requirements--slas)
13. [Deployment & Infrastructure](#13-deployment--infrastructure)
14. [Metrics & KPIs](#14-metrics--kpis)
15. [Go-to-Market Strategy](#15-go-to-market-strategy)
16. [Competitive Analysis](#16-competitive-analysis)
17. [Risks & Mitigations](#17-risks--mitigations)
18. [Milestones & Roadmap](#18-milestones--roadmap)
19. [Open Questions & Future Considerations](#19-open-questions--future-considerations)
20. [Appendix](#20-appendix)

---

## 1. Executive Summary

### 1.1 Vision

WorkerGraph is the operational readability layer for job infrastructure.
It sits above queues, schedulers, and distributed worker fleets and translates their noisy internals into a structured model that both humans and AI agents can understand.
Where existing tooling tells operators that “queue depth is high” or “jobs are failing,” WorkerGraph explains:

- what is running,
- what is blocked,
- what is retry-looping,
- which workers are unhealthy,
- which dependencies are causing downstream stalls,
- which deploy or configuration change likely caused the issue,
- and what bounded remediation options are available.

The product thesis is simple:
**job infrastructure is one of the most critical yet least legible systems in modern software companies.**
That makes it a perfect wedge for the broader “AI OS for Companies” thesis.
If AI agents are going to operate company systems safely, they need a machine-readable view of one of the highest-change, highest-pain operational domains: background work.

### 1.2 Mission

Build an open-source observability and control interface that turns worker pools into typed, queryable systems.
WorkerGraph will normalize events from Sidekiq, Celery, BullMQ, Temporal, SQS/Kafka-backed workers, cron workers, and custom job systems into a shared graph model and expose that graph through APIs, dashboards, policy checks, and agent-native interfaces.

### 1.3 Why Now

Several timing factors make WorkerGraph particularly compelling now:

1. **Background systems are getting more complex.** Modern companies rarely run a single queue. They run a patchwork of Sidekiq, Kafka consumers, Celery workers, cron jobs, serverless jobs, and workflow engines.
2. **AI workloads are queue-heavy.** Model inference, document processing, retrieval pipelines, and evaluation jobs are almost always asynchronous and bursty.
3. **On-call expectations are rising.** Engineering teams are expected to diagnose worker stalls and retry storms in minutes, not hours.
4. **Existing visibility is fragmented.** Queue UIs, APM traces, logs, and dashboards each show part of the story, but none offer a unified, queryable operational model.
5. **AI agents need machine-readable operations.** A graph of queue state, worker state, dependencies, and remediation affordances is far more useful than screenshots, dashboards, or loosely structured logs.

### 1.4 Product Thesis

WorkerGraph is not another dashboard.
It is a translation layer from distributed operational reality to structured operational knowledge.
The core insight is that teams do not just need metrics about job infrastructure; they need an **operational graph** that maps entities and relationships such as:

- queue → job,
- job → attempt,
- attempt → worker,
- worker → host / pod / region,
- job → dependency,
- queue → service owner,
- incident → likely cause,
- policy → allowed remediation,
- remediation → audit trail.

Once these relationships exist in a machine-readable form, new capabilities become possible:

- natural-language diagnosis,
- automated root-cause narrowing,
- dry-run remediation planning,
- policy-aware safe actions,
- proactive anomaly detection,
- workload capacity forecasting,
- and postmortem generation based on actual queue evidence.

### 1.5 Business Model

WorkerGraph follows an OSS-first open-core approach.

| Tier | License | Who It Serves | Included Capabilities |
|---|---|---|---|
| Community | Apache 2.0 | Individual developers, startups, platform teams | Core adapters, normalized event model, dashboard, query API, MCP server, policy engine basics |
| Cloud | Proprietary | Teams that want hosted control plane and fleet-wide visibility | Multi-cluster views, long retention, anomaly detection, hosted auth, SaaS dashboards |
| Enterprise | Proprietary | Security-sensitive and large-scale organizations | SSO/SAML, private networking, audit export, fine-grained RBAC, on-prem, air-gapped deployment, premium support |

### 1.6 Summary of Customer Value

| Stakeholder | What They Get |
|---|---|
| SRE / On-call | Faster diagnosis of stalled queues, retry storms, and worker bottlenecks |
| Platform team | A normalized observability layer across heterogeneous worker systems |
| AI automation team | A safe, AI-readable interface for diagnosis and remediation planning |
| Engineering leadership | Better reliability metrics, ownership clarity, and workload cost visibility |
| Developers | Fewer mystery jobs, clearer ownership, and easier local-to-prod reasoning |

### 1.7 Founder-Market Fit

The founding advantage is unusually strong.
The problem is not abstract “observability.”
It is specifically the legibility gap in large-scale job systems.
The founder has already built worker consolidation and job infrastructure at high scale and knows what telemetry exists, what telemetry is missing, and where existing operational workflows become painful.
That experience should make WorkerGraph credible to sophisticated buyers from day one.

---

## 2. Problem Statement

### 2.1 Worker Infrastructure Is Business-Critical but Operationally Opaque

In many companies, the real work happens asynchronously.
A user action in the product triggers multiple background processes:

- email delivery,
- indexing,
- billing,
- invoice generation,
- ML inference,
- webhook retries,
- analytics enrichment,
- CRM synchronization,
- search refresh,
- permissions recalculation,
- report generation,
- data export,
- cache invalidation,
- and downstream system fanout.

Despite this, job infrastructure is often treated as a second-class subsystem.
The frontend gets polished tooling.
The deploy pipeline gets mature observability.
The background job layer often gets a queue UI, a few dashboards, and some folklore.

### 2.2 Market Pain Points

#### Pain Point 1: Teams Cannot Quickly Answer “Why Is This Stuck?”

When a queue backs up, the immediate questions are simple but operationally expensive to answer:

- Are workers saturated or dead?
- Are jobs blocked on an external API?
- Is there a poison-pill payload causing retries?
- Did a deploy introduce serialization incompatibility?
- Is one tenant or customer responsible for most load?
- Is the issue local to one queue, one region, or one worker type?

Existing tools require operators to pivot between multiple surfaces before they can answer those questions.

#### Pain Point 2: Every Queue System Speaks a Different Dialect

A modern engineering org may operate:

- Sidekiq for Ruby services,
- Celery for Python workloads,
- BullMQ for Node.js services,
- Temporal for durable workflows,
- Kafka consumers for stream processing,
- SQS workers for fanout and event-driven jobs,
- and cron or Kubernetes Jobs for scheduled tasks.

Each exposes different metadata, different lifecycle states, different retry semantics, and different operator tooling.
The operational burden falls on humans to translate these dialects mentally.

#### Pain Point 3: Dashboards Are Human-Readable but Not Agent-Readable

Most observability tooling assumes the primary consumer is a human with a browser.
That is fine for dashboards, but it breaks down when an AI agent needs to help.
Agents need:

- typed entities,
- explicit status enums,
- graph relationships,
- action affordances,
- safety boundaries,
- and audit-friendly structured outputs.

Logs, screenshots, and loosely named metrics are not sufficient interfaces for agents.

#### Pain Point 4: Retry Storms and Silent Stalls Are Expensive

The hardest job incidents are not always the obvious failures.
The worst are often:

- slow burns,
- hidden backlog accumulation,
- low-signal retries,
- jobs that appear “running” but make no progress,
- workers heartbeating but not draining work,
- or dead-letter queues growing unnoticed because the alert threshold was too shallow.

These failure modes create real business damage:

- delayed customer emails,
- stale search indexes,
- delayed billing,
- missed webhook deliveries,
- and internal distrust in automation.

#### Pain Point 5: Remediation Lives in Tribal Knowledge

Most teams have a small set of repeatable remediations:

- restart a worker deployment,
- drain a bad queue,
- quarantine a poison message,
- widen a timeout,
- pause a consumer group,
- replay dead-letter jobs in small batches,
- or scale a worker pool temporarily.

The problem is not that these remediations are unknown.
The problem is that they are trapped in:

- Slack history,
- muscle memory,
- wiki pages,
- or senior engineers’ heads.

### 2.3 Economic Cost of Poor Worker Observability

| Failure Mode | Typical Symptom | Business Cost |
|---|---|---|
| Backlog growth | Customer-facing async delays | Lower trust, support volume spike |
| Retry storm | Sudden infra or API bill increase | Resource waste, downstream throttling |
| Stalled worker pool | “Running” jobs never finish | SLA breach, operational fire drill |
| Poison-pill payload | One bad job blocks queue progress | Extended recovery and manual cleanup |
| Ownership ambiguity | Nobody knows who owns the queue | Delayed incident response |
| Low-fidelity telemetry | Hard to explain root cause | Repeated incidents, weak postmortems |

### 2.4 Current Alternatives and Why They Fail

| Alternative | What It Does Well | Why It Fails for WorkerGraph’s Problem |
|---|---|---|
| Sidekiq Web | Good queue visibility for Sidekiq-only shops | Not cross-system, limited graph model, weak automation interface |
| Celery Flower | Lightweight Celery monitoring | Celery-specific, shallow diagnostics, weak governance |
| Bull Board / Arena | Simple Bull/BullMQ dashboards | No normalization across systems, no AI-readable abstraction |
| Temporal UI | Strong workflow inspection | Temporal-only; not a worker fleet observability layer across systems |
| Datadog / Grafana | Metrics, dashboards, alerting | Powerful but generic; queue semantics and safe remediation must be custom-built |
| Honeycomb | Excellent exploratory debugging | Event-rich but not a purpose-built job topology + policy layer |
| Homegrown dashboards | Tailored to local systems | Hard to scale, no standard model, rarely agent-ready |
| Log search + runbooks | Universal fallback | Too manual, slow under pressure, brittle for automation |

### 2.5 Why Existing Approaches Fail Systemically

They fail not because they lack data.
They fail because they lack a **shared operational model**.
Without a normalized model, teams cannot build reusable diagnosis logic or agent workflows.
They end up re-solving the same problem queue by queue and service by service.

### 2.6 Why This Fits the AI OS for Companies Thesis

The broader company-OS vision requires that internal systems become machine-readable, not just observable.
Worker pools are one of the best starting points because they are:

- operationally central,
- data-rich,
- full of repeatable incident patterns,
- and often painful enough that teams will adopt a focused tool quickly.

WorkerGraph is therefore both a standalone product and a wedge into a more ambitious operational intelligence platform.

### 2.7 Detailed Failure Narratives

#### Narrative A: The Silent Webhook Backlog

A payments service receives third-party events and enqueues webhook deliveries.
A vendor changes its rate limits.
Jobs begin retrying, but the queue depth alert is tuned too loosely.
Support notices delayed customer notifications first.
By the time engineering looks, the queue has 900,000 pending jobs across three regions.
No one can quickly tell:

- which vendors are affected,
- whether jobs are safe to replay,
- or which retry policies are amplifying the storm.

#### Narrative B: The “Healthy” Deployment That Broke Serialization

A worker deployment rolls out cleanly.
Pods stay green.
CPU looks normal.
But a protobuf or JSON payload change makes older jobs fail deserialization.
The queue system shows failures, but not the relationship between job version, deployment SHA, and queue segment.
Diagnosis takes 90 minutes instead of 10.

#### Narrative C: The Half-Dead Worker Pool

Workers are up and heartbeating, but a dependency timeout means they spend 95% of wall time blocked on an external API.
The queue drains at one-tenth normal throughput.
Classic host metrics show nothing obviously broken.
WorkerGraph’s graph model would immediately show:

- jobs cluster by external dependency,
- attempts are long-lived but non-progressing,
- workers have high occupancy and low completion rate,
- and the incident is scoped to one job family.

### 2.8 What the Market Still Lacks

The market still lacks an opinionated product that says:

- worker infrastructure deserves first-class semantics,
- humans and agents should share the same operational interface,
- diagnosis should be structured rather than dashboard-only,
- and remediation should be bounded, inspectable, and policy-aware.

WorkerGraph exists to fill that gap.

---

## 3. Vision & Strategic Goals

### 3.1 Vision Statement

**WorkerGraph becomes the canonical operational graph for background work inside software companies.**
It turns every queue, worker, attempt, backlog, retry path, and remediation into a machine-readable object that can be queried, audited, and acted on safely.

### 3.2 Short-Term Goals (0–6 Months)

- Ship OSS core with adapters for Sidekiq, BullMQ, Celery, and generic queue ingestion.
- Launch a normalized event model and graph-backed query API.
- Release a dashboard that answers the top three on-call questions in under 60 seconds.
- Provide a read-only MCP server for AI agents to inspect queue state safely.
- Secure 10 design partners from platform engineering and SRE teams.
- Reach 1,500 GitHub stars through technical content and community demos.

### 3.3 Mid-Term Goals (6–18 Months)

- Add Temporal, SQS, Kafka-consumer, and Kubernetes Job adapters.
- Ship remediation planning with dry-run and approval workflows.
- Add queue SLOs, anomaly detection, and deploy correlation.
- Launch WorkerGraph Cloud with hosted multi-cluster visibility.
- Build policy packs for common actions like replay, drain, scale, and quarantine.
- Secure first 20 paying teams.

### 3.4 Long-Term Goals (18–36 Months)

- Become the default operational interface layer for async infrastructure.
- Expand from visibility into capacity planning, simulation, and autonomous ops.
- Support broader “company OS” primitives like incident linkage, service ownership, and workflow memory.
- Expose a standard schema that other tools can build against.
- Reach $5M ARR through cloud and enterprise offerings.

### 3.5 Product Principles

1. **Normalize before visualizing.** The shared model matters more than the dashboard.
2. **Agent-safe by design.** Automation must operate through typed affordances, not screen scraping.
3. **Explainability over magic.** Every diagnosis and recommendation needs evidence.
4. **Progressive trust.** Start read-only; unlock remediation with policy and approval.
5. **OSS credibility first.** The open-source product must be genuinely useful, not a teaser.
6. **Integrate with what teams already run.** WorkerGraph wins by overlaying, not replacing, queue systems.

### 3.6 Strategic Non-Goals

- WorkerGraph is not a replacement queue or workflow engine.
- WorkerGraph is not a generic APM platform.
- WorkerGraph is not a chat interface over logs without structured semantics.
- WorkerGraph is not a full incident management suite in v1.

---

## 4. Target Users & Personas

### Persona 1: “Ava” — Senior SRE / Primary On-Call Engineer

| Attribute | Detail |
|---|---|
| Role | Senior SRE and primary responder for backend incidents |
| Company | B2B SaaS company with 120 engineers |
| Environment | Sidekiq, BullMQ, Kafka consumers, Kubernetes, Datadog |
| Pain | Queue incidents require too much dashboard hopping and tribal knowledge |
| Goal | Diagnose worker incidents in minutes, not by manually correlating logs, metrics, and deploys |
| Success Metric | MTTD and MTTR for queue incidents drop by at least 40% |

**Context**

Ava spends too much time proving basic facts during incidents:

- which queue is affected,
- whether the issue is isolated or systemic,
- whether the problem is throughput, dependency, data shape, or deploy related,
- and whether a standard remediation is safe.

**Why WorkerGraph matters to Ava**

- She gets a canonical queue incident view.
- She sees likely causes ranked by evidence.
- She can compare worker pools and attempts without vendor-specific dashboards.
- She can use read-only AI assistance without exposing dangerous controls by default.

### Persona 2: “Noah” — Platform Engineer Owning Background Infrastructure

| Attribute | Detail |
|---|---|
| Role | Staff Platform Engineer |
| Company | Marketplace company with 250 engineers |
| Environment | Mixed Ruby, Python, Node, Temporal, SQS, Kubernetes Jobs |
| Pain | Every team instruments queues differently; platform team becomes translation layer |
| Goal | Standardize visibility and policy across heterogeneous worker systems |
| Success Metric | Time to onboard a new worker system to platform standards drops from weeks to days |

**Context**

Noah is responsible for making infrastructure boring and reliable.
He cannot realistically migrate every team to one queue stack immediately.
He needs a layer that can normalize reality today.

**Why WorkerGraph matters to Noah**

- Adapters let him standardize observability without forcing rewrites.
- Policies let him govern common actions like replay and scale-up.
- Ownership metadata helps route incidents correctly.
- Audit trails help with trust and internal platform credibility.

### Persona 3: “Priya” — AI Automation Engineer Building Internal Ops Agents

| Attribute | Detail |
|---|---|
| Role | AI / Automation Engineer |
| Company | Developer tools startup with 80 engineers |
| Environment | MCP servers, internal copilots, Slack bots, Postgres, queue systems |
| Pain | Agents can help with investigation, but queue tooling is not machine-readable enough |
| Goal | Build agents that can explain queue incidents and propose safe next actions |
| Success Metric | Agent-assisted queue diagnosis accuracy exceeds 80% on internal benchmark cases |

**Context**

Priya does not want an AI system that screenshots dashboards or hallucinates from logs.
She wants a typed interface:

- enumerate queues,
- inspect attempts,
- query relationships,
- request remediation plans,
- retrieve evidence,
- and surface human approval when needed.

**Why WorkerGraph matters to Priya**

- The MCP server gives her an agent-native interface.
- The graph model reduces prompt glue.
- The policy model makes automation auditable and bounded.

### Persona 4: “Daniel” — Engineering Director Responsible for Reliability and Efficiency

| Attribute | Detail |
|---|---|
| Role | Director of Engineering |
| Company | Fintech company with 400 engineers |
| Environment | Regulated workloads, strict SLAs, multiple job systems |
| Pain | Queue incidents create business impact but are hard to quantify and hard to prevent systematically |
| Goal | Improve reliability, ownership, and cost efficiency across async systems |
| Success Metric | Reduced async incident frequency, better SLA attainment, lower infrastructure waste |

**Context**

Daniel needs more than incident anecdotes.
He wants:

- queue health trends,
- policy compliance,
- ownership clarity,
- and workload cost visibility.

**Why WorkerGraph matters to Daniel**

- It gives executive-grade visibility without losing technical depth.
- It exposes which queues are high-risk and under-owned.
- It creates a path from observability to repeatable operational maturity.

### Persona 5: “Mina” — Senior Product Engineer Owning Critical Async Features

| Attribute | Detail |
|---|---|
| Role | Senior Product Engineer |
| Company | SaaS startup with 45 engineers |
| Environment | BullMQ, Redis, Postgres, Vercel, third-party APIs |
| Pain | Async jobs feel like a black box; hard to understand why customer-facing actions are delayed |
| Goal | Self-serve queue diagnosis without escalating every issue to platform or SRE |
| Success Metric | Faster triage of feature-specific queue issues and fewer escalations |

**Why WorkerGraph matters to Mina**

- It maps async failures back to customer-facing features.
- It shows ownership, dependencies, and likely causes.
- It provides a simpler mental model than raw queue internals.

---

## 5. User Stories & Use Cases

### 5.1 User Stories

| ID | Persona | User Story | Priority |
|---|---|---|---|
| US-01 | Ava | As an on-call engineer, I want to see all queues ranked by operational risk so I can focus on the highest-impact issue first. | P0 |
| US-02 | Ava | As an on-call engineer, I want to know whether a queue stall is caused by worker saturation, dependency latency, poison jobs, or a recent deploy. | P0 |
| US-03 | Noah | As a platform engineer, I want a normalized model across Sidekiq, Celery, BullMQ, and Temporal so I can standardize observability without forcing migrations. | P0 |
| US-04 | Priya | As an AI automation engineer, I want an MCP interface to query worker state so agents can diagnose incidents from typed data instead of dashboards. | P0 |
| US-05 | Mina | As a product engineer, I want to trace a delayed customer action to the exact queue, job, and attempt causing the delay. | P0 |
| US-06 | Daniel | As an engineering director, I want to know which queues have unclear ownership or chronic SLO misses so I can target investment. | P1 |
| US-07 | Ava | As an on-call engineer, I want WorkerGraph to suggest bounded remediations with evidence and safety checks. | P1 |
| US-08 | Noah | As a platform engineer, I want queue policies for replay, drain, scale, and pause actions so operations are consistent. | P1 |
| US-09 | Priya | As an AI engineer, I want structured post-incident summaries and evidence bundles so agents can assist in postmortems. | P1 |
| US-10 | Daniel | As a leader, I want workload cost visibility by queue family and team so I can reduce waste. | P1 |
| US-11 | Ava | As an on-call engineer, I want deploy correlation so I can quickly see whether a release likely caused the issue. | P0 |
| US-12 | Mina | As a product engineer, I want replay recommendations that account for idempotency risk. | P1 |
| US-13 | Noah | As a platform engineer, I want adapter onboarding to be simple enough that new queue systems can be added in under a day. | P0 |
| US-14 | Priya | As an AI engineer, I want machine-readable explanations of why a remediation is allowed or blocked. | P1 |
| US-15 | Daniel | As a director, I want trend reports on queue health, retry storms, and backlog growth across services. | P1 |
| US-16 | Ava | As an SRE, I want a time-travel view of queue state around an incident so I can reconstruct what actually happened. | P1 |

### 5.2 Key Use Cases

#### Use Case A: Diagnose a Retry Storm After a Vendor Outage

1. WorkerGraph receives elevated retry events from BullMQ and Sidekiq adapters.
2. The risk engine detects abnormal retry clustering around one external dependency.
3. The dashboard shows a spike in attempts, low completion rates, and dependency-linked queue families.
4. The agent interface answers: “Most failures are tied to `vendor-x` timeout errors beginning at 14:07 UTC.”
5. WorkerGraph proposes bounded remediations:
   - pause affected queues,
   - widen backoff,
   - quarantine non-idempotent jobs,
   - replay idempotent jobs after vendor recovery.
6. Operator approves a partial remediation plan.
7. Audit log records who approved what and why.

#### Use Case B: Narrow a Silent Backlog to One Bad Deploy

1. Queue depth rises gradually for a PDF generation queue.
2. WorkerGraph correlates the backlog inflection with a deployment SHA and increasing deserialization failures.
3. It identifies that jobs created before the deploy use schema version `v3`, while new workers expect `v4`.
4. Operators see a precise explanation instead of a generic backlog alert.
5. Suggested remediation includes roll back workers or route legacy jobs to a compatible pool.

#### Use Case C: AI Agent Assists On-Call Without Taking Dangerous Actions

1. A Slack-based internal agent receives “Why are billing emails delayed?”
2. The agent uses WorkerGraph’s read-only MCP tools.
3. It queries the `billing-email` queue family and finds:
   - backlog up 12x,
   - retries concentrated in one region,
   - SMTP vendor timeouts,
   - worker occupancy at 98%.
4. The agent replies with a structured diagnosis and a recommended escalation path.
5. No remediation is taken automatically because the queue is classified `approval_required`.

#### Use Case D: Weekly Reliability Review

1. Engineering leadership opens the weekly report.
2. WorkerGraph highlights:
   - top 10 queues by SLO miss rate,
   - recurring retry storms,
   - queues with unknown ownership,
   - high-cost low-value job families,
   - and teams with missing replay policies.
3. Leadership uses the report to prioritize platform investment.

### 5.3 Acceptance Criteria for Core Stories

| Story ID | Acceptance Criteria |
|---|---|
| US-01 | Top-risk queue view must load in under 3 seconds for installations with up to 10,000 queues. |
| US-02 | Root-cause narrowing must classify at least four cause categories: capacity, dependency, payload, deploy/config. |
| US-03 | Normalized queue states must support Sidekiq, Celery, BullMQ, and Temporal without losing source-specific metadata. |
| US-04 | MCP interface must expose typed tools for queues, jobs, workers, incidents, policies, and remediation plans. |
| US-05 | Trace from customer operation to queue/job/attempt must be possible when correlation IDs are available. |
| US-07 | Remediation plans must include risk level, required approvals, expected impact, and rollback notes. |
| US-11 | Deploy correlation must surface likely relationships within 60 seconds of ingesting deployment events. |
| US-16 | Time-travel incident reconstruction must preserve timeline evidence for at least 30 days in OSS and longer in hosted tiers. |

---

## 6. Functional Requirements

### 6.1 P0 Requirements

#### P0-1: Adapter Framework for Heterogeneous Worker Systems

WorkerGraph must provide an adapter framework that ingests data from multiple worker technologies and maps them into a normalized event model.

**Minimum supported adapters in v1:**

- Sidekiq
- Celery
- BullMQ / Bull
- Generic webhook / SDK adapter
- Deployment event adapter
- Ownership metadata adapter

**Detailed requirements:**

- Adapters must support pull, push, or streaming ingestion patterns.
- Adapters must preserve source-native metadata while also emitting normalized fields.
- Adapter health must be visible in the control plane.
- Adapters must be versioned and upgradeable independently.
- Adapters must support tenancy/workspace scoping.

**Reference Go adapter contract for v1:**

```go
type Adapter interface {
    Name() string
    Kind() string
    Poll(ctx context.Context, since time.Time) ([]Envelope, error)
    Stream(ctx context.Context, sink chan<- Envelope) error
    Health(ctx context.Context) (HealthStatus, error)
}
```

**Built-in adapter configuration structs:**

```go
type SidekiqConfig struct {
    RedisAddr    string        `yaml:"redis_addr"`
    Namespace    string        `yaml:"namespace"`
    PollInterval time.Duration `yaml:"poll_interval"`
}

type CeleryConfig struct {
    BrokerURL     string        `yaml:"broker_url"`
    ResultBackend string        `yaml:"result_backend"`
    PollInterval  time.Duration `yaml:"poll_interval"`
}

type BullMQConfig struct {
    RedisAddr    string        `yaml:"redis_addr"`
    QueuePrefix  string        `yaml:"queue_prefix"`
    PollInterval time.Duration `yaml:"poll_interval"`
}
```

Adapters should compile as standalone Go binaries or shared packages implementing the same interface so they can run on worker hosts without a Node.js runtime or `node_modules`.

#### P0-2: Normalized Operational Event Model

WorkerGraph must normalize source events into a common model with the following core entity types:

- queue
- job
- attempt
- worker
- worker_pool
- dependency
- deployment
- policy
- remediation_plan
- incident
- owner

**Normalized lifecycle requirements:**

- pending
- scheduled
- running
- blocked
- retrying
- succeeded
- failed
- dead_lettered
- cancelled
- unknown_source_state

#### P0-3: Queryable Queue and Worker Inventory

The system must provide a real-time inventory of all known worker infrastructure.

**Required views:**

- queues by service, team, environment, and risk level,
- worker pools by technology, region, and saturation,
- active incidents,
- top backlog growth,
- retry storm candidates,
- and unhealthy adapters.

#### P0-4: Graph-Based Relationship Model

The system must represent relationships between entities.

**Examples:**

- queue belongs to service,
- job belongs to queue,
- attempt executed on worker,
- worker belongs to pool,
- job depends on dependency,
- incident affects queue family,
- remediation targets incident,
- policy governs action.

The graph must be queryable by API and UI.

#### P0-5: Risk and Incident Detection Engine

WorkerGraph must detect high-value operational patterns out of the box.

**Required detectors:**

- backlog growth anomaly,
- stalled queue detector,
- retry storm detector,
- worker heartbeat gap detector,
- dead-letter surge detector,
- deploy correlation detector,
- dependency-linked failure detector.

#### P0-6: Read-Only AI Interface

WorkerGraph must expose a read-only MCP server and API endpoints that allow agents to inspect queue state safely. The external JSON tool schemas remain the transport contract, but the reference implementation should use the Go MCP SDK and typed Go request / response structs behind each tool.

**Read-only capabilities:**

- list queues,
- inspect jobs and attempts,
- fetch incident summaries,
- query queue ownership and policies,
- retrieve evidence and diagnostics.

#### P0-7: Audit and Provenance Layer

Every diagnosis and recommendation must carry provenance.

**Required provenance fields:**

- source adapter,
- event timestamps,
- confidence score,
- related metrics,
- related deployment IDs,
- analyst or agent identity when applicable.

#### P0-8: Role-Based Access Control

Minimum roles in v1:

- viewer,
- operator,
- approver,
- admin,
- adapter_manager.

OSS may start with coarse roles, but the model must exist from the beginning.

### 6.2 P1 Requirements

#### P1-1: Remediation Planning Engine

WorkerGraph should propose remediations in a structured format.

**Supported v1.5 remediation types:**

- restart worker pool,
- scale worker pool,
- pause queue,
- resume queue,
- replay dead-letter jobs,
- quarantine payloads matching a filter,
- rate-limit queue consumption,
- redirect traffic to backup pool.

Each remediation plan must include:

- reason,
- evidence,
- risk classification,
- approval requirements,
- rollback plan,
- expected blast radius.

#### P1-2: Approval Workflow and Guardrails

Potentially dangerous actions must be guarded.

**Required policy inputs:**

- queue criticality,
- environment,
- time window,
- operator role,
- customer impact scope,
- idempotency classification.

#### P1-3: Deploy, Config, and Incident Correlation

WorkerGraph should ingest deployment and incident metadata and connect it to queue events.

**Required sources:**

- GitHub Actions / deploy webhooks,
- ArgoCD / Kubernetes rollout events,
- incident management webhooks,
- config change events if available.

#### P1-4: Time-Travel and Forensic Replay View

Operators should be able to replay queue state around an incident window and understand how the graph changed over time.

#### P1-5: Workload Cost and Capacity Insights

The platform should estimate:

- backlog cost,
- compute waste from retries,
- worker saturation over time,
- and expected queue drain time under current conditions.

#### P1-6: Postmortem Evidence Bundle

The platform should generate a structured bundle for incident review containing:

- timeline,
- affected queues,
- suspected cause,
- impacted job families,
- remediations attempted,
- and unresolved follow-ups.

#### P1-7: Ownership and Runbook Binding

Queues and worker pools should be mapped to:

- owning team,
- Slack escalation path,
- runbook URL,
- service catalog entity,
- escalation severity rules.

### 6.3 P2 Requirements

#### P2-1: Autonomous Remediation for Low-Risk Cases

For low-risk, policy-approved cases, WorkerGraph may eventually support automatic action execution without interactive human approval.

#### P2-2: Simulation and What-If Analysis

Operators should be able to simulate:

- replay batch size,
- worker scale changes,
- queue partition movement,
- or rate-limit changes.

#### P2-3: Cross-Company Benchmarking

Hosted tiers may offer anonymized benchmarks such as:

- median drain time by workload type,
- retry rates by queue technology,
- SLO attainment by team maturity.

#### P2-4: Knowledge Graph Expansion Beyond Job Infrastructure

WorkerGraph may later connect to:

- service catalog data,
- incident history,
- architectural ownership,
- runbooks,
- and business event schemas,

to become a broader operational company graph.

### 6.4 Feature Specification Matrix

| Requirement | Priority | User Benefit | Notes |
|---|---|---|---|
| Multi-system adapters | P0 | Enables adoption without migration | Critical wedge |
| Normalized graph model | P0 | Supports reusable diagnosis and agent interfaces | Core moat |
| Risk detection | P0 | Faster incident awareness | Must work out of the box |
| MCP server | P0 | Agent compatibility | Read-only initially |
| Audit layer | P0 | Trust and compliance | Required for enterprise path |
| Remediation planning | P1 | Faster and safer ops | Key monetization wedge |
| Approval workflows | P1 | Safe automation | Important for regulated users |
| Time-travel view | P1 | Better root-cause analysis | Strong differentiation |
| Cost insights | P1 | Efficiency narrative | Leadership value |
| Autonomous actions | P2 | AI-native ops vision | Only after trust is earned |
| Simulation | P2 | Change confidence | Long-term strategic value |

### 6.5 Explicit Out-of-Scope Items for v1

- Acting as a replacement queue broker.
- Providing full distributed tracing across all application paths.
- Managing every possible workflow engine on day one.
- Complex multi-step incident orchestration playbooks.
- Broad business process automation beyond worker operations.

---

## 7. Non-Functional Requirements

### 7.1 Performance

- Ingestion pipeline must handle bursty event volumes without data loss.
- Interactive queue inventory queries should complete in under 2 seconds for typical installations.
- Incident detail pages should render in under 3 seconds for 95th percentile requests.
- MCP tool responses for common read-only queries should return in under 2 seconds p95.

### 7.2 Scalability

- Support at least 100,000 concurrent active jobs in OSS deployments.
- Support at least 10,000 queues per workspace in hosted deployments.
- Support multi-region ingestion in cloud deployments.
- Horizontal scaling must be available for ingest, query, and UI services independently.

### 7.3 Reliability

- Event ingestion must be durable with at-least-once processing semantics.
- Query APIs must remain available during partial adapter failure.
- Detection engine must degrade gracefully when one adapter goes dark.
- Audit logs must be immutable once written.

### 7.4 Security

- All control-plane traffic must use TLS.
- Secrets for adapters must be encrypted at rest.
- Least-privilege adapter credentials must be supported.
- Dangerous actions must be policy-gated and audited.

### 7.5 Operability

- WorkerGraph itself must emit its own health metrics and traces.
- Adapter failures must be observable inside the product.
- Config changes must be versioned and reviewable.
- Deployment rollbacks must not corrupt graph state.

### 7.6 Compatibility

- APIs must be versioned.
- Adapters must declare compatibility with source-system versions.
- Normalized enums must be stable across minor releases.

---

## 8. Technical Architecture

### 8.1 High-Level System Design

WorkerGraph is composed of six primary layers:

1. **Adapter layer** for ingesting worker-system events and metadata.
2. **Normalization layer** for translating source-specific semantics into a common model.
3. **Operational graph layer** for representing entity relationships and incident context.
4. **Query and policy layer** for powering APIs, dashboards, and agent tools.
5. **Remediation layer** for planning and optionally executing safe actions.
6. **Presentation layer** for human operators and AI agents.

### 8.2 Architecture Diagram

```text
+--------------------------------------------------------------------------------+
|                               WorkerGraph Control Plane                        |
+--------------------------------------------------------------------------------+
| UI Dashboard | REST API | GraphQL API | MCP Server | Webhooks | SSE/Streaming |
+-------------------------+----------------------------+---------------------------+
                          |                            |
                          v                            v
                  +---------------+           +-------------------+
                  | Query Service |<--------->| Policy / Auth     |
                  +-------+-------+           +---------+---------+
                          |                             |
                          v                             v
               +----------------------+      +----------------------+
               | Operational Graph DB |      | Audit / Evidence Log |
               +----------+-----------+      +----------+-----------+
                          ^                             ^
                          |                             |
               +----------+-----------+      +----------+-----------+
               | Normalization Engine |<-----| Detection Engine      |
               +----------+-----------+      +----------------------+
                          ^
                          |
              +-----------+---------------------------------------------------+
              |                   Event Bus / Ingest Pipeline                  |
              +-----------+------------+-------------+-------------+-----------+
                          ^            ^             ^             ^
                          |            |             |             |
                +---------+--+ +-------+---+ +-------+---+ +------+-------+
                | Sidekiq    | | Celery    | | BullMQ    | | Temporal /   |
                | Adapter    | | Adapter   | | Adapter   | | Generic SDK  |
                +------------+ +-----------+ +-----------+ +--------------+
```

### 8.3 Core Components

#### 8.3.1 Adapter Runtime

Responsibilities:

- collect queue metrics and events,
- enrich with source metadata,
- perform local dedupe where appropriate,
- and publish normalized envelopes to the ingest bus.

Implementation notes:

- Sidecar or standalone deployment modes.
- Compiled as single-purpose Go binaries with shared interfaces for Sidekiq, Celery, BullMQ, and custom adapters.
- Goroutines and channels handle polling loops, long-lived streams, and bounded fan-out with lower memory overhead than a Node.js service footprint.
- Read-only by default.
- Optional action executors installed separately for remediation support.

#### 8.3.2 Event Bus

Responsibilities:

- buffer adapter outputs,
- decouple ingestion from normalization,
- support replay for debugging and reprocessing.

Technology options:

- NATS JetStream for lightweight deployments,
- Kafka for large cloud footprints,
- or Postgres-backed fallback for small OSS mode.

#### 8.3.3 Normalization Engine

Responsibilities:

- convert vendor-specific events into a shared schema,
- attach source provenance,
- infer relationships,
- and write graph entities plus time-series facts.

#### 8.3.4 Operational Graph Store

Recommended split storage model:

- **Postgres** for metadata, config, policies, RBAC, and transactional state.
- **ClickHouse** for high-volume event analytics and historical aggregations.
- **Graph materialization layer** in Postgres or a graph-friendly index for relationship queries.

#### 8.3.5 Detection Engine

Responsibilities:

- evaluate rules,
- score queue risk,
- detect incidents,
- and generate evidence-backed findings.

Implementation notes:

- Core detectors and rule evaluation run in the Go control plane for fast in-process access to graph and queue state.
- Advanced anomaly detection models may remain in Python and be invoked over gRPC so the ML path can evolve independently from the main server binary.

#### 8.3.6 Query Service

Responsibilities:

- serve UI/API/MCP requests,
- join graph, events, and policy data,
- expose entity-centric and incident-centric views.

Implementation notes:

- Primary backend service implemented in Go 1.22+.
- REST endpoints exposed via `chi` or `echo`.
- GraphQL served through `gqlgen`.
- MCP tools implemented with the Go MCP SDK from the same typed service layer.

#### 8.3.7 Remediation Planner

Responsibilities:

- compile candidate actions,
- evaluate policies,
- generate dry-run impact estimates,
- and package approval requests.

### 8.4 Technology Stack Recommendation

| Layer | Recommended Technology | Rationale |
|---|---|---|
| Backend server runtime | Go 1.22+ | Single-binary distribution, low memory footprint, and strong concurrency for polling adapters and concurrent connections |
| REST API | `chi` or `echo` | Minimal, fast Go HTTP routing with solid middleware support |
| GraphQL | `gqlgen` | Schema-first, type-safe GraphQL for Go services |
| Dashboard | Next.js + TypeScript + React + TanStack + Tailwind | Keep frontend iteration speed and rich operational UI tooling |
| MCP server | Go MCP SDK | Shares typed backend models and can ship in the same backend binary |
| CLI | `cobra` + `lipgloss` / `bubbletea` | Mature Go CLI ecosystem for operator workflows and terminal UX |
| Adapter framework | Go interfaces + lightweight HTTP/gRPC SDK | Strong systems ergonomics, portable deployment, and simple extension model |
| Anomaly detection | Python models via gRPC | Preserves ML flexibility while keeping the control plane in Go |
| Metadata DB | PostgreSQL | Reliable transactional store for config and state |
| Analytics DB | ClickHouse | Excellent for large event streams and aggregations |
| Event bus | NATS JetStream (default), Kafka (scale) | OSS-friendly, replayable, production-proven |
| Auth | OIDC / SAML via standard provider integration | Enterprise readiness |
| Telemetry | OpenTelemetry | Standardized internal observability |
| Packaging | Docker + Helm + `goreleaser` | Common self-hosted deployment path plus reproducible binary releases |

### 8.5 Multi-Tenancy Model

WorkerGraph Cloud should isolate tenants by:

- workspace,
- environment,
- cluster,
- and optionally region.

Data paths must enforce workspace scoping across:

- query APIs,
- audit logs,
- adapters,
- and remediation approvals.

### 8.6 Extensibility Model

- Adapters implemented through a stable Go SDK and interface-based registry.
- Detection rules defined as versioned policy specs.
- MCP tools generated from typed Go server capabilities.
- UI components wired to entity views and filter schemas.

---

## 9. API Design

### 9.1 API Philosophy

WorkerGraph exposes three primary interfaces:

1. **REST API** for CRUD-like control-plane access and standard integrations.
2. **GraphQL API** for rich investigative queries spanning queues, jobs, incidents, and policies.
3. **MCP interface** for agent-safe operational access.

The backend server, adapters, CLI, and MCP surface should share Go domain models so REST, GraphQL, and agent tools all resolve against the same typed operational graph.

**Reference adapter implementation pattern (Go):**

```go
type Adapter interface {
    Name() string
    Collect(ctx context.Context, since time.Time) ([]Envelope, error)
    Health(ctx context.Context) error
}

type SidekiqAdapter struct{ cfg SidekiqConfig }
type CeleryAdapter struct{ cfg CeleryConfig }
type BullMQAdapter struct{ cfg BullMQConfig }

func (a *SidekiqAdapter) Name() string { return "sidekiq" }
func (a *CeleryAdapter) Name() string  { return "celery" }
func (a *BullMQAdapter) Name() string  { return "bullmq" }

func (a *SidekiqAdapter) Collect(ctx context.Context, since time.Time) ([]Envelope, error) {
    return collectSidekiq(ctx, a.cfg, since)
}

func (a *CeleryAdapter) Collect(ctx context.Context, since time.Time) ([]Envelope, error) {
    return collectCelery(ctx, a.cfg, since)
}

func (a *BullMQAdapter) Collect(ctx context.Context, since time.Time) ([]Envelope, error) {
    return collectBullMQ(ctx, a.cfg, since)
}

func (a *SidekiqAdapter) Health(ctx context.Context) error { return checkSidekiq(ctx, a.cfg) }
func (a *CeleryAdapter) Health(ctx context.Context) error  { return checkCelery(ctx, a.cfg) }
func (a *BullMQAdapter) Health(ctx context.Context) error  { return checkBullMQ(ctx, a.cfg) }
```

### 9.2 Core REST Endpoints

| Method | Endpoint | Purpose |
|---|---|---|
| GET | `/v1/queues` | List queues with filters and health summary |
| GET | `/v1/queues/{queue_id}` | Retrieve queue details and related entities |
| GET | `/v1/jobs/{job_id}` | Retrieve job state, attempts, dependencies, and evidence |
| GET | `/v1/workers` | List workers and worker pools |
| GET | `/v1/incidents` | List detected queue incidents |
| POST | `/v1/graph/query` | Run structured graph queries |
| POST | `/v1/remediations/plan` | Generate a dry-run remediation plan |
| POST | `/v1/remediations/{id}/approve` | Approve a pending remediation |
| POST | `/v1/adapters/register` | Register or update an adapter |
| GET | `/v1/policies` | List action and queue policies |

**Reference Go routing layer (`chi`):**

```go
r := chi.NewRouter()
r.Get("/v1/queues", h.ListQueues)
r.Get("/v1/queues/{queue_id}", h.GetQueue)
r.Get("/v1/jobs/{job_id}", h.GetJob)
r.Get("/v1/workers", h.ListWorkers)
r.Get("/v1/incidents", h.ListIncidents)
r.Post("/v1/graph/query", h.GraphQuery)
r.Post("/v1/remediations/plan", h.PlanRemediation)
r.Post("/v1/remediations/{id}/approve", h.ApproveRemediation)
r.Post("/v1/adapters/register", h.RegisterAdapter)
r.Get("/v1/policies", h.ListPolicies)
```

### 9.3 Example: List Risky Queues

```http
GET /v1/queues?environment=prod&risk_level=high&status=degraded HTTP/1.1
Authorization: Bearer <token>
```

```json
{
  "data": [
    {
      "queue_id": "queue_prod_billing_email",
      "name": "billing-email",
      "technology": "bullmq",
      "environment": "prod",
      "risk_level": "high",
      "status": "degraded",
      "backlog_depth": 182941,
      "retry_rate": 0.42,
      "drain_eta_seconds": 14380,
      "owner": {
        "team": "growth-platform",
        "slack_channel": "#oncall-growth-platform"
      },
      "top_findings": [
        "Dependency timeout spike on smtp-primary",
        "Worker occupancy above 95% for 21m",
        "Dead-letter surge detected in us-east-1"
      ]
    }
  ],
  "meta": {
    "count": 1,
    "generated_at": "2026-05-02T18:00:41Z"
  }
}
```

**Example Go handler (`chi`):**

```go
func (h *Handler) ListQueues(w http.ResponseWriter, r *http.Request) {
    filters := QueueFilters{
        Environment: r.URL.Query().Get("environment"),
        RiskLevel:   r.URL.Query().Get("risk_level"),
        Status:      r.URL.Query().Get("status"),
    }

    resp, err := h.query.ListQueues(r.Context(), filters)
    if err != nil {
        writeError(w, err)
        return
    }

    writeJSON(w, http.StatusOK, resp)
}
```

### 9.4 Example: Fetch Job Detail

```http
GET /v1/jobs/job_01JVN6Y0KX3D62RW4YQ2Q1FKPZ HTTP/1.1
Authorization: Bearer <token>
```

```json
{
  "job_id": "job_01JVN6Y0KX3D62RW4YQ2Q1FKPZ",
  "queue_id": "queue_prod_billing_email",
  "status": "retrying",
  "job_type": "send_invoice_email",
  "created_at": "2026-05-02T17:28:12Z",
  "correlation_id": "checkout_8e1f72b0",
  "payload_classification": "idempotent",
  "attempts": [
    {
      "attempt_id": "att_01",
      "number": 1,
      "status": "failed",
      "worker_id": "worker_bullmq_us-east-1_07",
      "started_at": "2026-05-02T17:28:14Z",
      "ended_at": "2026-05-02T17:28:19Z",
      "failure_reason": "smtp timeout",
      "dependency": "smtp-primary"
    },
    {
      "attempt_id": "att_02",
      "number": 2,
      "status": "retrying",
      "worker_id": "worker_bullmq_us-east-1_11",
      "started_at": "2026-05-02T17:30:21Z",
      "failure_reason": null
    }
  ],
  "related_deployments": [
    {
      "deployment_id": "dep_2026_05_02_4421",
      "service": "billing-workers",
      "sha": "4df83a9",
      "confidence": 0.22
    }
  ],
  "runbook": {
    "title": "Billing Email Queue Recovery",
    "url": "https://runbooks.example.com/billing-email"
  }
}
```

### 9.5 Example: Graph Query Endpoint

```http
POST /v1/graph/query HTTP/1.1
Content-Type: application/json
Authorization: Bearer <token>
```

```json
{
  "query": {
    "entity": "queue",
    "filters": {
      "environment": "prod",
      "status": ["degraded", "stalled"]
    },
    "include": [
      "owner",
      "top_dependencies",
      "latest_incident",
      "related_deployments"
    ],
    "sort": [{ "field": "risk_score", "direction": "desc" }],
    "limit": 20
  }
}
```

```json
{
  "data": {
    "nodes": [
      {
        "type": "queue",
        "id": "queue_prod_pdf_render",
        "attributes": {
          "risk_score": 91,
          "status": "stalled",
          "technology": "sidekiq"
        }
      }
    ],
    "edges": [
      {
        "type": "owned_by",
        "from": "queue_prod_pdf_render",
        "to": "team_documents"
      },
      {
        "type": "impacted_by",
        "from": "queue_prod_pdf_render",
        "to": "deployment_4df83a9"
      }
    ]
  }
}
```

### 9.6 Example: Remediation Planning

```http
POST /v1/remediations/plan HTTP/1.1
Content-Type: application/json
Authorization: Bearer <token>
```

```json
{
  "incident_id": "inc_retry_storm_2026_05_02_prod_billing_email",
  "requested_actions": [
    {
      "type": "pause_queue",
      "target": "queue_prod_billing_email"
    },
    {
      "type": "scale_worker_pool",
      "target": "pool_bullmq_billing_prod_us-east-1",
      "parameters": {
        "replicas": 16
      }
    }
  ]
}
```

```json
{
  "plan_id": "plan_01JVN9ABH0Y0ZFTD1N5QW7R9PQ",
  "status": "approval_required",
  "risk_level": "medium",
  "summary": "Pause billing-email queue and scale worker pool to relieve dependency-amplified retry storm.",
  "required_approvals": [
    "operator",
    "queue_owner"
  ],
  "steps": [
    {
      "step": 1,
      "action": "pause_queue",
      "target": "queue_prod_billing_email",
      "expected_effect": "Stops retry amplification"
    },
    {
      "step": 2,
      "action": "scale_worker_pool",
      "target": "pool_bullmq_billing_prod_us-east-1",
      "expected_effect": "Improves drain speed after queue resume"
    }
  ],
  "rollback": [
    "resume queue",
    "scale worker pool back to 8 replicas"
  ],
  "evidence": [
    "retry_rate > 40% for 18m",
    "dependency smtp-primary timeout spike",
    "worker occupancy > 95%"
  ]
}
```

### 9.7 GraphQL Example

```graphql
query QueueIncidentView($queueId: ID!) {
  queue(id: $queueId) {
    id
    name
    technology
    status
    riskScore
    owner {
      team
      slackChannel
    }
    latestIncident {
      id
      type
      status
      findings {
        summary
        confidence
      }
    }
    workers {
      id
      status
      occupancy
      region
    }
    topDependencies {
      name
      errorRate
      p95LatencyMs
    }
  }
}
```

GraphQL remains schema-first, with `gqlgen` generating typed models and resolver scaffolding.

```go
type queryResolver struct{ svc QueryService }

func (r *queryResolver) Queue(ctx context.Context, id string) (*model.Queue, error) {
    queue, err := r.svc.GetQueue(ctx, id)
    if err != nil {
        return nil, err
    }

    return toGraphQLQueue(queue), nil
}
```

### 9.8 MCP Interface Sketch

The JSON schemas below remain the public tool contract. The reference implementation should register them via the Go MCP SDK and bind them to typed handler functions.

```json
{
  "tools": [
    {
      "name": "list_queues",
      "description": "List queues by health, risk, owner, or environment.",
      "input_schema": {
        "type": "object",
        "properties": {
          "environment": { "type": "string" },
          "risk_level": { "type": "string" },
          "status": { "type": "string" }
        }
      }
    },
    {
      "name": "get_incident_summary",
      "description": "Fetch an evidence-backed incident summary for a queue or worker pool.",
      "input_schema": {
        "type": "object",
        "properties": {
          "queue_id": { "type": "string" },
          "incident_id": { "type": "string" }
        }
      }
    }
  ]
}
```

```go
type ListQueuesArgs struct {
    Environment string `json:"environment,omitempty"`
    RiskLevel   string `json:"risk_level,omitempty"`
    Status      string `json:"status,omitempty"`
}

type IncidentSummaryArgs struct {
    QueueID    string `json:"queue_id,omitempty"`
    IncidentID string `json:"incident_id,omitempty"`
}

func (s *MCPServer) ListQueues(ctx context.Context, args ListQueuesArgs) (*ListQueuesResult, error) {
    return s.query.ListQueues(ctx, QueueFilters{
        Environment: args.Environment,
        RiskLevel:   args.RiskLevel,
        Status:      args.Status,
    })
}

func (s *MCPServer) GetIncidentSummary(ctx context.Context, args IncidentSummaryArgs) (*IncidentSummaryResult, error) {
    return s.query.GetIncidentSummary(ctx, args.QueueID, args.IncidentID)
}
```

### 9.9 Versioning Rules

- `/v1` maintains additive compatibility during minor releases.
- Enum additions are allowed; enum meaning changes are not.
- Adapter-specific payloads may evolve, but normalized fields must remain stable.

---

## 10. Data Model

### 10.1 Core Entities

| Entity | Description | Key Fields |
|---|---|---|
| Queue | Logical unit of pending/running background work | id, name, technology, environment, status, owner_id |
| Job | Logical task instance | id, queue_id, job_type, correlation_id, payload_classification, created_at |
| Attempt | Execution attempt for a job | id, job_id, worker_id, number, status, started_at, ended_at |
| Worker | Compute unit processing jobs | id, pool_id, technology, host, region, status |
| WorkerPool | Group of homogeneous workers | id, service, environment, desired_capacity, actual_capacity |
| Dependency | External or internal system affecting job execution | id, name, type, owner, health_status |
| Incident | Detected operational issue | id, type, status, severity, first_seen_at |
| Policy | Rule governing access or remediation behavior | id, action_type, scope, approval_mode |
| RemediationPlan | Generated or approved operational plan | id, incident_id, risk_level, status, created_by |
| Deployment | Code/config change event | id, service, sha, deployed_at, environment |
| Owner | Team or individual responsible for queue/workload | id, team_name, slack_channel, service_catalog_ref |

### 10.2 Relationship Model

| Relationship | From | To | Meaning |
|---|---|---|---|
| `belongs_to` | Job | Queue | Job is enqueued in a queue |
| `executed_on` | Attempt | Worker | Attempt ran on a worker |
| `member_of` | Worker | WorkerPool | Worker belongs to pool |
| `depends_on` | Job / Queue | Dependency | Workload relies on a dependency |
| `owned_by` | Queue / WorkerPool | Owner | Ownership mapping |
| `impacted_by` | Queue / Incident | Deployment / Dependency | Causal or correlated relationship |
| `governed_by` | Queue / Action | Policy | Which policy applies |
| `targets` | RemediationPlan | Incident / Queue / WorkerPool | What the plan acts on |

### 10.3 Example Queue Schema

```json
{
  "id": "queue_prod_pdf_render",
  "name": "pdf-render",
  "technology": "sidekiq",
  "environment": "prod",
  "status": "stalled",
  "risk_score": 91,
  "backlog_depth": 18442,
  "retry_rate": 0.18,
  "drain_eta_seconds": 4241,
  "owner_id": "team_documents",
  "policy_ids": ["policy_pause_requires_owner", "policy_replay_small_batches"],
  "source_metadata": {
    "source_queue_name": "PdfRenderJob",
    "adapter": "sidekiq-v1"
  }
}
```

### 10.4 Example Incident Schema

```json
{
  "id": "inc_stalled_queue_2026_05_02_pdf_render",
  "type": "stalled_queue",
  "severity": "sev2",
  "status": "active",
  "queue_ids": ["queue_prod_pdf_render"],
  "first_seen_at": "2026-05-02T17:12:09Z",
  "findings": [
    {
      "summary": "Worker occupancy high but completion rate near zero",
      "confidence": 0.89,
      "evidence_refs": ["metric:worker_occupancy", "event:attempt_long_running"]
    },
    {
      "summary": "Dependency s3-render-bucket latency spike",
      "confidence": 0.63,
      "evidence_refs": ["dependency:s3-render-bucket"]
    }
  ]
}
```

### 10.5 Example SQL Tables

```sql
CREATE TABLE queues (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  name TEXT NOT NULL,
  technology TEXT NOT NULL,
  environment TEXT NOT NULL,
  status TEXT NOT NULL,
  risk_score INTEGER NOT NULL DEFAULT 0,
  owner_id TEXT,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE jobs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  queue_id TEXT NOT NULL REFERENCES queues(id),
  job_type TEXT NOT NULL,
  correlation_id TEXT,
  payload_classification TEXT,
  created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE attempts (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  job_id TEXT NOT NULL REFERENCES jobs(id),
  worker_id TEXT,
  number INTEGER NOT NULL,
  status TEXT NOT NULL,
  started_at TIMESTAMPTZ,
  ended_at TIMESTAMPTZ,
  failure_reason TEXT
);
```

### 10.6 Retention Strategy

| Data Type | OSS Default | Cloud Default | Rationale |
|---|---|---|---|
| Raw events | 7 days | 30–90 days | Enough for recent incident debugging |
| Aggregated metrics | 30 days | 13 months | Trend analysis |
| Audit logs | 90 days | 1–7 years | Compliance and traceability |
| Config / policies | Indefinite | Indefinite | Control plane correctness |
| Incident summaries | 1 year | Indefinite / configurable | Learning and reporting |

---

## 11. Security Considerations

### 11.1 Threat Model

WorkerGraph must assume the following threats:

- adapter credential compromise,
- unauthorized queue inspection across teams,
- over-broad remediation permissions,
- agent misuse or prompt injection leading to unsafe actions,
- forged events entering the ingestion path,
- tenant data leakage,
- and tampering with audit evidence.

### 11.2 Authentication and Authorization

**Required controls:**

- OIDC for standard sign-in,
- API tokens scoped by workspace and role,
- service credentials for adapters,
- role checks at API, UI, and action layers,
- and approval workflows for sensitive operations.

### 11.3 Least-Privilege Adapter Design

Adapters should default to read-only access.
When write capabilities exist for remediation, they should be separated into distinct credentials or action executors.
This reduces blast radius and makes security review simpler.

### 11.4 Agent Safety Model

AI agents must never act through undocumented or hidden capabilities.
Every action exposed to an agent must have:

- a typed schema,
- a risk label,
- policy checks,
- a dry-run mode,
- and an audit trail.

### 11.5 Data Protection

- Encrypt secrets at rest using a managed KMS or equivalent.
- Encrypt transport using TLS.
- Support log redaction and payload hashing where job payloads may contain sensitive data.
- Permit configuration to store payload metadata without storing payload bodies.

### 11.6 Multi-Tenant Isolation

Hosted deployments must isolate:

- API requests,
- stored events,
- graph queries,
- audit entries,
- and action execution context,

by workspace boundary.

### 11.7 Security Logging

Required events to audit:

- login and token creation,
- adapter registration and credential updates,
- policy changes,
- remediation plan generation,
- approval decisions,
- action executions,
- and export requests.

### 11.8 Compliance Path

The enterprise roadmap should support:

- SOC 2,
- GDPR-friendly retention and deletion controls,
- private networking,
- BYOK where feasible,
- and exportable audit logs.

---

## 12. Performance Requirements & SLAs

### 12.1 Product Performance Targets

| Capability | Target |
|---|---|
| Queue list API p95 | < 2s |
| Incident summary API p95 | < 3s |
| MCP read-only query p95 | < 2s |
| Adapter event ingestion lag p95 | < 10s |
| Risk detector reaction to major anomalies | < 60s |
| Dashboard initial load p95 | < 3s |
| Remediation plan generation p95 | < 5s |

### 12.2 Hosted SLAs

| SLA Area | Target |
|---|---|
| Control plane availability | 99.9% |
| Query API availability | 99.9% |
| Audit log durability | 99.99% |
| Event ingestion durability | At-least-once |
| Incident notification latency | < 2 minutes for supported detectors |

### 12.3 Capacity Targets

- 50,000 events/sec sustained in cloud control plane target architecture.
- 5,000 events/sec sustained in documented OSS production reference architecture.
- 1 million job state transitions/minute for analytics pipeline in cloud multi-node mode.

### 12.4 Error Budgets

WorkerGraph Cloud should define monthly error budgets for:

- query availability,
- stale incident detection,
- ingestion lag,
- and auth subsystem downtime.

---

## 13. Deployment & Infrastructure

### 13.1 OSS Deployment Modes

1. **Single-node Docker Compose** for local eval and small teams, running the Go control-plane binary plus the Next.js dashboard and backing stores.
2. **Kubernetes Helm chart** for production self-hosting, deploying the Go API/GraphQL/MCP service, the Next.js dashboard, and optional adapter sidecars or DaemonSets.
3. **Hybrid mode** where adapters run on-prem as standalone Go binaries and forward to a hosted control plane.

The OSS backend, adapter runtime, MCP server, and CLI should ship as single binaries so worker hosts do not require a Node.js runtime or `node_modules`.

```bash
go build -o bin/workergraph-server ./cmd/server
go build -o bin/workergraph ./cmd/cli
go build -o bin/workergraph-adapter-sidekiq ./cmd/adapters/sidekiq
```

### 13.2 Reference Topology

```text
[Adapters in customer clusters] --> [Ingress API / Event Bus] --> [Normalizer] --> [Postgres + ClickHouse]
                                                             \--> [Detection Engine]
                                                              \-> [API/UI/MCP]
```

### 13.3 Infrastructure Components

| Component | Required in OSS | Required in Cloud |
|---|---|---|
| API service | Yes | Yes |
| UI service | Yes | Yes |
| Adapter runtime | Yes | Optional hosted management |
| Postgres | Yes | Yes |
| ClickHouse | Recommended | Yes |
| Event bus | Optional small-mode fallback | Yes |
| Object storage for exports | Optional | Yes |
| Secret manager | Recommended | Yes |

Helm charts should default to separate images such as `workergraph-server` (Go API/GraphQL/MCP), `workergraph-ui` (Next.js dashboard), and optional adapter images like `workergraph-adapter-sidekiq`.

### 13.4 CI/CD and Release Process

- Semantic versioning for APIs and adapter SDK.
- `go build ./...` and targeted multi-arch cross-compiles as the primary backend build path.
- `goreleaser` for signed binaries, checksums, SBOMs, and container publishing.
- Docker multi-stage builds that compile Go binaries in a builder image and copy only the artifact into a minimal runtime image.
- Signed container images.
- Automated migration checks for metadata schema changes.
- Staged rollout for hosted control plane.
- Backward-compatible adapter contracts across minor releases.

```dockerfile
FROM golang:1.22 AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/workergraph-server ./cmd/server

FROM gcr.io/distroless/static-debian12
COPY --from=builder /out/workergraph-server /workergraph-server
ENTRYPOINT ["/workergraph-server"]
```

### 13.5 Backup and Recovery

- Nightly Postgres backups.
- ClickHouse retention snapshots as applicable.
- Audit log export support.
- Disaster recovery documentation for control-plane rebuild.

### 13.6 Air-Gapped and Regulated Deployments

Enterprise deployments should support:

- offline container and binary distribution,
- local identity provider integration,
- manual license distribution,
- and no dependency on external SaaS control paths.

---

## 14. Metrics & KPIs

### 14.1 Business Metrics

| Metric | Why It Matters |
|---|---|
| GitHub stars | OSS awareness and developer mindshare |
| Weekly active installations | Real adoption signal beyond stars |
| Number of active adapters | Product breadth and platform lock-in |
| Design partners | Early validation quality |
| Paid workspaces | Monetization traction |
| Expansion revenue per workspace | Proof of enterprise value |

### 14.2 Product Metrics

| Metric | Target Direction |
|---|---|
| Time to first useful dashboard | Down |
| Time to onboard a new adapter | Down |
| Queue incident diagnosis time | Down |
| Number of incidents with evidence-backed summary | Up |
| Percentage of queues with clear ownership | Up |
| Percentage of remediations executed through policy flow | Up |

### 14.3 Technical Metrics

| Metric | Target |
|---|---|
| Ingestion lag p95 | < 10s |
| Query latency p95 | < 2s |
| Detection false positive rate | < 10% for tuned detectors |
| Adapter uptime | > 99% |
| Audit write failure rate | < 0.01% |

### 14.4 Customer Success Criteria

Within the first 90 days of adoption, a successful customer should experience:

- 30%+ reduction in mean time to diagnose queue incidents,
- 20%+ increase in queue ownership coverage,
- 50%+ reduction in time spent hopping between queue-specific tools,
- and clear evidence that async reliability reviews are more actionable.

### 14.5 North Star Metric

**Evidence-backed queue incidents resolved faster because WorkerGraph made the system legible.**

This is measured as the count of incidents where:

- WorkerGraph was consulted,
- a diagnosis or remediation plan was used,
- and recovery time improved against the customer baseline.

---

## 15. Go-to-Market Strategy

### 15.1 OSS Strategy

WorkerGraph should launch as a serious open-source infrastructure tool, not a crippled teaser.
The OSS product must include:

- usable adapters,
- real dashboards,
- the normalized model,
- the query API,
- and the read-only MCP server.

That gives individual engineers and small teams immediate value.
It also creates trust with the exact audience most likely to champion the product internally.

### 15.2 Distribution Channels

1. GitHub launch with polished README, architecture diagrams, and real screenshots.
2. Founder-written technical posts on queue consolidation, retry storms, and AI-readable operations.
3. Hacker News and relevant subreddit / Slack community launches.
4. Integrations and examples for Sidekiq, Celery, BullMQ, and Temporal users.
5. Conference talks and meetups focused on SRE, platform engineering, and AI infrastructure.

### 15.3 Community Building

- Public roadmap and issue labeling for community adapters.
- Adapter contribution guide and Go SDK examples.
- Monthly office hours for platform engineers and SREs.
- Benchmark reports on worker failure patterns.
- Incident writeups using WorkerGraph evidence models.

### 15.4 Monetization Strategy

**Phase 1: OSS adoption**

- Focus on credibility, contributions, and design partners.

**Phase 2: Hosted visibility**

- Launch WorkerGraph Cloud with multi-cluster aggregation, long retention, and anomaly detection.

**Phase 3: Enterprise control and governance**

- Sell approval workflows, audit export, SSO, air-gapped deployment, and private support.

### 15.5 Pricing Hypothesis

| Tier | Pricing Hypothesis |
|---|---|
| Cloud Starter | $300–$800/month for small teams |
| Cloud Growth | Usage-based or seat + workload hybrid pricing |
| Enterprise | $25K–$150K+ annual contracts depending on scale and compliance needs |

### 15.6 Why the Content Engine Matters

WorkerGraph has unusually strong content potential.
The founder’s experience with worker consolidation means the blog practically writes itself.
High-value content themes include:

- why queue incidents are harder than API incidents,
- why worker telemetry is semantically weak,
- how to detect retry storms properly,
- how to make ops tools usable by AI agents,
- and what operational graph models enable that dashboards do not.

### 15.7 Beachhead Customer Profile

Best early adopters:

- 30–300 engineer companies,
- multiple worker systems,
- active platform engineering function,
- recurring async reliability pain,
- and willingness to adopt OSS infra tools.

---

## 16. Competitive Analysis

### 16.1 Competitive Matrix

| Capability | WorkerGraph | Sidekiq Web | Celery Flower | Temporal UI | Datadog / Grafana | Honeycomb | Homegrown Dashboards |
|---|---|---|---|---|---|---|---|
| Cross-system normalization | ✅ | ❌ | ❌ | ❌ | ⚠️ Custom | ⚠️ Custom | ⚠️ Custom |
| Queue-specific operational graph | ✅ | ⚠️ Limited | ⚠️ Limited | ⚠️ Workflow-focused | ❌ | ❌ | ⚠️ Custom |
| AI-readable API / MCP | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Evidence-backed remediation plans | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ⚠️ Manual |
| Approval and policy model | ✅ | ❌ | ❌ | ⚠️ External | ⚠️ External | ❌ | ⚠️ Ad hoc |
| OSS-first | ✅ | ✅ | ✅ | ✅ | ❌ | ❌ | N/A |
| Multi-tenant hosted path | ✅ | ❌ | ❌ | ✅ | ✅ | ✅ | ❌ |
| Deploy correlation | ✅ | ❌ | ❌ | ⚠️ Partial | ⚠️ Manual | ⚠️ Manual | ⚠️ Manual |
| Queue ownership mapping | ✅ | ❌ | ❌ | ⚠️ Partial | ⚠️ Manual | ❌ | ⚠️ Custom |

### 16.2 Positioning by Competitor Type

#### Queue-Specific UIs

Examples: Sidekiq Web, Celery Flower, Bull Board.

These are useful but inherently narrow.
They win on immediacy but lose on heterogeneity, policy, and agent-readability.

#### Generic Observability Platforms

Examples: Datadog, Grafana, New Relic.

These are powerful aggregation layers, but they are not opinionated about worker semantics.
Customers must build the model themselves.
WorkerGraph wins by starting with the queue domain and making that model explicit.

#### Exploratory Debugging Tools

Examples: Honeycomb.

These are strong for investigation but do not provide a queue-specific control interface, normalized remediation model, or an agent-native abstraction.

#### Workflow Engine UIs

Examples: Temporal UI, Prefect UI, Dagster UI.

These are strong inside their own ecosystems but do not solve the cross-system background work problem.

### 16.3 Strategic Wedge

WorkerGraph should not try to out-observe Datadog on everything.
It should out-model everyone on job infrastructure specifically.
The moat is the normalized graph and policy surface, not just the charts.

---

## 17. Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Customers treat this as “just another dashboard” | Weak differentiation | Lead with operational graph + agent-safe interface + remediation plans |
| Adapter complexity grows too fast | Slower roadmap | Start with top adapters and stable SDK, keep generic adapter available |
| False positives in detectors erode trust | Low adoption | Ship explainable findings, tunable rules, and confidence scores |
| Security concerns about remediation | Enterprise blockers | Start read-only, separate action executors, enforce approvals |
| Hosted cost balloons with event volume | Margin pressure | Tiered retention, sampling where safe, ClickHouse-based aggregation |
| Teams resist yet another control plane | Adoption friction | Overlay existing systems, do not require queue migration |
| AI narrative outpaces product safety | Trust damage | Progressive trust model, no unsafe automation by default |

### 17.1 Additional Strategic Risks

- The market could prefer generic observability customization over a specialized tool.
- Some teams may have too little async complexity to justify adoption.
- Workflow engines may expand enough visibility features to close part of the gap.

### 17.2 Why the Risks Are Acceptable

The problem is real, recurring, and operationally expensive.
Even if WorkerGraph initially lands as a niche observability tool, the product can still be meaningful because:

- the buyer pain is acute,
- the founder fit is high,
- the OSS wedge is credible,
- and expansion paths into remediation, incident context, and broader operational intelligence are strong.

---

## 18. Milestones & Roadmap

### Phase 0: Research and Design Partner Discovery (Month 0–2)

- Conduct 20 interviews with platform and SRE teams.
- Validate top failure modes and common telemetry gaps.
- Finalize normalized event model v0.
- Publish architecture overview and collect feedback.

### Phase 1: OSS Alpha (Month 2–5)

- Adapter SDK v0
- Sidekiq adapter
- BullMQ adapter
- Celery adapter
- Generic event ingest adapter
- Queue inventory dashboard
- Read-only REST API
- Initial MCP server
- Risk detectors for backlog, retries, and heartbeat gaps

### Phase 2: OSS Beta (Month 5–8)

- Graph query API
- Deploy correlation
- Ownership mapping
- Time-travel incident view
- Policy model v1
- Helm charts and production deployment docs
- Public launch and content campaign

### Phase 3: Cloud Early Access (Month 8–12)

- Hosted multi-workspace control plane
- Long retention
- Anomaly detection
- SSO / RBAC improvements
- Multi-cluster aggregation
- Design partner onboarding to paid pilots

### Phase 4: Controlled Remediation (Month 12–18)

- Remediation planner
- Approval workflows
- Optional action executors
- Audit exports
- Temporal and SQS adapters
- Incident evidence bundles

### Phase 5: Expansion (Month 18+)

- Autonomous low-risk remediation
- Simulation mode
- Capacity planning
- Service catalog and incident integrations
- Broader “company operations graph” positioning

### 18.1 Milestone Exit Criteria

| Phase | Exit Criteria |
|---|---|
| Phase 1 | Three adapters working in production-like environments and a useful dashboard demo |
| Phase 2 | Community can install, ingest events, and answer core on-call questions from the product |
| Phase 3 | At least 5 design partners actively use hosted control plane |
| Phase 4 | Remediation planning used in real incidents with auditable approvals |
| Phase 5 | Product demonstrates expansion beyond pure observability into operational automation |

---

## 19. Open Questions & Future Considerations

1. How much raw payload data should WorkerGraph store versus summarize or hash?
2. Should the graph store be implemented directly in Postgres at first, or should a dedicated graph layer exist earlier?
3. Which remediation actions are safe enough to expose in early hosted tiers?
4. Should pricing be event-volume based, queue-count based, or workspace based?
5. How much opinionated detector logic should ship by default versus as installable packs?
6. Should WorkerGraph integrate directly with service catalogs like Backstage in v1 or later?
7. What is the right open-source license balance between adoption and hosted defensibility?
8. How should Temporal-specific concepts map into normalized queue terminology without losing important semantics?
9. Should the MCP surface expose high-level diagnosis tools only, or also lower-level graph query primitives?
10. Can WorkerGraph become the canonical evidence model for async postmortems?

### Future Considerations

- Queue simulation and forecast modeling.
- Intelligent maintenance windows for replay and scaling.
- Workload-aware cost optimization tied to cloud spend.
- Cross-system causal graphs that connect queues to deploys, incidents, and business events.
- Integration with internal copilots and incident bots as a default workflow.

---

## 20. Appendix

### 20.1 Glossary

| Term | Definition |
|---|---|
| Queue | Logical buffer of work items awaiting execution |
| Job | Unit of background work |
| Attempt | A single execution try for a job |
| Worker | Process or runtime instance that executes jobs |
| Worker Pool | Group of workers with shared role and configuration |
| Retry Storm | Sustained wave of job retries that amplifies load and failure |
| Dead-Letter Queue | Storage location for jobs that exceeded retry policy or failed terminally |
| Drain ETA | Estimated time to clear a queue backlog under current conditions |
| Poison Job | Payload or task that consistently fails and can block progress |
| Operational Graph | Relationship-aware representation of queues, jobs, workers, incidents, and policies |
| MCP | Model Context Protocol; a typed interface that lets AI agents access tools and data |
| Remediation Plan | Structured sequence of proposed actions to mitigate an incident |
| Approval Workflow | Policy-gated process requiring one or more human approvals before action execution |

### 20.2 Reference Event Envelope

```json
{
  "event_id": "evt_01JVNBSP7QZ7W7F49F8SY9YQ1Q",
  "workspace_id": "acme-prod",
  "source": {
    "technology": "sidekiq",
    "adapter_version": "1.0.0",
    "cluster": "prod-us-east-1"
  },
  "entity_type": "attempt",
  "entity_id": "att_01",
  "event_type": "attempt.failed",
  "occurred_at": "2026-05-02T18:12:03Z",
  "normalized": {
    "queue_id": "queue_prod_pdf_render",
    "job_id": "job_01JVNBR2TMH",
    "worker_id": "worker_sidekiq_12",
    "status": "failed",
    "failure_reason": "s3 timeout"
  },
  "source_metadata": {
    "jid": "2ef4cb6a2b7d",
    "queue": "PdfRenderJob"
  }
}
```

### 20.3 Example Policy Definition

```yaml
apiVersion: workergraph.io/v1alpha1
kind: ActionPolicy
metadata:
  name: replay-small-idempotent-batches
spec:
  scope:
    environments: ["prod"]
    queue_tags: ["idempotent"]
  action: replay_dead_letter
  max_batch_size: 500
  approval:
    mode: require_owner
  conditions:
    - field: incident.severity
      op: in
      value: ["sev3", "sev4"]
```

### 20.4 Example MCP Prompt-to-Tool Mapping

| User / Agent Intent | Tool Call | Expected Output |
|---|---|---|
| “What queues are unhealthy right now?” | `list_queues` | Ranked list of degraded queues |
| “Why is billing email delayed?” | `get_incident_summary` + `get_queue_details` | Evidence-backed diagnosis |
| “Can we safely replay these failed jobs?” | `plan_remediation` | Approval-gated plan with risk notes |
| “Which team owns this retry storm?” | `get_queue_owner` | Ownership metadata and escalation path |

### 20.5 Initial Reference Integrations

| Integration | Why It Matters |
|---|---|
| Sidekiq | Huge installed base in Rails shops |
| Celery | Common in Python backends and ML platforms |
| BullMQ | Strong Node.js async ecosystem presence |
| Temporal | Durable workflows, strong enterprise relevance |
| SQS-backed workers | Common cloud-native baseline |
| Kafka consumers | Important for stream-processing-style jobs |
| GitHub Actions / deploy events | High-value deploy correlation source |
| Backstage | Ownership and service catalog enrichment |

**Reference adapter authoring sketch (Go):**

```go
type AdapterFactory func(cfg []byte) (Adapter, error)

func RegisterBuiltins(reg Registry) {
    reg.MustRegister("sidekiq", NewSidekiqAdapter)
    reg.MustRegister("celery", NewCeleryAdapter)
    reg.MustRegister("bullmq", NewBullMQAdapter)
}
```

The appendix adapter guide should standardize on Go packages, interface-based registration, and single-binary release artifacts for contributed adapters.

### 20.6 Suggested Launch Assets

- GitHub README with screenshots and architecture overview.
- 5-minute demo video diagnosing a retry storm.
- Blog post: “Why queue incidents still take too long to debug.”
- Comparison page versus Sidekiq Web, Flower, and Datadog.
- Helm chart and Docker Compose quickstart.
- Example MCP agent that diagnoses a queue incident in Slack.

### 20.7 Research and Inspiration References

- Operational lessons from high-scale worker and queue systems.
- OpenTelemetry design patterns for event-rich infrastructure.
- Temporal, Sidekiq, Celery, BullMQ, Kafka, and SQS ecosystem practices.
- Service catalog and ownership models from modern platform engineering.
- Emerging MCP patterns for safe AI tool integration.

### 20.8 Why WorkerGraph Could Matter Beyond Queues

If successful, WorkerGraph becomes more than a queue tool.
It becomes proof that internal operational systems can be made legible to AI in a safe and useful way.
That is the deeper reason the idea matters.
The queue layer is the first wedge because it is painful, important, and structurally rich.
But the broader platform opportunity is to turn opaque company operations into typed interfaces that humans and agents can finally share.
