# WorkerGraph Architecture & Code Quality Audit (Phase 1)

Scope: full repository (~100k LOC Go across 40+ `internal/` packages, plus a
small `web/dashboard` Next.js app). This is a **read-only audit** — no source
files were modified to produce this report.

## Conventions already in use (refactor toward these, not toward generic defaults)

- **Store abstraction (ADR-0005):** fine-grained interfaces per entity in
  `internal/store/store.go` (e.g. `QueueStore`, `ResolutionStateStore`), with
  two implementations (`internal/store/memory`, `internal/store/postgres`)
  selected at startup by `database.driver`. Business logic depends only on
  interfaces; `internal/store/store.go` itself only imports `internal/domain`.
  Layering here is clean and should be preserved as the model for other
  boundaries.
- **Composition root pattern:** `internal/server/server.go` +
  `server_wiring.go` construct every subsystem (stores, adapters, detection
  engine, remediation engine, event bus) in one place and inject flat structs
  into `rest.NewHandler`. `internal/api/rest.Handler` (40 fields) follows the
  *same* pattern rather than being an accidental god object — this is this
  codebase's established idiom for its API facade.
- **Adapter contract:** `adapter.Adapter` interface (`Name`, `Kind`, `Poll`,
  `Stream`, `Health`) implemented per job-system technology
  (`internal/adapter/{sidekiq,celery,bullmq,kubernetes,...}`), registered via
  `internal/adapter.Registry`. `Stream` is conventionally a ticker-driven
  wrapper around `Poll`.
- **Config:** single `config.Config` struct, YAML + `WG_*` env overrides,
  validated centrally in `Config.Validate()`. `internal/config` has zero
  internal package dependencies (clean leaf package).
- **REST error handling:** shared `writeJSON`/`writeError`/`writeStoreError`
  helpers in `internal/api/rest/handler_utils.go`, used consistently across
  `handler_*.go`.
- **Testing:** `testify` (`require`/`assert`), table-driven tests, `sqlmock`
  for the postgres store, `httptest` for REST/CLI. CI gate: `go build`,
  `go vet`, `go test -race -cover`, a 75% total-coverage threshold, and
  `golangci-lint`.
- **ADRs** exist for major structural decisions (`docs/adr/0001`–`0006`) —
  new structural decisions from this refactor should get one too.

## 1. Summary

- Overall health is **good for a project this size**: clean domain/store
  layering, a real ADR trail, decent aggregate coverage (75.6%, right at the
  CI gate). Problems are concentrated, not systemic.
- **Single highest-leverage structural change:** `internal/notify/routing.go`'s
  `AlertRouter` (SRP-1) fuses rule matching, fatigue tracking, snoozing,
  escalation state, and channel dispatch into one type and one 83-line
  `Route` method that runs on every single alert in production — it is both
  the worst SRP violation and the one on the hottest path.
- Three genuine **correctness bugs** were found during this audit (not
  refactor targets — see §4 and Phase 2 rule 1): a circuit breaker deadlock
  risk, silently-swallowed poll errors in three adapters, and swallowed
  registration errors in the fleet agent.
- `internal/bootstrap` (272 lines + tests) is **fully dead code** — zero
  references outside its own package — and has already silently diverged
  from `internal/server` (missing the detection engine and remediation loop
  wiring that `server.go` has). This is a real "shotgun surgery in reverse"
  risk: someone will eventually edit the wrong copy.
- Test coverage gaps are **not random** — they cluster exactly where the
  correctness bugs live (`sidekiq` 45.8%, `celery` 46.2%, `internal/server`
  48.5%), which is itself a signal, not a coincidence.

## 2. Findings table

| ID | Location | Category | Severity | Cost | Size | Behavior risk |
|---|---|---|---|---|---|---|
| BUG-1 | `internal/circuitbreaker/circuitbreaker.go:199-206` (called with lock held from `RecordSuccess:121-135`, `RecordFailure:139-154`, `Reset:192-197`) | correctness — deadlock risk | **P0** | `transitionTo` invokes every registered listener callback while still holding `b.mu.Lock()`. Any listener that calls back into the same breaker (`GetState`, `Stats`, `RecordFailure`, etc.) deadlocks. Not a refactor target — bug, leave it (Phase 2 rule 1). | S | high (if fixed naively) |
| BUG-2 | `internal/adapter/sidekiq/sidekiq.go:452-476`; `internal/adapter/celery/celery.go` `Stream`; `internal/adapter/bullmq/bullmq.go` `Stream` | correctness — swallowed error | **P0** | `if err == nil { ...emit... }` — when `Poll` errors, the error is silently dropped, not logged, not surfaced via `Health`. A sustained Redis/broker outage makes the adapter silently stop producing events forever with no visible signal. Bug, leave it. | S | high (if fixed naively) |
| BUG-3 | `pkg/agent/fleet_health.go:83-85` (`NewFleetAgent` ignores `os.Hostname()` error); `~133-135` (`Run` logs but does not return registration failure) | correctness — swallowed error | P1 | Callers can believe the agent registered/started successfully when it didn't; silent operational drift. Bug, leave it. | S | medium |
| DEAD-1 | `internal/bootstrap/bootstrap.go` (272 lines) + `bootstrap_test.go` (59 lines) | dead code / divergent duplicate | P1 | Zero references anywhere outside its own package (verified via repo-wide grep). Duplicates `internal/server.Run`'s startup logic but is missing the detection engine and the entire remediation loop wiring added in recent work — a maintainer editing "the" server startup path could edit this instead and change nothing in production. | S | none (unreachable code) |
| SRP-1 | `internal/notify/routing.go:72-78` (`AlertRouter` struct) and `:119-198` (`Route`, 83 lines) | SRP / long function, hot path | **P1** | One type and one method span rule matching, fatigue tracking (`trackFatigue`), alert-state/escalation tracking (`trackAlertState`, `CheckEscalations`), and channel dispatch. Every alert flows through this; a change to escalation policy risks breaking fatigue suppression or delivery, and vice versa. | L | medium (needs characterization tests first) |
| SRP-2 | `internal/slo/adaptive.go:171-183` (`AdaptiveComputer` struct), `:234-344` (`ComputeAll`, 110 lines) | SRP / long function, hot path | P1 | Buffers, rolling-window SLI math, adaptive baseline computation, burn-rate breach detection, and result caching/store I/O are fused in one loop that runs on every SLO computation cycle. | L | medium |
| SRP-3 | `pkg/agent/fleet_health.go:19-30` (`FleetAgent`), `:245-260` (`FleetManager`) | SRP | P2 | Agent runtime (heartbeat, discovery) and fleet registry (staleness, upgrade orchestration) are two different reasons to change, fused into adjacent types in one 493-line file. | L | low |
| SRP-4 | `internal/federation/mesh.go:198-209` (`MeshHub` struct), methods through `:447` | SRP | P2 | Peer membership, CRDT mutation, gossip sync, and leader election in one struct/file. Lower current traffic than notify/slo, so lower urgency. | L | low |
| DUP-1 | `cmd/cli/main.go` `fetchAndPrint` (GET) and `postAndPrint` (POST), ~110 combined lines | genuine duplication | P1 | Both helpers independently build the URL, construct the request, run the same `connection-refused` special-casing, read the body, and do the same text/JSON formatting — differing only in HTTP method and body encoding. A bug fix (e.g. better error formatting) must currently be made twice. Self-introduced in a recent session. | S | low (both are covered by existing httptest-based CLI tests) |
| LONG-1 | `internal/api/rest/handler_remediations.go:21-83` (`PlanRemediation`, ~63 lines) | long function / mixed abstraction | P2 | Request validation, evidence synthesis, plan construction, persistence, and audit logging inline in one HTTP handler. | S | low |
| LONG-2 | `internal/api/rest/handler_incidents.go:150-233` (`IncidentAction`, ~84 lines) | long function / mixed abstraction | P2 | Branching state mutation, suppression logic, duration parsing, and audit side effects inline. | S | medium (state-mutation branches, worth characterization tests) |
| LONG-3 | `internal/api/rest/handler_queues.go:242-319` (`QueueCapacityPlan`, ~78 lines) | long function / mixed abstraction | P2 | Authz check, metrics lookup, forecast prep, and plan generation inline. | S | low |
| LAYER-1 | `internal/api/rest/handler_*.go`, `internal/api/graphql/graphql.go:132-264`, `internal/api/mcp/tools.go:59-198` | duplicated business-rule validation across 3 API surfaces | P1 | REST, GraphQL, and MCP each reimplement the same status/severity/technology enum validation and workspace-scoping rules instead of sharing one query/validation layer. A rule change (e.g. a new incident status) requires edits in 3+ files across 3 different packages/frameworks. | L (spans 3 packages) | high (uneven existing test coverage across the 3 surfaces) |
| ADP-1 | `internal/adapter/sidekiq/sidekiq.go` (524 lines), `celery/celery.go` (458), `bullmq/bullmq.go` (451), `kubernetes/kubernetes.go` (427) | SRP (per-file, not cross-file duplication) | P2 | Each file bundles config/bootstrap, client setup, polling, demo-data generation, streaming, and health/connection stats in one type. Real, but see §4 — do not merge these across technologies. | L each | low |
| UI-1 | `web/dashboard/src/components/LiveTopology.tsx` (344 lines, component body lines ~52-396) | missing seam (UI) | P2 | Data fetching (react-query), force-directed graph physics simulation math, canvas/SVG rendering, and interaction state all live in one component. The simulation math has no dependency on JSX and should be a `useForceLayout` hook. | M | low |
| COV-1 | `internal/adapter/sidekiq` (45.8%), `internal/adapter/celery` (46.2%), `internal/server` (48.5%), `cmd/cli` (56.9%), `internal/api/rest` (56.9%), `internal/bootstrap` (59.3%, all dead-code paths) | test gap | P2 (evidence, not a standalone refactor target) | Coverage is lowest exactly where BUG-1/BUG-2's silent-failure branches live, and in the dead `internal/bootstrap` package. Not something to "fix" wholesale in a refactor pass, but any characterization tests written in Phase 2 should target these files first. | — | — |

## 3. Proposed refactor sequence

Ordered so each step leaves `go build ./...`, `go vet ./...`, and
`go test ./...` green, and each is independently revertable. **Bug findings
(BUG-1, BUG-2, BUG-3) are intentionally excluded from this sequence** per
Phase 2 rule 1 — they're noted above and should be fixed in separate,
dedicated PRs with their own tests, not bundled into structural refactors.

1. **DEAD-1 — Delete `internal/bootstrap`.** Zero risk: nothing references it.
   Remove the package and its test file in one commit. This is the safest
   possible first step and immediately removes a divergent duplicate of
   server startup.
2. **DUP-1 — Unify `cmd/cli` HTTP helpers.** Extract a single
   `doRequest(ctx, method, serverURL, endpoint, body, format)` used by both
   the GET and POST call sites; `fetchAndPrint`/`postAndPrint` become thin
   wrappers (or are removed if all call sites can move directly). Existing
   `cmd/cli` httptest-based tests should catch any regression. Low risk, S.
3. **LONG-1/2/3 — Extract-method on the three long REST handlers.** One
   commit per handler (`PlanRemediation`, `IncidentAction`,
   `QueueCapacityPlan`): pull validation and business-logic blocks into
   named private helper functions in the same file, same package, same
   public signature. Because `internal/api/rest` is only at 56.9% coverage,
   write characterization tests for the specific branches being extracted
   *before* moving code (Phase 2 rule 2), especially for `IncidentAction`'s
   state-mutation branches (medium behavior risk).
4. **SRP-1 — Decompose `AlertRouter`.** Highest-leverage, highest-risk step.
   Requires characterization tests for `Route`, `trackFatigue`,
   `trackAlertState`, and `CheckEscalations` first (current coverage/behavior
   pinned), then extract fatigue-tracking and escalation-tracking into
   separate collaborators composed by `AlertRouter`, leaving its public API
   unchanged. Do this only after 1–3 are green, since it's the largest/riskiest
   step and benefits from a calm baseline.
5. **SRP-2 — Decompose `AdaptiveComputer.ComputeAll`.** Same
   characterize-then-extract approach: separate baseline/window bookkeeping
   from the per-SLO breach-detection orchestration. Independent of step 4;
   order between them doesn't matter, but do them one at a time.
6. **SRP-3 — Split `FleetAgent`/`FleetManager` concerns in `fleet_health.go`.**
   Lower urgency (P2, not a hot path); do last among the structural splits,
   and only if 1–5 landed cleanly with no surprises.

**Not included in this sequence** (see §4 for why): SRP-4 (federation mesh),
LAYER-1 (cross-API-surface validation unification), ADP-1 (per-adapter file
size).

## 4. Explicitly out of scope

- **Deduplicating the sidekiq/celery/bullmq/kubernetes adapter
  implementations (ADP-1).** They look structurally similar (config → client
  → poll → stream → health) but differ for real, technology-specific reasons
  (different wire protocols, auth models, client libraries). Forcing a
  shared abstraction across them would produce a leaky, lowest-common-
  denominator interface fighting the genuine per-vendor differences —
  incidental similarity, not genuine duplication. Confirmed by directly
  reading all four implementations.
- **Splitting `rest.Handler`'s 40-field struct into per-domain
  sub-handlers.** This matches the codebase's own established composition-root
  idiom (`internal/server` builds the same way). Refactoring it now would be
  ceremony, not value, and would ripple into every `handler_*.go` file's
  receiver type for no behavioral or maintainability gain.
- **LAYER-1 (unifying REST/GraphQL/MCP validation logic).** Real, verified
  duplication, but it spans three public API surfaces with uneven existing
  test coverage (GraphQL and MCP are less characterized than REST). Folding
  this into a mechanical, always-green, independently-revertable refactor
  sequence isn't realistic without its own dedicated test-first initiative.
  Flagged for future work, not this pass.
- **SRP-4 (`internal/federation/mesh.go` `MeshHub` split).** Genuine SRP
  violation, but this subsystem has comparatively low current usage/import
  surface versus the core detect→remediate hot path. Speculative refactor
  effort here is lower value than the hot-path work in steps 4–5. Revisit if
  federation usage grows.
- **Fixing BUG-1, BUG-2, BUG-3.** Per Phase 2 rule 1, these are bugs, not
  refactor targets. Noted in §2, left untouched, recommended as separate
  bugfix PRs with dedicated regression tests (each is easy to reproduce: a
  self-referential breaker listener for BUG-1; a forced `Poll` error for
  BUG-2; a mocked `os.Hostname()`/registration failure for BUG-3).
- **Merging the three overlapping remediation mechanisms** (manual
  remediation plans via `store.RemediationStore`, playbook executions via
  `internal/playbook.Engine`, and the autonomous `resolution_loop.go`). This
  is a product/architecture decision requiring explicit sign-off on which
  mechanism to keep or how to reconcile them — already flagged as such in
  prior work on this repo, not a mechanical refactor.
- **Raising coverage to near-100% or writing tests for every low-coverage
  package** (`sidekiq`/`celery` adapters at ~46%, `cmd/server`/`cmd/agent`
  with zero tests). Out of scope for a refactor pass; Phase 2 will only add
  the targeted characterization tests required for units actually being
  restructured (steps 3–6 above), per Phase 2 rule 2.
- **Closing the `cmd/adapters/*` "server forwarding not implemented yet"**
  stubs, or `playbook.Engine`'s nil-executor default. Feature gaps, not
  refactor targets.

---

## Phase 2 Implementation Status

All P0/P1 structural findings from the approved sequence were implemented.
Bug findings (BUG-1, BUG-2, BUG-3) were left untouched, exactly as planned.

| Finding | Status | Notes |
|---|---|---|
| DEAD-1 | **Done** | `internal/bootstrap/` (272+59 lines) deleted outright — zero references confirmed twice (before and immediately before deletion). |
| DUP-1 | **Done** | `cmd/cli/main.go`'s `fetchAndPrint`/`postAndPrint` now both delegate to one `httpRequestAndPrint` helper; both public wrapper signatures unchanged. |
| LONG-1 | **Done** | `PlanRemediation` → extracted `evidenceFromIncident` and `remediationStepsAndRollback`. 3 new characterization tests added first. |
| LONG-2 | **Done** | `IncidentAction` → extracted `applyIncidentAction` and `suppressionExpiry`. 7 new characterization tests added first (dismiss/resolved_at/suppression edge cases were previously untested). |
| LONG-3 | **Done** | `QueueCapacityPlan` → extracted `capacityHistoryFromDataPoints`, `currentCapacityState`, `capacitySLOThresholdsFromQuery`. 4 new characterization tests added first, exercising the success path (previously only the 422 "no data" path had a test). |
| SRP-1 | **Done** | Highest-risk step. `AlertRouter` decomposed into `fatigueTracker` (`fatigue_tracker.go`, new) and `alertStateTracker` (`alert_state_tracker.go`, new); `AlertRouter` now only owns rule matching + channel dispatch. All public method signatures unchanged. Coverage 86.4%→86.9%; stable across repeated `-race` runs. |
| SRP-2 | **Done** | `AdaptiveComputer.ComputeAll` → extracted `effectiveTarget`, `recordWindowedResults`, `detectBurnRateBreaches`. Exact same lock scope preserved (all three helpers documented as "callers must hold ac.mu", matching prior inline behavior — the pre-existing lock-held-during-I/O characteristic was deliberately *not* changed, since that would be a behavior change, not a refactor). Coverage 89.7%→89.9%. |
| SRP-3 | **Done, with an important caveat** | `pkg/agent/fleet_health.go` split into `fleet_agent.go` (`FleetAgent`) and `fleet_manager.go` (`FleetManager`) — pure move, no content changes; the two types had zero cross-references already. **However: `pkg/agent/` is not tracked by git at all** (confirmed via `git ls-files pkg/` returning zero results) — it's excluded by a `/pkg/` rule in this machine's *global* `~/.gitignore`, and nothing in the tracked codebase imports it. This refactor is verified working in the local working tree (builds, tests pass, stable under `-race`) but **will not appear in `git status`/`git diff`/any future commit**. Flagging this prominently since it may not be what you expect — if `pkg/agent` is meant to be part of this repo, the global gitignore rule is unintentionally hiding an entire directory from version control. |

### Verification summary
- `go build ./...` and `go vet ./...`: clean, after every step and at the end.
- `golangci-lint`: could not run — pre-existing environment issue in this
  sandbox (installed version incompatible with this repo's `.golangci.yml`
  config version), unrelated to this refactor. Relied on `go vet` + `gofmt`
  + the full test suite as a practical substitute throughout.
- Full test suite: green after every step. The **only** failures anywhere in
  the whole run are 4 pre-existing, confirmed-unrelated flaky tests, all in
  packages this refactor never touched: `internal/chaos`
  (`TestInject_CreatesExecution`, `TestInject_AllValidFaultTypes` — a race in
  `chaos.go`'s fault-completion goroutine), `internal/forecast`
  (`TestPatternCollector_WeeklyPatterns`), and `internal/slo`
  (`TestEvaluateMetrics/risk_score`, in `slo_test.go` testing the unrelated
  base `Computer` type). Each was independently reproduced and confirmed
  flaky in isolation, on files with no changes in this session.
- No new source files were added outside the approved sequence; no
  unrelated formatting/import-ordering changes were made (pre-existing
  `gofmt -l` misalignment in structs I didn't otherwise touch was
  deliberately left alone, per Phase 2 rule 5).
- **Nothing was committed**, per instruction. All changes are in the
  working tree only.

### What a reviewer should look at hardest
1. **SRP-1 (`internal/notify/`)** — the biggest, riskiest change. Specifically
   verify: (a) `alertStateTracker.checkEscalations`'s `findRule` callback is
   invoked while `alertStateTracker`'s own lock is held, exactly matching the
   original's behavior of calling `ar.findRuleByID` (itself lock-free, reading
   immutable `cfg.Rules`) from inside `ar.mu.Lock()` — no new deadlock
   potential was introduced; (b) `fatigueTracker` and `alertStateTracker` now
   have *separate* mutexes from `AlertRouter.mu`, which is a genuine (and
   intentional) finer-grained-locking change from "one mutex guards
   everything" to "one mutex per concern" — this could not itself introduce a
   new deadlock (no code holds two of these locks at once) but is the one
   place where the concurrency *shape* of the code changed, not just its
   organization.
2. **SRP-3 (`pkg/agent`)** — confirm whether the untracked-by-git status is
   expected. If not, that's a separate, pre-existing configuration problem
   worth fixing (removing/scoping the global `/pkg/` gitignore rule), not
   something this refactor caused or can fix from inside the repo.
3. **LONG-2 (`IncidentAction`)** — the suppression-duration branch
   (`suppressionExpiry`) is the one piece of extracted logic with real
   conditional business rules (default 1h, reject >7d, reject unparsable);
   worth a line-by-line comparison against the original inline code to
   confirm the three `writeError` messages moved over byte-for-byte.

---

*Phase 1 audit completed and approved. Phase 2 implementation completed per
the approved sequence above; nothing has been committed.*

