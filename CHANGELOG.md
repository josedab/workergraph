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

## [0.5.0] - 2026-09-17

### Added

- **agent**: add edge agent binary for remote polling
- **sdk**: add Python worker instrumentation SDK
- **sdk**: add Node.js worker instrumentation SDK
- **graph**: add incident correlation engine
- **api**: add correlation graph and query endpoints
- **api**: add correlation graph and query endpoints to OpenAPI spec
- **notify**: add multi-level escalation chains
- **detect**: add ML-based anomaly detection
- **audit**: add advanced compliance reporting
- **slo**: add adaptive SLO burn-rate alerting
- **plugin**: add plugin runtime lifecycle management
- **remediation**: add Kubernetes and cloud executors
- **finops**: add cost optimization engine
- **dashboard**: add live topology graph view
- **dashboard**: add playbook builder and management page
- **dashboard**: add topology and playbooks to sidebar

### Changed

- **graphql**: enforce RBAC on mutations and queries
- **mcp**: validate API keys against KeyStore
- **helm**: move database DSN from configmap to secret

### Fixed

- **sse**: use RemoteAddr only to prevent IP spoofing on rate limits
- **controlplane**: require workspace_id when listing agent tokens
- **postgres**: sanitize queue_id filter in incident queries
- **kubernetes**: handle JSON marshal errors in CRD generators
- **adapters**: log Redis errors in bullmq and celery polling
- **sidekiq**: handle ignored Redis and JSON errors

### Security

- **rest**: enforce workspace isolation on incident endpoints
- **mcp**: scope snapshots by workspace and validate Bearer tokens
- **graphql**: enforce workspace isolation on queries and subscriptions
- **websocket**: add workspace isolation and harden origin validation
- **sse**: filter events by caller workspace
- **api**: enforce workspace isolation for key creation and listing
- **controlplane**: harden admin check and enforce workspace scoping
- **agent-hub**: require authentication for connection listing

## [0.4.0] - 2026-08-18

### Added

- **warroom**: add real-time sync hub for incident war rooms
- **replay**: add time-travel debugging engine
- **federation**: add mesh networking with CRDT-based state sync
- **detect**: add anomaly fingerprinting with similarity matching
- **notify**: add intelligent alert routing with fatigue detection
- **notify**: add alert manager with dedup, snooze, and severity routing
- **k8s**: add CRD reconciler with KEDA ScaledObject generation and predictive autoscaling
- **plugin**: add submission workflow, version compatibility, and SDK info
- **chatops**: add production, DLQ, and capacity query handlers
- **audit**: add compliance reporting for SOC2 and ISO 27001
- **controlplane**: add agent hub with push API and onboarding flow
- **tenant**: add quota enforcement and usage metering
- **sdk**: add embeddable widgets SDK with queue health and SLO gauge
- **dashboard**: add pages for traces, SLOs, cost, and war rooms
- **dashboard**: add reusable UI primitives (Badge, Button, Card)
- **dashboard**: add visualization components for ops monitoring
- **dashboard**: add dark mode toggle and new nav items to sidebar
- **api**: add REST handlers for federation mesh, war rooms, alerts, fingerprints, and compliance
- **api**: add REST handlers for transaction traces and time-travel replay
- **mcp**: add trace and replay tool calls to MCP server

### Changed

- **streaming**: enforce auth and harden SSE/WebSocket endpoints
- **warroom**: add workspace-scoped room isolation
- **make**: add developer workflow targets and enhance doctor checks

### Fixed

- **make**: improve doctor target and default goal
- **notify**: copy alert group fields before releasing mutex
- **replay**: handle corrupted envelopes in time-travel engine
- **goroutine**: add panic recovery to background goroutines
- **server**: use safeGo helper for adapter polling goroutine
- **postgres**: improve error handling across store layer
- **incidents**: validate suppression duration and add default

## [0.3.0] - 2026-07-30

### Added

- **api**: add WebSocket streaming with dynamic filter updates
- **api**: add plugin management and marketplace endpoints
- **api**: add playbook, cascade, and capacity plan REST endpoints
- **api**: expand OpenAPI spec with all v1 endpoints
- **api**: add plugin, playbook, cascade, and WebSocket OpenAPI spec
- **api**: add workspace-scoped access control to incidents and remediations
- **otel**: implement OTLP HTTP batch export and W3C trace context propagation
- **auth**: add granular RBAC permissions and GetAPIKey helper
- **auth**: add workspace-scoped key lookup methods
- **playbook**: add registration, execution lifecycle, and rollback
- **forecast**: add capacity planning with SLO violation predictions
- **detect**: implement cross-queue cascade correlation engine
- **adapters**: enhance Temporal, SQS, Kafka, and Sidekiq adapters
- **bullmq**: add Redis auth, TLS, queue discovery, and demo mode
- **adapters**: add Redis Sentinel and connection pool support for BullMQ and Sidekiq
- **config**: add OpenTelemetry and extended adapter configurations
- **config**: add env overrides for Kubernetes, Temporal, SQS, and Kafka adapters
- **tenant**: add enforcement middleware and RBAC roles
- **store**: implement workspace-scoped filtering in memory store
- **domain**: add workspace isolation to query filters
- **controlplane**: expand API with user management and provisioning

### Changed

- **mcp**: require authentication on MCP endpoint
- **rest**: introduce RouterConfig and wire security middleware
- **graphql**: add functional options and schema field descriptions
- **middleware**: migrate to structured logging with slog

### Security

- **api**: enforce workspace isolation on SLOs, queues, jobs, and API key operations
- **playbook**: add workspace isolation to playbook endpoints
- **federation**: add workspace isolation to federation endpoints
- **controlplane**: enforce admin-only access on sensitive routes

### Performance

- **graphql**: batch worker lookup by pool IDs
- **graphql**: add default result limit to list resolvers
- **mcp**: cap snapshot query results to 500 items
- **server**: add HTTP server timeouts and size limits

## [0.2.0] - 2026-06-15

### Added

- **postgres**: implement full PostgreSQL store with migrations
- **auth**: add API key management with role-based access
- **middleware**: add RBAC authentication middleware
- **kubernetes**: add Kubernetes Job and Pod adapter
- **temporal**: add Temporal workflow adapter
- **sqs**: add AWS SQS queue adapter
- **kafka**: add Kafka consumer group lag adapter
- **adapter**: add OTel span ingestion adapter
- **otel**: add OpenTelemetry tracing infrastructure
- **metrics**: add time-series metrics store with rollup aggregation
- **graph**: add dependency graph with root cause analysis engine
- **forecast**: add Holt-Winters exponential smoothing for queue predictions
- **remediation**: add remediation engine with circuit breaker
- **playbook**: add YAML-driven incident response playbook engine
- **plugin**: add plugin registry with manifest validation
- **tenant**: add multi-tenant workspace management
- **slo**: add SLI computation and error budget engine
- **finops**: add cost attribution engine with anomaly detection
- **federation**: add multi-cluster federation hub with vector clocks
- **replay**: add append-only event log and point-in-time replay
- **chatops**: add natural language query parser
- **trace**: add cross-queue transaction tracing
- **graph**: add automatic dependency discovery
- **detect**: add deployment-incident change correlation
- **detect**: add fingerprint-based incident clustering engine
- **detect**: add maintenance window incident suppression
- **detect**: add configuration drift detection engine
- **gitops**: add declarative policy engine with YAML loading
- **canary**: add synthetic canary probe engine
- **statuspage**: add status page generator
- **warroom**: add incident war room with shared timeline
- **sampling**: add payload sampling with PII redaction
- **sdk**: add Go, Python, Node.js, and Ruby SDKs
- **notify**: add Slack and PagerDuty incident notifications
- **graphql**: add subscription handler over SSE
- **controlplane**: add SaaS control plane with OAuth and billing
- **terraform**: add AWS RDS module for production postgres
- **helm**: add postgres deployment, service account templates, and ingress resource
- **cli**: add plugin search, list, and install commands
- **cli**: add apply and drift check commands
- **mcp**: add remediation execute and approve tool calls
- **api**: add forecast, root-cause, workspace, and playbook endpoints
- **api**: wire clustering, SLO, replay, cost, federation, and NLQ endpoints

### Changed

- **server**: integrate postgres, auth, metrics, Temporal, SQS, Kafka adapters, and new API endpoints
- **store**: split global mutex into per-entity RWMutex
- **server**: table-driven adapters and graceful goroutine shutdown
- **domain**: omit empty details in ErrorResponse

### Fixed

- **webhook**: add SSRF protection and enforce HTTPS scheme
- **sse**: add per-IP connection limit and max duration
- **controlplane**: sanitize errors and add request body limits
- **api**: sanitize error messages in HTTP responses
- **store**: add empty ID validation and deep-clone entities

## [0.1.0] - 2026-05-03

This is the first tagged release of WorkerGraph, capturing the core monitoring platform as a baseline.

### Added

- Core monitoring server with REST, GraphQL, and MCP APIs
- Adapter framework with Sidekiq, Celery, and BullMQ adapters plus generic webhook adapter
- In-process event bus for adapter-to-normalizer communication
- Event normalization engine for common data model
- Anomaly detection engine with backlog growth, retry storms, and stalled queue detectors
- In-memory operational graph store with PostgreSQL stub
- Incident management with severity classification and lifecycle tracking
- YAML configuration support with validation
- Middleware stack: logging, CORS, recovery, request IDs, security headers, API key auth, rate limiting
- Cobra-based CLI with serve, query, and mcp commands
- CLI flags: --debug, --format (JSON output)
- Dashboard web UI (Next.js) with queue, worker, incident, and policy pages
- Global error boundary, accessibility improvements, and security headers in dashboard
- Webhook notification subscriber
- Prometheus-compatible metrics endpoint
- HMAC-SHA256 webhook signature verification
- Helm chart with liveness/readiness probes and ingress resource
- OpenAPI 3.1 specification
- Docusaurus documentation website
- CONTRIBUTING guide, Apache 2.0 LICENSE, Code of Conduct, and SECURITY.md
- GitHub Actions CI/CD with GoReleaser release workflow
- Docker Compose examples for all supported adapters
