# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]


### Bug Fixes

* **adapter:** cap webhook buffer and batch size 0d260de
* **adapter:** enforce Content-Type check and use crypto/rand c684312
* **adapter:** handle JSON encoding errors in generic adapter db42928
* **adapter:** log HTTP server shutdown errors dd778ff
* **adapters:** log Redis errors in bullmq and celery polling 56fb5a4
* **api:** handle audit entry errors in remediation handlers cbfb133
* **api:** handle JSON encoding errors in MCP and REST handlers 0257df4
* **api:** harden REST endpoints against abuse 373d580
* **apikeys:** prevent privilege escalation on API key creation 52b4bdf
* **api:** sanitize error messages in HTTP responses c9ba588
* **auth:** add path boundary check and expand operator permissions 6613698
* **bus:** add dropped event tracking and warning logs 28fe98e
* **chatops:** log store errors in system summary handler 8ca88b8
* **ci:** exclude node_modules from Go test coverage 1a06b4f
* **cli:** add timeout to HTTP client f9662b1
* **cli:** improve error message when server is unreachable d201b26
* **conduct:** add contact information for reporting 1776baf
* **controlplane:** require workspace_id when listing agent tokens 02e5ff2
* **controlplane:** sanitize errors and add request body limits 18973da
* **dashboard:** tighten CSP by removing unsafe-eval c0fbb83
* **docker:** run dashboard container as non-root user 03f009f
* **docs:** replace hardcoded absolute paths with relative paths b7d8d49
* **goroutine:** add panic recovery to background goroutines 8056966
* **graphql:** add query depth limiting and enum validation cd33721
* **graphql:** handle consecutive backslashes in depth checker eb8e383
* **graphql:** sanitize error messages and limit request body size 878f86d
* handle json.Marshal errors across websocket, sampling, and warroom fe2aeae
* **helm:** enforce SSL and require explicit postgres password f9b8df5
* **helm:** require postgres password in configmap template 7c83c20
* **incidents:** validate suppression duration and add default 4d4d18f
* **internal:** log errors instead of silently discarding them d549521
* **kubernetes:** handle JSON marshal errors in CRD generators 85c555a
* **kubernetes:** log warning when TLS verification is disabled bcc340f
* **make:** improve doctor target and default goal 47351e9
* **mcp:** clamp integer arguments to safe range 3367c7f
* **mcp:** harden request handling and response encoding 0572d14
* **mcp:** sanitize snapshot error responses 1468df2
* **mcp:** validate enum inputs and enable HTML escaping ae8f8a8
* **middleware:** add HSTS header to security middleware 3aeb9ac
* **middleware:** harden rate limiter with trusted proxies 8d7100f
* **notify:** add timing buffer to snooze test assertion 2f41577
* **notify:** copy alert group fields before releasing mutex ffb1a13
* **otel:** log unimplemented batch export instead of silently discarding 0e487f3
* **plugins:** validate plugin name and version URL parameters f4167f2
* **postgres:** handle json.Marshal errors in store layer 3678c8e
* **postgres:** improve error handling across store layer 92fee2d
* **postgres:** sanitize queue_id filter in incident queries fee0172
* **rbac:** log denied routes for observability 7a63b49
* **rbac:** reject API keys without workspace scope 4e4efea
* **rbac:** require path boundary in exempt path matching 9cc0657
* **rbac:** warn on API keys with empty WorkspaceID 4fc9363
* **replay:** handle corrupted envelopes in time-travel engine b33a6a7
* **rest:** harden input validation and response encoding 2cccee9
* **rest:** harden request body limits and sanitize error responses 9b39595
* **rest:** reorder middleware so rate limiting runs before auth 6d8aab8
* **rest:** return error response on cost computation failure 11bfec0
* **rest:** use pre-marshaled JSON buffer in writeJSON helper f8dc5f5
* **server:** add ReadTimeout to HTTP server config 13ada69
* **server:** apply shared middleware to GraphQL and MCP endpoints b95aa6b
* **server:** use safeGo helper for adapter polling goroutine fa4be93
* **server:** warn when postgres driver is configured but unimplemented 2dfe91e
* **sidekiq:** handle ignored Redis and JSON errors 130290c
* **sidekiq:** use done channel for stream test synchronization 3546504
* **sqs:** log parse errors instead of silently ignoring them 838dc93
* **sse:** add per-IP connection limit and max duration 4215fa6
* **sse:** use RemoteAddr only to prevent IP spoofing on rate limits 61a43a4
* **statuspage:** validate CORS origin against allowlist in widget handler ec97b02
* **store:** add empty ID validation and deep-clone entities e759f56
* **store:** cap in-memory audit log to prevent unbounded growth fbac3ce
* **trace:** log store errors in trace assembler 860055b
* **warroom:** stabilize time-dependent test 1ed1bfa
* **webhook:** add SSRF protection and enforce HTTPS scheme 021b736
* **website:** add healthchecks and parameterize docker-compose ce21963


### Features

* **adapter:** add adapter interface and registry afd1091
* **adapter:** add generic webhook adapter e208d6d
* **adapter:** add HMAC-SHA256 webhook signature verification 468a779
* **adapter:** add OTel span ingestion adapter 9cf3336
* **adapter:** add per-adapter quality metrics tracker 13f57ea
* **adapter:** implement Sidekiq, Celery, and BullMQ adapters 5b17aef
* **adapter:** integrate managed Redis connections in all adapters b85f585
* **adapters:** add Redis Sentinel and connection pool support for BullMQ and Sidekiq 7883992
* **adapters:** enhance Temporal, SQS, Kafka, and Sidekiq adapters dc2ec96
* **agent-hub:** require authentication for connection listing 163a9cf
* **agent:** add control plane registration and heartbeat 909ac4f
* **agent:** add edge agent binary for remote polling c70f102
* **alerts:** add workspace isolation and snooze duration limits 3c0d0f4
* **api:** add correlation graph and query endpoints to OpenAPI spec 481cdfa
* **api:** add correlation graph endpoints ffbf859
* **api:** add forecast, root-cause, workspace, and playbook endpoints 183de26
* **api:** add playbook, cascade, and capacity plan REST endpoints 7d1d4da
* **api:** add plugin management and marketplace endpoints bd40505
* **api:** add plugin, playbook, cascade, and WebSocket OpenAPI spec 5a821eb
* **api:** add REST handlers for alert routing, fingerprints, and compliance 55ed83e
* **api:** add REST handlers for federation mesh and war rooms 9c26c49
* **api:** add REST handlers for transaction traces and time-travel replay f6f2dd9
* **api:** add WebSocket streaming with dynamic filter updates 397e05b
* **api:** add workspace-scoped access control to incidents and remediations e7f3786
* **api:** add workspace-scoped deployment filtering ff25b9b
* **api:** enforce workspace isolation for key creation and listing 39774d9
* **api:** enforce workspace isolation on API key operations 4655e40
* **api:** enforce workspace isolation on queues and jobs 236679d
* **api:** enforce workspace isolation on SLOs d3e08a7
* **api:** expand OpenAPI spec with all v1 endpoints 83e475a
* **api:** implement GraphQL API with nested resolvers ca31255
* **api:** implement MCP server with read-only tools e3dc775
* **api:** implement REST API handlers and router 895b976
* **api:** wire clustering, SLO, replay, cost, federation, and NLQ endpoints c478204
* **api:** wire new engines into handler and register all routes 9965be2
* **audit:** add advanced compliance reporting 325d434
* **audit:** add audit entry validation and filtering helpers 721748f
* **audit:** add compliance reporting for SOC2 and ISO 27001 74f4da5
* **audit:** add HIPAA/PCI compliance frameworks and SIEM export d5484c3
* **auth:** add API key management with role-based access 14431fb
* **auth:** add granular RBAC permissions and GetAPIKey helper fe3f00a
* **auth:** add OIDC provider support with JWKS validation 249d685
* **auth:** add workspace-scoped key lookup methods 5a8b94e
* **auth:** expand RBAC permissions for viewer and operator roles c35f2d4
* **billing:** add Stripe billing manager fdd90c4
* **bullmq:** add Redis auth, TLS, queue discovery, and demo mode bb1c146
* **bus:** implement in-process event bus db25973
* **canary:** add SLA monitor with violation detection f180234
* **canary:** add synthetic canary probe engine 481558d
* **celery:** add Redis Sentinel, connection pooling, and task result tracking f757436
* **celery:** implement real Redis polling with queue discovery a24e0e2
* **chatops:** add LLM-powered NLOps engine with conversational flows 1cccd22
* **chatops:** add natural language query parser 6326dbe
* **chatops:** add production, DLQ, and capacity query handlers 5de5658
* **circuitbreaker:** add circuit breaker with chaos engineering support 8eca938
* **cli:** add --debug flag with verbose HTTP logging c3f9f2c
* **cli:** add --format flag for JSON output 9d5d30f
* **cli:** add apply and drift check commands 5a50a8d
* **cli:** add cobra-based CLI with serve, query, and mcp commands 12dbd10
* **cli:** add plugin search, list, and install commands ca37b57
* **cli:** add standalone adapter binaries e925950
* **clock:** add clock abstraction for deterministic testing 386b6dc
* **compliance:** filter compliance evidence by workspace 6943791
* **config:** add API key and rate limit configuration 5ddca63
* **config:** add auth, notifications, and kubernetes adapter configs a4972be
* **config:** add configuration validation with detailed errors 183d62c
* **config:** add DevMode field and environment variable overrides 655bdb7
* **config:** add env overrides for Kubernetes, Temporal, SQS, and Kafka adapters 2adf9c8
* **config:** add OpenTelemetry and extended adapter configurations 7107da1
* **config:** add Redis connection and demo mode options for Celery adapter 1f64157
* **config:** add Temporal, SQS, and Kafka adapter configuration 01dc204
* **config:** add YAML configuration support e35b8d8
* **controlplane:** add agent hub with push API and onboarding flow dca9506
* **controlplane:** add SaaS control plane with OAuth and billing ec7c05b
* **controlplane:** enforce admin-only access on sensitive routes 356d7c7
* **controlplane:** expand API with user management and provisioning 43023bb
* **controlplane:** harden admin check and enforce workspace scoping eab5987
* **cost:** add workspace isolation for cost endpoints c7a5599
* **dashboard:** add API client types and functions for traces 6c86a89
* **dashboard:** add dark mode toggle and new nav items to sidebar f415203
* **dashboard:** add global error boundary component 2501adb
* **dashboard:** add live topology graph view a06bf15
* **dashboard:** add pages for traces, SLOs, cost, and war rooms 14ddc34
* **dashboard:** add playbook builder and management page 367fa9c
* **dashboard:** add reusable UI primitives (Badge, Button, Card) 0c5c705
* **dashboard:** add security headers to Next.js config 737d61b
* **dashboard:** add shared components and API client f947c2c
* **dashboard:** add topology and playbooks to sidebar 8f6961c
* **dashboard:** add visualization components for ops monitoring bdc8497
* **dashboard:** implement queue, worker, incident, and policy pages 0bc0a09
* **dashboard:** improve accessibility with ARIA attributes 6c36d9a
* **dashboard:** initialize Next.js app with Tailwind and TanStack Query 6fa4949
* **detect:** add anomaly fingerprinting with similarity matching 01fd824
* **detect:** add configuration drift detection engine aef7a14
* **detect:** add deployment-incident change correlation 3f08a49
* **detect:** add detector interface and engine 5035384
* **detect:** add fingerprint-based incident clustering engine d9c99fa
* **detect:** add maintenance window incident suppression 1a251c8
* **detect:** add ML-based anomaly detection d8d2696
* **detect:** add stalled queue, heartbeat, and dead-letter detectors 70d4744
* **detect:** implement backlog growth and retry storm detectors 0aa1b6b
* **detect:** implement cross-queue cascade correlation engine 8da5dab
* **domain:** add core entity types and enums 99ff1a2
* **domain:** add envelope, filters, and response types e378aa6
* **domain:** add incident clustering and deployment metadata types 8cb0f10
* **domain:** add JobID field to JobFilters 95d2763
* **domain:** add Level method for role privilege comparison c24ee2d
* **domain:** add maintenance window entity and store interface e6e37de
* **domain:** add SLO, SLI, and ErrorBudget types e6831d7
* **domain:** add Valid() methods to all enum types 2a5113b
* **domain:** add workspace isolation to query filters 3e35a56
* **examples:** add OpenTelemetry integration example 36ebc95
* **federation:** add mesh networking with CRDT-based state sync 9c23f61
* **federation:** add multi-cluster federation hub with vector clocks ff6c556
* **federation:** add workspace isolation to federation endpoints 8741054
* **federation:** add workspace scoping to mesh endpoints fa8383e
* **fingerprints:** add workspace-scoped fingerprint filtering 4296ee3
* **finops:** add cost attribution engine with anomaly detection ee8e6a9
* **finops:** add cost optimization engine 9e4cac7
* **forecast:** add capacity planning with SLO violation predictions 1d98e22
* **forecast:** add capacity planning with trend analysis 459853e
* **forecast:** add Holt-Winters exponential smoothing for queue predictions 3790ff8
* **gitops:** add declarative policy engine with YAML loading 781ed2f
* **graph:** add automatic dependency discovery 2d79ebe
* **graph:** add dependency graph with root cause analysis engine dee8395
* **graph:** add incident correlation engine 84b5dd8
* **graphql:** add subscription handler over SSE 3a0ac74
* **graphql:** enforce RBAC on mutations and queries 1afed87
* **graphql:** enforce workspace isolation on queries and subscriptions af34d09
* **helm:** add ingress resource template 456cf26
* **helm:** add liveness and readiness probes 4c59b1a
* **helm:** add postgres deployment and service account templates a6a70cb
* **helm:** enhance chart with auth, postgres, and adapter config c30ac50
* **helm:** move database DSN from configmap to secret 1f2a1e0
* **k8s:** add autoscaler with CRD definitions and predictive scaling bca70a1
* **k8s:** add CRD reconciler with KEDA ScaledObject generation 130da53
* **kafka:** add Kafka consumer group lag adapter 9321b51
* **kubernetes:** add Kubernetes Job and Pod adapter 30286b4
* **make:** add check-fast target for pre-commit hooks 7916ecc
* **make:** add developer workflow targets and enhance doctor checks b9c925b
* **make:** add seed-all target for full-stack demo mode 263bd32
* **mcp:** add remediation execute and approve tool calls 9a7baa1
* **mcp:** add trace and replay tool calls to MCP server 8d02191
* **mcp:** require authentication on MCP endpoint 3babae3
* **mcp:** scope snapshots by workspace and validate Bearer tokens 589d865
* **mcp:** validate API keys against KeyStore 23d66be
* **metrics:** add time-series metrics store with rollup aggregation bebbc05
* **middleware:** add logging, CORS, recovery, and request ID 3992625
* **middleware:** add RBAC authentication middleware 3d6cc69
* **middleware:** add security headers, API key auth, and rate limiter a6bb77d
* **normalize:** implement event normalization engine 51dcb93
* **normalize:** log warning for unknown entity types 603f48c
* **notify:** add alert manager with dedup, snooze, and severity routing f075339
* **notify:** add intelligent alert routing with fatigue detection 427390e
* **notify:** add multi-level escalation chains 1bb2a70
* **notify:** add OpsGenie subscriber with on-call routing aef31d8
* **notify:** add Slack and PagerDuty incident notifications 7004166
* **notify:** add smart alert routing with dedup and progressive escalation 80de29f
* **notify:** add webhook notification subscriber f2d514f
* **operator:** add Kubernetes CRD reconciler with tests dcfdee7
* **otel:** add API request and store operation metrics with HTTP middleware 91956a5
* **otel:** add OpenTelemetry tracing infrastructure bc6c8ca
* **otel:** add OTLP-compatible metrics and trace exporter 3bddfd3
* **otel:** add span-to-envelope mapper and tracer export 7b53725
* **otel:** add W3C trace context propagation and observability metrics ac6d1e0
* **otel:** implement OTLP HTTP batch export c7f979b
* **playbook:** add registration, execution lifecycle, and rollback 84c9cb5
* **playbook:** add workspace isolation to playbook endpoints 8f44db4
* **playbook:** add YAML-driven incident response playbook engine ded10b5
* **plugin:** add conformance test suite and CLI workflow 834a490
* **plugin:** add marketplace client and local plugin management c7102aa
* **plugin:** add plugin registry with manifest validation 2d802ab
* **plugin:** add plugin runtime lifecycle management 2d804d1
* **plugin:** add scaffold generator for plugin projects 44c7fea
* **plugin:** add submission workflow, version compatibility, and SDK info 6fd8422
* **policy:** add policy validation and matching helpers 8e8e903
* **postgres:** add migration tracking, rollback, transactions, and seed data 08696c4
* **postgres:** implement full PostgreSQL store with migrations 3b8f099
* **postgres:** implement SLO and maintenance window stores 831e002
* **queues:** enforce workspace ownership on queue endpoints 6322cdd
* **rca:** add root cause analysis engine with LLM integration 02552aa
* **redisutil:** add shared Redis connection manager with health monitoring d300d4f
* **remediation:** add Kubernetes and cloud executors 3dbe4cd
* **remediation:** add remediation engine with circuit breaker c8bb344
* **replay:** add append-only event log and point-in-time replay 4b6ef5b
* **replay:** add time-travel debugging engine f3f3caf
* **replay:** add workspace ID to replay session model 339e1b6
* **replay:** enforce workspace isolation on replay sessions 3fca61f
* **rest:** add Prometheus-compatible metrics endpoint a03f849
* **rest:** enforce workspace isolation on incident endpoints 9c73298
* **rest:** expose dropped events count in health check dad701c
* **sampling:** add payload sampling with PII redaction 2af9207
* **sdk-node:** add zero-config auto-instrumentation for BullMQ 95c2380
* **sdk-python:** add zero-config auto-instrumentation for Celery and RQ 3645026
* **sdk-ruby:** add emit_event, list_workers, list_jobs, and incident methods bbc50db
* **sdk:** add embeddable widgets SDK with queue health and SLO gauge 22fe40f
* **sdk:** add Go SDK re-export wrapper 2bc795c
* **sdk:** add Node.js TypeScript SDK 973fefa
* **sdk:** add Node.js worker instrumentation 7b4de36
* **sdk:** add Python SDK with retry logic and typed models 1ec9bd4
* **sdk:** add Python worker instrumentation 80d5a94
* **sdk:** add Ruby SDK with idiomatic client 707a0ca
* **server:** add exponential backoff to adapter polling 3bc1cbe
* **server:** integrate OTel bridge, control plane, and adapter configs e5f91c6
* **server:** integrate postgres, auth, metrics, and new API endpoints 6eed5a5
* **server:** integrate Temporal, SQS, and Kafka adapters bb9b493
* **server:** wire agent hub and Celery config into server 7693a41
* **server:** wire all components into server startup 2cea253
* **server:** wire GraphQL dev mode from config 42cd4e5
* **server:** wire PostgreSQL SLO store 5944b18
* **sidekiq:** add real Redis polling with demo mode fallback 4989266
* **sidekiq:** scan retry set for retrying job events de69dcf
* **slo:** add adaptive SLO burn-rate alerting 94b5423
* **slo:** add SLI computation and error budget engine f9b8466
* **sqs:** add AWS SQS queue adapter 26dc2dd
* **sse:** filter events by caller workspace f1204e9
* **statuspage:** add status page generator e8bfeee
* **store:** add envelope time-series table and store 707ebc5
* **store:** add GetOwner method to OwnerStore interface 5529d35
* **store:** add GetRemediationPlan and filtered audit queries 8afa4e8
* **store:** add ListWorkersByPoolIDs batch query c65d223
* **store:** add PostgreSQL store stub with schema migrations 47a5484
* **store:** add SLO store interface and memory implementation 14f2f54
* **store:** add workspace-scoped store wrappers for tenant isolation d060b87
* **store:** define repository interfaces 0893c0d
* **store:** implement in-memory store 7e7611d
* **store:** implement workspace-scoped filtering in memory store 25636c0
* **streaming:** enforce auth and harden SSE/WebSocket endpoints 53e9f88
* **temporal:** add Temporal workflow adapter 97f46d8
* **tenant:** add enforcement middleware and RBAC roles 9dd53ca
* **tenant:** add multi-tenant workspace management 1ae5e04
* **tenant:** add quota enforcement and usage metering 85172d1
* **tenant:** add RBAC, rate limiting, and cross-tenant guard 876e146
* **tenant:** extract workspace ID from JWT claims and scoped API keys 26166ff
* **terraform:** add AWS RDS module for production postgres bcc13c0
* **topology:** add graph visualization builder and HTTP handler d778f0c
* **trace:** add cross-queue transaction tracing e119313
* **traces:** add workspace-scoped trace filtering d693c48
* **warroom:** add incident war room with shared timeline 7bece8c
* **warroom:** add real-time sync hub for incident war rooms fac17d4
* **warroom:** add workspace-scoped room isolation ab0d91d
* **websocket:** add workspace isolation and harden origin validation cb0d4bd


### Performance Improvements

* **graphql:** add default result limit to list resolvers de01d79
* **graphql:** batch worker lookup by pool IDs fdb2f40
* **mcp:** cap snapshot query results to 500 items 66c4b83
* **postgres:** configure connection pool limits 0715f7c
* **server:** add HTTP server timeouts and size limits e19eca6
# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]


### Added

- **agent-hub**: require authentication for connection listing

- **controlplane**: harden admin check and enforce workspace scoping

- **rest**: enforce workspace isolation on incident endpoints

- **mcp**: scope snapshots by workspace and validate Bearer tokens

- **graphql**: enforce workspace isolation on queries and subscriptions

- **websocket**: add workspace isolation and harden origin validation

- **sse**: filter events by caller workspace

- **api**: enforce workspace isolation for key creation and listing

- **mcp**: validate API keys against KeyStore

- **graphql**: enforce RBAC on mutations and queries

- **helm**: move database DSN from configmap to secret

- **make**: add check-fast target for pre-commit hooks

- **make**: add seed-all target for full-stack demo mode

- **finops**: add cost optimization engine

- **remediation**: add Kubernetes and cloud executors

- **plugin**: add plugin runtime lifecycle management

- **slo**: add adaptive SLO burn-rate alerting

- **audit**: add advanced compliance reporting

- **detect**: add ML-based anomaly detection

- **notify**: add multi-level escalation chains

- **api**: add correlation graph endpoints

- **graph**: add incident correlation engine

- **dashboard**: add topology and playbooks to sidebar

- **dashboard**: add live topology graph view

- **dashboard**: add playbook builder and management page

- **sdk**: add Python worker instrumentation

- **sdk**: add Node.js worker instrumentation

- **agent**: add edge agent binary for remote polling

- **operator**: add Kubernetes CRD reconciler with tests

- **billing**: add Stripe billing manager

- **notify**: add OpsGenie subscriber with on-call routing

- **tenant**: add RBAC, rate limiting, and cross-tenant guard

- **otel**: add span-to-envelope mapper and tracer export

- **sidekiq**: scan retry set for retrying job events

- **celery**: add Redis Sentinel, connection pooling, and task result tracking

- **postgres**: add migration tracking, rollback, transactions, and seed data

- **server**: wire PostgreSQL SLO store

- **server**: add exponential backoff to adapter polling

- **postgres**: implement SLO and maintenance window stores

- **clock**: add clock abstraction for deterministic testing

- **federation**: add workspace scoping to mesh endpoints

- **compliance**: filter compliance evidence by workspace

- **replay**: enforce workspace isolation on replay sessions

- **traces**: add workspace-scoped trace filtering

- **fingerprints**: add workspace-scoped fingerprint filtering

- **queues**: enforce workspace ownership on queue endpoints

- **cost**: add workspace isolation for cost endpoints

- **api**: add workspace-scoped deployment filtering

- **alerts**: add workspace isolation and snooze duration limits

- **controlplane**: enforce admin-only access on sensitive routes

- **replay**: add workspace ID to replay session model

- **auth**: expand RBAC permissions for viewer and operator roles

- **streaming**: enforce auth and harden SSE/WebSocket endpoints

- **warroom**: add workspace-scoped room isolation

- **domain**: add Level method for role privilege comparison

- **make**: add developer workflow targets and enhance doctor checks

- **sdk**: add embeddable widgets SDK with queue health and SLO gauge

- **dashboard**: add dark mode toggle and new nav items to sidebar

- **dashboard**: add pages for traces, SLOs, cost, and war rooms

- **dashboard**: add API client types and functions for traces

- **dashboard**: add visualization components for ops monitoring

- **dashboard**: add reusable UI primitives (Badge, Button, Card)

- **k8s**: add autoscaler with CRD definitions and predictive scaling

- **mcp**: add trace and replay tool calls to MCP server

- **api**: wire new engines into handler and register all routes

- **api**: add REST handlers for federation mesh and war rooms

- **api**: add REST handlers for alert routing, fingerprints, and compliance

- **api**: add REST handlers for transaction traces and time-travel replay

- **warroom**: add real-time sync hub for incident war rooms

- **audit**: add compliance reporting for SOC2 and ISO 27001

- **replay**: add time-travel debugging engine

- **federation**: add mesh networking with CRDT-based state sync

- **detect**: add anomaly fingerprinting with similarity matching

- **notify**: add intelligent alert routing with fatigue detection

- **server**: wire agent hub and Celery config into server

- **controlplane**: add agent hub with push API and onboarding flow

- **tenant**: add quota enforcement and usage metering

- **notify**: add alert manager with dedup, snooze, and severity routing

- **k8s**: add CRD reconciler with KEDA ScaledObject generation

- **plugin**: add submission workflow, version compatibility, and SDK info

- **chatops**: add production, DLQ, and capacity query handlers

- **otel**: add W3C trace context propagation and observability metrics

- **config**: add Redis connection and demo mode options for Celery adapter

- **celery**: implement real Redis polling with queue discovery

- **adapters**: add Redis Sentinel and connection pool support for BullMQ and Sidekiq

- **config**: add env overrides for Kubernetes, Temporal, SQS, and Kafka adapters

- **api**: add plugin, playbook, cascade, and WebSocket OpenAPI spec

- **mcp**: require authentication on MCP endpoint

- **playbook**: add workspace isolation to playbook endpoints

- **federation**: add workspace isolation to federation endpoints

- **store**: add GetRemediationPlan and filtered audit queries

- **api**: enforce workspace isolation on SLOs

- **api**: enforce workspace isolation on queues and jobs

- **api**: enforce workspace isolation on API key operations

- **auth**: add workspace-scoped key lookup methods

- **api**: add workspace-scoped access control to incidents and remediations

- **policy**: add policy validation and matching helpers

- **audit**: add audit entry validation and filtering helpers

- **server**: integrate OTel bridge, control plane, and adapter configs

- **api**: add playbook, cascade, and capacity plan REST endpoints

- **api**: add plugin management and marketplace endpoints

- **api**: add WebSocket streaming with dynamic filter updates

- **controlplane**: expand API with user management and provisioning

- **playbook**: add registration, execution lifecycle, and rollback

- **forecast**: add capacity planning with SLO violation predictions

- **detect**: implement cross-queue cascade correlation engine

- **adapters**: enhance Temporal, SQS, Kafka, and Sidekiq adapters

- **bullmq**: add Redis auth, TLS, queue discovery, and demo mode

- **config**: add OpenTelemetry and extended adapter configurations

- **tenant**: add enforcement middleware and RBAC roles

- **store**: implement workspace-scoped filtering in memory store

- **domain**: add workspace isolation to query filters

- **api**: expand OpenAPI spec with all v1 endpoints

- **otel**: implement OTLP HTTP batch export

- **auth**: add granular RBAC permissions and GetAPIKey helper

- **cli**: add apply and drift check commands

- **gitops**: add declarative policy engine with YAML loading

- **canary**: add synthetic canary probe engine

- **warroom**: add incident war room with shared timeline

- **sampling**: add payload sampling with PII redaction

- **otel**: add OTLP-compatible metrics and trace exporter

- **statuspage**: add status page generator

- **trace**: add cross-queue transaction tracing

- **graph**: add automatic dependency discovery

- **detect**: add maintenance window incident suppression

- **detect**: add configuration drift detection engine

- **domain**: add maintenance window entity and store interface

- **sdk**: add Ruby SDK with idiomatic client

- **sdk**: add Node.js TypeScript SDK

- **sdk**: add Python SDK with retry logic and typed models

- **sdk**: add Go SDK re-export wrapper

- **cli**: add plugin search, list, and install commands

- **api**: wire clustering, SLO, replay, cost, federation, and NLQ endpoints

- **plugin**: add marketplace client and local plugin management

- **chatops**: add natural language query parser

- **federation**: add multi-cluster federation hub with vector clocks

- **finops**: add cost attribution engine with anomaly detection

- **replay**: add append-only event log and point-in-time replay

- **slo**: add SLI computation and error budget engine

- **store**: add SLO store interface and memory implementation

- **detect**: add deployment-incident change correlation

- **detect**: add fingerprint-based incident clustering engine

- **adapter**: add per-adapter quality metrics tracker

- **domain**: add SLO, SLI, and ErrorBudget types

- **domain**: add incident clustering and deployment metadata types

- **mcp**: add remediation execute and approve tool calls

- **api**: add forecast, root-cause, workspace, and playbook endpoints

- **server**: integrate Temporal, SQS, and Kafka adapters

- **config**: add Temporal, SQS, and Kafka adapter configuration

- **controlplane**: add SaaS control plane with OAuth and billing

- **kafka**: add Kafka consumer group lag adapter

- **sqs**: add AWS SQS queue adapter

- **temporal**: add Temporal workflow adapter

- **adapter**: add OTel span ingestion adapter

- **otel**: add OpenTelemetry tracing infrastructure

- **tenant**: add multi-tenant workspace management

- **plugin**: add plugin registry with manifest validation

- **playbook**: add YAML-driven incident response playbook engine

- **remediation**: add remediation engine with circuit breaker

- **forecast**: add Holt-Winters exponential smoothing for queue predictions

- **graph**: add dependency graph with root cause analysis engine

- **terraform**: add AWS RDS module for production postgres

- **helm**: enhance chart with auth, postgres, and adapter config

- **helm**: add postgres deployment and service account templates

- **server**: integrate postgres, auth, metrics, and new API endpoints

- **graphql**: add subscription handler over SSE

- **notify**: add Slack and PagerDuty incident notifications

- **middleware**: add RBAC authentication middleware

- **kubernetes**: add Kubernetes Job and Pod adapter

- **sidekiq**: add real Redis polling with demo mode fallback

- **metrics**: add time-series metrics store with rollup aggregation

- **auth**: add API key management with role-based access

- **config**: add auth, notifications, and kubernetes adapter configs

- **postgres**: implement full PostgreSQL store with migrations

- **dashboard**: improve accessibility with ARIA attributes

- **helm**: add ingress resource template

- **cli**: add --format flag for JSON output

- **rest**: add Prometheus-compatible metrics endpoint

- **notify**: add webhook notification subscriber

- **normalize**: log warning for unknown entity types

- **rest**: expose dropped events count in health check

- **store**: add ListWorkersByPoolIDs batch query

- **helm**: add liveness and readiness probes

- **domain**: add JobID field to JobFilters

- **store**: add GetOwner method to OwnerStore interface

- **adapter**: add HMAC-SHA256 webhook signature verification

- **dashboard**: add security headers to Next.js config

- **domain**: add Valid() methods to all enum types

- **config**: add API key and rate limit configuration

- **middleware**: add security headers, API key auth, and rate limiter

- **server**: wire GraphQL dev mode from config

- **config**: add DevMode field and environment variable overrides

- **dashboard**: add global error boundary component

- **config**: add configuration validation with detailed errors

- **cli**: add --debug flag with verbose HTTP logging

- **dashboard**: implement queue, worker, incident, and policy pages

- **dashboard**: add shared components and API client

- **dashboard**: initialize Next.js app with Tailwind and TanStack Query

- **cli**: add standalone adapter binaries

- **cli**: add cobra-based CLI with serve, query, and mcp commands

- **server**: wire all components into server startup

- **api**: implement MCP server with read-only tools

- **api**: implement GraphQL API with nested resolvers

- **api**: implement REST API handlers and router

- **middleware**: add logging, CORS, recovery, and request ID

- **config**: add YAML configuration support

- **detect**: add stalled queue, heartbeat, and dead-letter detectors

- **detect**: implement backlog growth and retry storm detectors

- **detect**: add detector interface and engine

- **normalize**: implement event normalization engine

- **bus**: implement in-process event bus

- **adapter**: add generic webhook adapter

- **adapter**: implement Sidekiq, Celery, and BullMQ adapters

- **adapter**: add adapter interface and registry

- **store**: add PostgreSQL store stub with schema migrations

- **store**: implement in-memory store

- **store**: define repository interfaces

- **domain**: add envelope, filters, and response types

- **domain**: add core entity types and enums


### Fixed

- **sse**: use RemoteAddr only to prevent IP spoofing on rate limits

- **controlplane**: require workspace_id when listing agent tokens

- **postgres**: sanitize queue_id filter in incident queries

- **kubernetes**: handle JSON marshal errors in CRD generators

- **adapters**: log Redis errors in bullmq and celery polling

- **sidekiq**: handle ignored Redis and JSON errors

- **make**: improve doctor target and default goal

- **notify**: copy alert group fields before releasing mutex

- **notify**: add timing buffer to snooze test assertion

- **replay**: handle corrupted envelopes in time-travel engine

- **goroutine**: add panic recovery to background goroutines

- **server**: use safeGo helper for adapter polling goroutine

- **postgres**: improve error handling across store layer

- **incidents**: validate suppression duration and add default

- **rbac**: log denied routes for observability

- **plugins**: validate plugin name and version URL parameters

- **apikeys**: prevent privilege escalation on API key creation

- handle json.Marshal errors across websocket, sampling, and warroom

- **sidekiq**: use done channel for stream test synchronization

- **postgres**: handle json.Marshal errors in store layer

- **rbac**: reject API keys without workspace scope

- **rest**: return error response on cost computation failure

- **warroom**: stabilize time-dependent test

- **webhook**: add SSRF protection and enforce HTTPS scheme

- **sse**: add per-IP connection limit and max duration

- **controlplane**: sanitize errors and add request body limits

- **api**: sanitize error messages in HTTP responses

- **rbac**: require path boundary in exempt path matching

- **statuspage**: validate CORS origin against allowlist in widget handler

- **rbac**: warn on API keys with empty WorkspaceID

- **auth**: add path boundary check and expand operator permissions

- **kubernetes**: log warning when TLS verification is disabled

- **helm**: enforce SSL and require explicit postgres password

- **ci**: exclude node_modules from Go test coverage

- **sqs**: log parse errors instead of silently ignoring them

- **rest**: reorder middleware so rate limiting runs before auth

- **chatops**: log store errors in system summary handler

- **trace**: log store errors in trace assembler

- **otel**: log unimplemented batch export instead of silently discarding

- **helm**: require postgres password in configmap template

- **internal**: log errors instead of silently discarding them

- **docs**: replace hardcoded absolute paths with relative paths

- **website**: add healthchecks and parameterize docker-compose

- **conduct**: add contact information for reporting

- **server**: warn when postgres driver is configured but unimplemented

- **store**: add empty ID validation and deep-clone entities

- **adapter**: log HTTP server shutdown errors

- **mcp**: harden request handling and response encoding

- **rest**: use pre-marshaled JSON buffer in writeJSON helper

- **api**: harden REST endpoints against abuse

- **cli**: add timeout to HTTP client

- **server**: add ReadTimeout to HTTP server config

- **adapter**: cap webhook buffer and batch size

- **mcp**: clamp integer arguments to safe range

- **graphql**: handle consecutive backslashes in depth checker

- **server**: apply shared middleware to GraphQL and MCP endpoints

- **store**: cap in-memory audit log to prevent unbounded growth

- **graphql**: add query depth limiting and enum validation

- **dashboard**: tighten CSP by removing unsafe-eval

- **middleware**: add HSTS header to security middleware

- **docker**: run dashboard container as non-root user

- **middleware**: harden rate limiter with trusted proxies

- **adapter**: enforce Content-Type check and use crypto/rand

- **rest**: harden input validation and response encoding

- **mcp**: validate enum inputs and enable HTML escaping

- **mcp**: sanitize snapshot error responses

- **graphql**: sanitize error messages and limit request body size

- **rest**: harden request body limits and sanitize error responses

- **cli**: improve error message when server is unreachable

- **bus**: add dropped event tracking and warning logs

- **api**: handle JSON encoding errors in MCP and REST handlers

- **adapter**: handle JSON encoding errors in generic adapter

- **api**: handle audit entry errors in remediation handlers


### Changed

- **remediation**: split executors into per-technology files

- **notify**: split escalation module into focused files

- **server**: replace sync.WaitGroup with errgroup

- **middleware**: export API key context key for test helpers

- **api**: use writeError helper for consistent error responses

- **notify**: rename OnCallRotation to ScheduleRotationSlot

- **rest**: convert allowedActionParams var to function

- **rest**: extract handler methods into dedicated files

- **mcp**: extract tool definitions into dedicated file

- **server**: extract detection engine and API mux builders

- **api**: extract ListWorkers handler into dedicated file

- **config**: extract type definitions into dedicated files

- **adapter**: return done channel from Stream for graceful shutdown

- **domain**: omit empty details in ErrorResponse

- **store**: split global mutex into per-entity RWMutex

- **server**: table-driven adapters and graceful goroutine shutdown

- **rest**: move plugin registry to Handler instance

- **rest**: extract test helpers into shared testutil

- **graphql**: extract type definitions into separate file

- **sampling**: migrate to math/rand/v2

- **controlplane**: extract types and HTTP handlers into separate files

- **server**: extract registerAdapter helper and reorder middleware

- **graphql**: replace per-type extractors with generic extractValue

- **rest**: extract handler utilities into separate file

- **server**: add panic recovery and RBAC to shared middleware

- **rest**: extract handler methods into domain-specific files

- **postgres**: extract store methods into dedicated files

- **store**: extract memory store into per-entity files

- **api**: use targeted queries for owner and attempt lookups

- **rest**: introduce RouterConfig and wire security middleware

- **graphql**: add functional options and schema field descriptions

- **detect**: remove default detector registration from engine

- **middleware**: migrate to structured logging with slog


### Performance

- **graphql**: batch worker lookup by pool IDs

- **postgres**: configure connection pool limits

- **graphql**: add default result limit to list resolvers

- **mcp**: cap snapshot query results to 500 items

- **server**: add HTTP server timeouts and size limits


### Documentation

- **adr**: renumber adapter and store decision records

- **contributing**: document SDK directory and pre-commit options

- **config**: clarify WG_DEV_MODE behavior

- **deploy**: add production operations guide

- **troubleshooting**: add adapter, database, CORS, and MCP troubleshooting guides

- **config**: document dashboard NEXT_PUBLIC_API_URL setting

- **cli**: document plugin, apply, and drift commands

- **sdks**: add resource links to SDK READMEs

- **openapi**: add response schemas for analytics, SLO, cost, and federation endpoints

- **k8s**: add Kubernetes CRD deployment guide

- **readme**: expand REST API and MCP tools reference tables

- **mcp**: document trace, list_traces, and replay tools

- **rest-api**: document alerts, fingerprints, and operational APIs

- **rest-api**: document war rooms and time-travel replay APIs

- **readme**: add new adapters to feature list and architecture

- **changelog**: update OpenAPI endpoint count to 90+

- **contributing**: document new Makefile targets and commit message format

- move GTM_PLAN and PRD into docs/ directory

- **deploy**: add Helm chart and Terraform module READMEs

- **sdks**: add README for Go, Node, Python, and Ruby SDKs

- **examples**: add README for Kubernetes, Temporal, SQS, and Kafka examples

- **examples**: add README for BullMQ, Celery, and Sidekiq examples

- **guides**: document Kubernetes, Temporal, SQS, and Kafka adapters

- **sampling**: clarify reservoir sampling and helper function comments

- **api**: add REST API docs for plugins, playbooks, cascade, and WebSocket

- **guides**: add playbooks guide

- **guides**: add plugin system guide

- **config**: document OpenTelemetry env vars and config-only fields

- **examples**: add adapter docker-compose examples

- **adr**: add architecture decision records

- **contributing**: document pkg vs internal boundary and new make targets

- **readme**: add troubleshooting section

- **changelog**: add unreleased changes

- document all Makefile targets in README and CONTRIBUTING

- **website**: document native Slack and PagerDuty notification channels

- **website**: document Kubernetes, Temporal, SQS, and Kafka adapters

- **website**: document all new REST API endpoints

- **website**: document execute_remediation and approve_plan MCP tools

- **website**: document GraphQL SSE subscriptions

- **cmd**: add GoDoc comments to CLI and server entrypoints

- add GoDoc comments to exported types

- **adr**: add architecture decision records

- **website**: add webhook notifications configuration guide

- **website**: add postgres stub warning to server config

- **dashboard**: rewrite README with architecture and API docs

- **readme**: expand CLI examples and add postgres driver warning

- **env**: document dev mode, auth, and rate limit variables

- **api**: add GoDoc comment to NewRouter constructor

- **normalize**: add GoDoc comments to normalizer

- **middleware**: add GoDoc comments to HTTP middleware

- **detect**: add GoDoc comments to detection engine

- **adapter**: add GoDoc comments to adapter package

- **troubleshooting**: add system limits and quotas table

- **kubernetes**: add resource limits, CORS, and ingress config

- **contributing**: add development Makefile targets

- **server-config**: document authentication and rate limiting

- **architecture**: document EventBus publish/subscribe layer

- **graphql**: add type reference and operational limits

- **cli**: expand CLI reference with flags and output formats

- **quickstart**: update Go and Node.js version requirements

- **website**: document server security settings and env var reference

- **website**: add Celery and BullMQ config reference tables

- **server**: add GoDoc comment to Run entry point

- **middleware**: expand GoDoc comment for RateLimiter

- **config**: add GoDoc comments to configuration types

- **bus**: add GoDoc comments to EventBus API

- **website**: document /metrics endpoint

- **website**: add MCP tool input schemas

- **readme**: add CLI examples and metrics endpoint

- **openapi**: add /metrics endpoint to OpenAPI spec

- **rest**: add GoDoc comments to API handler

- **detect**: add GoDoc comments to detectors

- **store**: add GoDoc comments to store interfaces

- **domain**: add GoDoc comments to enum types

- **domain**: add GoDoc comments to entity types

- **readme**: add dashboard screenshot preview

- **api**: add OpenAPI 3.1 specification

- add Contributor Covenant Code of Conduct

- **contributing**: add code conventions and update PR checklist

- **security**: add SECURITY.md with vulnerability reporting policy

- **changelog**: add CHANGELOG with initial release notes

- **readme**: add CI status badge

- **contributing**: add Node.js prerequisite and update detector guide

- add go-to-market plan

- **blog**: add blog posts and content strategy

- **website**: add documentation pages for all sections

- **website**: initialize Docusaurus site with custom landing page

- add CONTRIBUTING guide and Apache 2.0 LICENSE

- add README with architecture overview and quick start

- add product requirements document


### Testing

- add coverage for clock, config, detect, api, notify, slo, store

- use testify require for error assertions

- **domain**: add unit tests for domain types

- **detect**: remove unused import and init function

- **tenant**: add permission, metering, rate limiting, and RBAC tests

- **audit**: add advanced compliance report generator tests

- **store**: add audit entry filtered query tests

- **plugin**: add marketplace listing and version parsing tests

- **notify**: add PagerDuty subscriber tests

- **notify**: add webhook URL and destination IP validation tests

- **metrics**: add recorder snapshot and rollup tests

- **finops**: add cost optimizer recommendation tests

- **finops**: add cost engine run and compute tests

- **controlplane**: add initialization, plan tier, and user management tests

- **server**: add utility and lifecycle tests

- **remediation**: add executor and approval workflow tests

- **controlplane**: add billing manager tests

- **notify**: add escalation chain tests

- **graph**: add incident correlation engine tests

- **detect**: add ML anomaly detection buffer tests

- **detect**: add root cause analysis and cascade tests

- **middleware**: add RBAC context extraction tests

- **auth**: add permission checking tests

- **domain**: add table-driven enum validation and RoleLevel tests

- **domain**: add value object serialization round-trip tests

- add t.Parallel() to domain, graph, normalize, and policy tests

- **detect**: add t.Parallel() to all detector tests

- **replay**: add time-travel engine extended tests

- **websocket**: add frame read/write round-trip tests

- **rest**: add replay step handler tests

- **rest**: add playbook registration handler tests

- **rest**: add cascade analysis handler tests

- **chatops**: add extended parser handler tests

- **otel**: add trace context extraction tests

- **config**: add environment variable override tests

- **sqs**: add XML attribute parsing tests

- **celery**: add broker address parsing tests

- **warroom**: add sync and collaboration tests

- **tenant**: add multi-tenancy isolation tests

- **server**: add extended server handler tests

- **plugin**: add marketplace registry tests

- **metrics**: extend metric collection tests

- **notify**: add routing and alertmanager tests

- **controlplane**: add agent hub tests

- **k8s**: add scaler and reconciler unit tests

- **api**: add integration tests for new feature endpoints

- **postgres**: add integration tests for PostgreSQL store

- **sidekiq**: add comprehensive adapter poll tests

- add t.Parallel() to adapter, handler, and store tests

- **sdk**: add Go SDK client and event emission tests

- **server**: add adapter building and server lifecycle tests

- **rest**: add queue listing and remediation handler tests

- **graphql**: add query depth, complexity, and handler tests

- **controlplane**: add workspace provisioning and RBAC tests

- **notify**: add notification subscriber and dispatcher tests

- **metrics**: add metrics store recording and query tests

- **forecast**: add Holt-Winters and capacity planning tests

- **detect**: add dead letter surge detector tests

- **store**: add memory store CRUD and concurrency tests

- **bench**: add benchmarks for bus, normalize, and memory store

- **rest**: extend handler endpoint coverage

- **internal**: add gitops, collector, and statuspage tests

- **canary**: add canary framework extended tests

- **adapter**: add infrastructure adapter extended tests

- **adapter**: add message queue adapter extended tests

- **adapter**: add generic webhook adapter extended tests

- **plugin**: add marketplace client tests

- **warroom**: add leave room and notes tests

- **playbook**: add trigger matching tests

- **controlplane**: add HTTP handler tests

- **api**: add server util and REST handler extended tests

- **middleware**: add RBAC authorization tests

- **detect**: add change correlation tests

- **detect**: add heartbeat, retry storm, and stalled queue tests

- **normalize**: add helpers unit tests

- **api**: add MCP server extended tests

- **federation**: add federation hub tests

- **finops**: add pricing table and cost analyzer tests

- **slo**: add SLO computer tests

- **detect**: add cluster correlation tests

- **detect**: add detection engine tests

- **metrics**: add metrics store tests

- **store**: add replay event log tests

- **config**: add configuration validation tests

- **domain**: add domain model unit tests

- **chatops**: add command parser tests

- **api**: add GraphQL subscription detection tests

- **api**: add REST API key and SSE handler tests

- **notify**: add notification channel tests

- **detect**: add backlog growth detector tests

- **adapter**: add registry and metrics tracker tests

- **auth**: add API key store tests

- **store**: add memory store CRUD tests

- **adapter**: add generic adapter HTTP handler tests

- **detect**: add dead letter surge detector test case

- **dashboard**: add unit tests for UI components

- **cli**: add unit tests for CLI command structure

- **adapter**: add unit tests for Celery adapter

- **adapter**: add unit tests for BullMQ adapter

- **store**: add unit tests for memory audit store

- **middleware**: add unit tests for all middleware

- **api**: expand REST handler test coverage

- **dashboard**: add vitest setup and StatusBadge component tests

- **integration**: add end-to-end API integration tests

- **config**: add unit tests for environment variable overrides

- add normalize, detect, REST, GraphQL, and MCP tests

- add domain, store, adapter, and bus tests


### Maintenance

- **ci**: add dependabot config for SDK packages

- **deps**: add testify and errgroup dependencies

- **devcontainer**: add dev container configuration

- **server**: warn when authentication is disabled

- **hooks**: switch pre-commit to local make check-fast

- **make**: add lint-fix, docker-logs, and validate targets

- **vscode**: add shared editor settings

- **deploy**: add operator CRD definitions

- **env**: add adapter and otel env vars to .env.example

- **ci**: add govulncheck security scanning step

- **github**: add CODEOWNERS file

- add pre-commit hook configuration

- **ci**: add OpenAPI spec validation to CI pipeline

- **docker**: add healthcheck to server and dashboard containers

- **make**: add bench and install-tools targets

- **ci**: exclude node_modules from test run and ignore coverage.html

- **config**: add commented adapter and integration config examples

- **.gitignore**: add .env files to gitignore

- **dashboard**: add prettier configuration and format script

- **dependabot**: add npm ecosystem for website directory

- **make**: add fmt-all, check-all targets and improve seed output

- **release**: add sidekiq, celery, and bullmq adapter builds

- add .nvmrc for Node.js version management

- **build**: exclude node_modules from Go test commands

- add server binary to gitignore

- **ci**: bump test coverage threshold to 75%

- **dependabot**: add npm ecosystem for dashboard

- **ci**: bump test coverage threshold to 60%

- **makefile**: add setup and test-single targets

- **deps**: add go-redis v9 client dependency

- **version**: set pre-release version to 0.1.0

- **dashboard**: add @testing-library/user-event dependency

- **makefile**: simplify seed target to run server directly

- **deps**: add Dependabot configuration

- **ci**: add security scanning and coverage threshold

- **config**: set default CORS origin for local development

- **ci**: pin goreleaser to v2 release line

- **ci**: pin golangci-lint to v1.64.5

- **docker**: parameterize postgres credentials

- **helm**: add pod security context and CORS templating

- **ci**: add dashboard test step to CI workflow

- **make**: add test, doctor targets and improve run-all

- **dashboard**: add .env.example for local development

- **ci**: add release workflow with GoReleaser

- **github**: add issue and pull request templates

- **make**: add install-hooks target with pre-commit hook

- **vscode**: add debug launch configurations

- **dev**: add air hot-reload config and make dev target

- **docker**: add health checks for server and dashboard

- **make**: add help, run-all, seed targets and descriptions

- **ci**: add dashboard build and lint job

- **dashboard**: pin Node.js version with .nvmrc

- **gitignore**: track vscode extensions and ignore cli binary

- **docker**: bump Go version to 1.26 in Dockerfile

- **make**: add check and test-coverage targets, use golangci-lint

- **ci**: add GitHub Actions CI workflow

- **lint**: add golangci-lint configuration

- add .env.example with documented defaults

- add .editorconfig for consistent coding style

- add .gitignore and .dockerignore

- add Helm chart for Kubernetes deployment

- add Dockerfile, Docker Compose, and Makefile

- initial project scaffolding

## [0.1.0] - 2026-05-03

This is the first tagged release of WorkerGraph, capturing the current feature set as a baseline.

### Added

- Core monitoring server with REST, GraphQL, WebSocket, and SSE APIs
- Adapter framework with Sidekiq, Celery, BullMQ, Kubernetes, Temporal, SQS, Kafka, and OTEL support
- Anomaly detection engine with backlog growth, retry storms, and stalled queue detectors
- Incident management with severity classification and lifecycle tracking
- Webhook notifications with Slack, PagerDuty, OpsGenie, and generic webhook channels
- Alert manager with deduplication, snooze, escalation chains, and maintenance windows
- Dashboard web UI with topology view, playbook builder, and real-time updates
- Go SDK, Python SDK, and Node.js SDK for worker instrumentation
- Edge agent for remote adapter polling
- GitOps-based policy management (Detector, Playbook, SLO, RoutingRule, Baseline)
- Canary probe framework for proactive queue health monitoring
- Status page data generation with embeddable widgets
- Natural language query engine for conversational operations
- Kubernetes operator with CRD reconciler
- Helm chart, raw K8s manifests, and Terraform (AWS RDS) deployment options
- Docker Compose examples for all supported adapters
- GitHub Actions CI/CD and GoReleaser configuration
