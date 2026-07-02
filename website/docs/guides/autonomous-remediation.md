---
title: Autonomous Remediation
sidebar_position: 7
---

# Autonomous Remediation

WorkerGraph can go beyond planning remediations for a human to run: the
**resolution loop** watches active incidents and, for the ones a matching
playbook covers, walks them all the way through analysis, execution, and
verification on its own. This page explains how it works, the safety
mechanisms built into it, and what to check before turning it on in
production.

:::info Relationship to manual remediation plans and playbook executions
WorkerGraph has three related-but-distinct remediation mechanisms:

1. **Manual remediation plans** (`POST /v1/remediations/plan`, described in
   [Policies and Remediation](../core-concepts/policies-remediation.md)) —
   an operator or automation requests specific actions; nothing executes
   until a human approves it.
2. **Playbook executions** (`POST /v1/playbooks`, `/v1/playbooks/executions`,
   see [Playbooks](../guides/playbooks.md)) — playbooks can be evaluated and
   executed against a specific incident via the API, with per-gate approval.
3. **The autonomous resolution loop** (this page) — continuously scans
   incidents itself and drives matching playbooks through to resolution
   without an operator having to invoke anything.

If you enable the resolution loop, make sure any other automation you have
built on (1) or (2) for the same incident types won't also act on them —
having two systems remediate the same incident independently can produce
conflicting or duplicated actions (e.g. scaling twice, pausing then
resuming). Pick one mechanism per incident type/severity combination.
:::

## What it does

For every incident the loop picks up, it walks through a fixed sequence of
phases:

```
detected -> analyzing -> selecting_playbook -> awaiting_approval (if required)
          -> executing -> verifying -> resolved
```

1. **Analyze** — if an RCA engine is configured, it runs root-cause analysis
   for context (non-fatal if it fails or is unavailable).
2. **Select a playbook** — the first registered playbook whose trigger
   matches the incident's type, severity, and queues wins. If none match and
   RCA produced recommendations, the incident is escalated with those
   recommendations attached; otherwise it's escalated as unmatched.
3. **Approve** — incidents at or below `auto_approve_max_severity` proceed
   immediately (subject to `dry_run`); more severe incidents are parked in
   `awaiting_approval` and a request is registered with the remediation
   engine's approval gate for a human to act on (see below).
4. **Execute** — the playbook's actions are converted into a remediation
   plan and run through the remediation engine, subject to the circuit
   breaker and retry budget.
5. **Verify** — at each configured checkpoint (default: T+30s, T+60s, T+5m),
   the loop checks the incident's queues against a pre-remediation baseline.
   Verification failures trigger a retry (back to *execute*) up to
   `max_retries`, after which the incident is escalated.
6. **Resolve** — once every verification checkpoint passes, the underlying
   incident is marked resolved in the incident store and an audit entry is
   recorded.

## Safety mechanisms

- **Dry-run by default.** Even when `remediation.enabled: true`, actions are
  simulated (logged and audited, adapters are not called for real) until you
  explicitly set `dry_run: false`.
- **Severity-gated human approval.** `auto_approve_max_severity` (default
  `sev4`) means SEV1–SEV3 incidents always require a human to approve the
  plan first — see [Approving pending plans](#approving-pending-plans).
- **Circuit breaker.** `max_attempts_per_hour` caps how many autonomous
  attempts a single incident type can make in a rolling hour, so a flapping
  incident can't trigger unbounded remediation.
- **Progressive trust.** The loop tracks consecutive verified successes per
  incident type (`trust_threshold`); this is exposed via the status endpoint
  so you can decide when an incident type has earned a lower approval bar,
  rather than promoting it automatically.
- **Full audit trail.** Every phase transition that matters (RCA completion,
  approval requests, executions, escalations, resolutions) is written to the
  configured audit store, in addition to structured `slog` logs suitable for
  log-based alerting.

## Enabling it

Remediation is **disabled by default**. Enable it in `workergraph.yaml`:

```yaml
remediation:
  enabled: true
  dry_run: true # keep this true until you've watched it operate safely
  auto_approve_max_severity: "sev4"
  max_attempts_per_hour: 3
```

See [Server Configuration](../configuration/server-config.md#remediation)
for the full list of options and their environment variable equivalents.

Recommended rollout:

1. Enable with `dry_run: true` and watch the audit log / status endpoint for
   a few days to confirm the loop is matching playbooks and making the
   decisions you expect.
2. Turn off `dry_run` for a single low-severity incident type first (by
   scoping your playbook triggers narrowly), rather than flipping it on for
   everything at once.
3. Only lower `auto_approve_max_severity` to cover more severe incidents
   once you trust the playbooks involved — SEV1–SEV3 should generally stay
   on the human-approval path.

## Approving pending plans

When an incident requires approval, the loop registers a request with the
remediation engine's approval gate. List and approve them via the REST API:

```bash
# See what's waiting on a human
curl http://localhost:8080/v1/remediations/loop/approvals

# Approve a specific plan
curl -X POST http://localhost:8080/v1/remediations/loop/approvals/plan-inc-123-169.../approve \
  -H 'Content-Type: application/json' \
  -d '{"approver": "you@example.com"}'
```

...or the equivalent CLI commands, documented in the
[CLI reference](../api-reference/cli.md):

```bash
workergraph remediation approvals list --server http://localhost:8080
workergraph remediation approvals approve plan-inc-123-169... \
  --server http://localhost:8080 --approver you@example.com
```

Approving a plan does not execute it synchronously — it lets the loop
proceed to execute it on its next poll (`poll_interval`, default 30s).

## Observing the loop

```bash
curl http://localhost:8080/v1/remediations/loop/status
# or
workergraph remediation status --server http://localhost:8080
```

Returns whether the loop is enabled, a snapshot of the incidents it is
currently tracking (phase, playbook, retry count, plan ID), its progressive
trust statistics per incident type, and the number of approvals currently
pending.

For alerting, the structured logs emitted by the loop (`resolution_loop:
circuit breaker tripped`, `resolution_loop: incident resolution failed`,
`escalated`, etc.) are suitable inputs for a log-based monitor — pair this
with the status endpoint to alert when pending approvals or escalations
accumulate.

## Persistence across restarts

The loop's per-incident state (phase, retry count, plan ID, RCA context,
verification progress) is persisted to a `resolution_states` table when
using the PostgreSQL store (`database.driver: postgres`), and restored
automatically on startup before the loop begins processing. Every state
transition is written through immediately, so a restart resumes each
in-flight incident from exactly where it left off rather than starting over
from `detected`.

With the in-memory store (`database.driver: memory`, the default), state is
still tracked the same way internally, but since the whole store is wiped on
restart there is nothing durable to restore from — use PostgreSQL if you
need incidents to survive a process restart.

## Known limitations

- **Executors.** Executors are wired up automatically for whichever
  adapters (`sidekiq`, `celery`, `bullmq`, `kubernetes`) are enabled in
  `adapters:`, reusing their connection settings. Enabled technologies
  without a dedicated executor above fall back to a generic executor that
  logs and audits the action without mutating anything — check your logs
  after enabling if you expect a technology-specific action to run for real.
