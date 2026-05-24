# Internal Packages

This directory contains all internal Go packages for WorkerGraph.
None of these packages are importable by external consumers.

## Package Dependency Map

The following Mermaid diagram shows the high-level dependency flow between internal packages.
Arrows point from the dependent package to its dependency.

```mermaid
graph TD
    subgraph Entrypoints
        server["server<br/><i>HTTP server lifecycle</i>"]
        bootstrap["bootstrap<br/><i>app wiring</i>"]
    end

    subgraph API Layer
        rest["api/rest<br/><i>REST handlers</i>"]
        graphql["api/graphql<br/><i>GraphQL server</i>"]
        mcpkg["api/mcp<br/><i>MCP tool server</i>"]
        controlplane["controlplane<br/><i>agent hub</i>"]
    end

    subgraph Core Pipeline
        adapter["adapter<br/><i>data ingestion</i>"]
        normalize["normalize<br/><i>event normalization</i>"]
        bus["bus<br/><i>event bus</i>"]
        detect["detect<br/><i>anomaly detection</i>"]
    end

    subgraph Intelligence
        rca["rca<br/><i>root cause analysis</i>"]
        forecast["forecast<br/><i>queue forecasting</i>"]
        playbook["playbook<br/><i>runbook automation</i>"]
        slo["slo<br/><i>SLO computation</i>"]
        topology["topology<br/><i>dependency graphs</i>"]
    end

    subgraph Integrations
        notify["notify<br/><i>webhook/slack/PD</i>"]
        otel["otel<br/><i>OpenTelemetry</i>"]
        chatops["chatops<br/><i>chat integration</i>"]
        federation["federation<br/><i>multi-cluster</i>"]
    end

    subgraph Infrastructure
        store["store<br/><i>storage interfaces</i>"]
        memory["store/memory<br/><i>in-memory store</i>"]
        postgres["store/postgres<br/><i>PostgreSQL store</i>"]
        config["config<br/><i>configuration</i>"]
        auth["auth<br/><i>API key auth</i>"]
        middleware["middleware<br/><i>HTTP middleware</i>"]
        tenant["tenant<br/><i>multi-tenancy</i>"]
        metrics["metrics<br/><i>time-series metrics</i>"]
        domain["domain<br/><i>core types</i>"]
    end

    %% Server wiring
    server --> rest & graphql & mcpkg & controlplane
    server --> adapter & normalize & bus & detect
    server --> config & auth & middleware & otel & slo & metrics
    server --> store & memory & postgres

    %% API layer dependencies
    rest --> store & domain & bus & metrics & auth & tenant
    graphql --> store & domain
    mcpkg --> store & domain & auth
    controlplane --> auth & domain & middleware

    %% Core pipeline flow
    adapter --> domain
    normalize --> store & domain
    bus --> domain
    detect --> store & domain

    %% Intelligence
    rca --> domain
    forecast --> domain
    playbook --> domain
    slo --> store & domain
    topology --> store & domain

    %% Integrations
    notify --> domain
    otel --> domain
    chatops --> store & domain
    federation --> domain

    %% Infrastructure
    store --> domain
    memory --> domain & store
    postgres --> domain & store
    middleware --> auth & domain
    metrics --> store & domain

    %% Styling
    classDef core fill:#e1f5fe,stroke:#0288d1
    classDef api fill:#f3e5f5,stroke:#7b1fa2
    classDef infra fill:#e8f5e9,stroke:#388e3c
    classDef intel fill:#fff3e0,stroke:#f57c00
    classDef integ fill:#fce4ec,stroke:#c62828

    class adapter,normalize,bus,detect core
    class rest,graphql,mcpkg,controlplane api
    class store,memory,postgres,config,auth,middleware,tenant,metrics,domain infra
    class rca,forecast,playbook,slo,topology intel
    class notify,otel,chatops,federation integ
```

## Package Summary

| Package | Description |
|---------|-------------|
| `adapter` | Data ingestion from Sidekiq, Celery, BullMQ, Kubernetes, etc. |
| `api/rest` | REST API handlers for all entity types |
| `api/graphql` | GraphQL server with subscriptions |
| `api/mcp` | Model Context Protocol tool server |
| `audit` | Audit trail recording |
| `auth` | API key authentication and RBAC |
| `bootstrap` | Application wiring and initialization |
| `bus` | In-process event bus (pub/sub) |
| `canary` | Canary deployment analysis |
| `chatops` | Chat integration (Slack commands) |
| `circuitbreaker` | Circuit breaker pattern implementation |
| `clock` | Testable time abstraction |
| `config` | YAML + env config loading |
| `controlplane` | Agent hub and control plane API |
| `detect` | Anomaly detection engine (backlog, retry storms, etc.) |
| `domain` | Core domain types shared across packages |
| `federation` | Multi-cluster federation |
| `finops` | Cost analysis and FinOps |
| `forecast` | Queue drain time prediction (Holt-Winters) |
| `gitops` | GitOps integration |
| `graph` | Dependency graph operations |
| `integration` | Integration test helpers |
| `metrics` | Time-series metrics recording |
| `middleware` | HTTP middleware (logging, CORS, auth, rate limiting) |
| `normalize` | Event normalization pipeline |
| `notify` | Notifications (webhooks, Slack, PagerDuty, OpsGenie) |
| `operator` | Kubernetes operator support |
| `otel` | OpenTelemetry export/ingest bridge |
| `playbook` | Automated runbook execution |
| `plugin` | Plugin system and conformance |
| `policy` | Policy engine |
| `rca` | Root cause analysis (LLM + pattern matching) |
| `remediation` | Remediation execution (scale, restart, pause) and the autonomous incident `ResolutionLoop` (RCA → playbook match → approve → execute → verify → resolve). Disabled by default; see `remediation.enabled` in config and the [Autonomous Remediation guide](../website/docs/guides/autonomous-remediation.md). |
| `sampling` | Event sampling |
| `server` | Main HTTP server orchestration |
| `slo` | SLO definition and computation |
| `statuspage` | Status page generation |
| `store` | Storage interfaces |
| `store/memory` | In-memory store implementation |
| `store/postgres` | PostgreSQL store implementation |
| `tenant` | Multi-tenant workspace isolation |
| `topology` | Service topology discovery |
| `trace` | Distributed trace correlation |
| `warroom` | War room / incident coordination |
