## Context

Inventory at `62c0dc64` (grep outside `archive/`, `docs/migrations/` and `node_modules/`):

- **Env reads (11 variables):** `cmd/semteams/flags.go:32-69` reads `SEMSTREAMS_CONFIG` (two flags),
  `_PERSONA_FRAGMENTS_PATH`, `_PERSONA_OVERLAY_PATH`, `_LOG_LEVEL`, `_LOG_FORMAT`, `_DEBUG`, `_DEBUG_PORT`,
  `_SHUTDOWN_TIMEOUT`, `_HEALTH_PORT`; `cmd/semteams/main.go:831` reads `SEMSTREAMS_NATS_URLS`;
  `internal/agentic/model/client.go:467` reads `SEMSTREAMS_LOG_FULL_PAYLOAD`. Test-only: `SEMSTREAMS_ROOT`
  (`test/contract/schema_contract_test.go:188-276`, `openapi_contract_test.go:50`), whose help text still says
  "semstreams repository root". Text: help `flags.go:145-146`, warning `main.go:596`.
- **Callers:** `ui/docker-compose.dev.yml:59-62`, `ui/docker-compose.agentic-e2e.yml:113-114,170,180`,
  `ui/Taskfile.yml:1992`, `.env.example:59`, `scripts/qualify-migration-browser.py:45,58,138`.
- **Config mount:** `docker/Dockerfile:100-104,138-139` (`mkdir`, `chown`, `CMD --config /etc/semstreams/config.json`)
  and both compose volume targets. `docker/compose/` names neither.
- **Metrics:** 84 `Namespace: "semstreams"` in `internal/agentic/loop/metrics.go` (29), `dispatch/metrics.go` (22),
  `tools/metrics.go` (15), `model/metrics.go` (14), `agentrun/agentrun.go:593,599`, `tools/decide.go:38,61`.
  Full names asserted in `agentrun/milestone_metrics_test.go`, `dispatch/metrics_test.go`,
  `tools/outcome_metrics_test.go`, two `agentrun` integration tests; named in `dispatch/README.md:219-221`,
  `model/README.md:250`, `loop/metrics.go:396`. UI: `ui/src/lib/components/runtime/MetricsTab.svelte:104-105` strips
  `semstreams_` for display (test `MetricsTab.test.ts:243-258`); `runHealth.test.ts`, `RunHealthPanel.test.ts` use
  `semstreams_*` names as fixtures only (`runHealth.ts:309` matches on suffixes).
- **Docs written as kept names (#473 D2):** `docs/getting-started.md:263-266,353,355`, `docker/Dockerfile:100-102`,
  `cmd/semteams/identity_test.go:59-60` ("must preserve ... contract").
- **Not ours / not renamed:** SemEngine metrics use `semengine` (SemEngine `metric/core.go:32` at `fc5b464e`).
  `agentic_tool_web_emit_failures_total` (`internal/agentic/tools/executors/web_emit.go:43-50`) has its own namespace
  and stays. The five dashboards reference 29 distinct `semstreams_*` names in panel expressions; none matches the six
  subsystems of the 84 definitions (#475).
- **Validation path:** `cmd/semteams/main.go:734-735` calls `parseFlags` then `validateFlags`, which returns early for
  help and version (`flags.go:92-96`) and rejects a missing config file (`flags.go:99-101`). The NATS URL resolves
  env, then config, then `nats://localhost:4222` (`main.go:827-835`).
- **Out of scope defect:** five log lines (`internal/agentic/{loop,dispatch,model,tools}/component.go`,
  `agentrun/milestone_settlement.go:314`) cite `semstreams_nats_max_delivery_exhaustions_total`, which neither
  SemEngine at `fc5b464e` nor SemTeams registers. Filed as an issue; renaming it would cite another missing metric.

## Goals / Non-Goals

Goals: one operator-facing break at v0.4.0; no name of the retired framework on a SemTeams-owned operator surface; a
stale deployment fails loudly. Non-goals: see `proposal.md`.

## Decisions

**D1 Names.** (a, recommended) `SEMTEAMS_<same suffix>`, `/etc/semteams`, metric namespace `semteams`: matches the
binary, image user (`Dockerfile:104` `semteams:semteams`) and service identity. (b) a generic `APP_*` prefix: collides
with sidecars, forecloses nothing useful. Suffixes stay, so the mapping is mechanical.

**D2 Metric namespace only.** (a, recommended) each family formerly registered under `semstreams` moves to
`semteams` with the same subsystem and name, so `semstreams_agentic_loop_iterations_total` becomes
`semteams_agentic_loop_iterations_total`; families under other namespaces are untouched. (b) also drop the
`agentic_` subsystem: a second, unasked rename. Adopter seam: PromQL on `semstreams_*` agent series returns nothing
after upgrade; series history does not join across names.

**D3 Old names.** (a, recommended) hard break plus a startup check: before loading configuration, reject any of the
eleven retired runtime keys present in the process environment. Report only their names and actual replacements.
Ignore other keys, preserve help and version, and accept no legacy aliases. It runs in `validateFlags` after its
help/version return. Motivation: with a valid `--config`, a stale `SEMSTREAMS_NATS_URLS` is silently ignored and the
config's or the localhost broker is selected (`main.go:827-835`). The check sees only keys passed into the process:
compose interpolation (`ui/docker-compose.agentic-e2e.yml:170`) can drop an old host override first, so the release
note names that migration. (b) silent break: smallest, but fails open. (c) alias with a deprecation warning: two
names and a second break later; against "break and fix". A container still mounting `/etc/semstreams` already fails
loudly: `CMD` names `/etc/semteams/config.json`, which is then absent.

**D4 Dashboards.** (a, recommended) dashboards and Prometheus labels stay with #475: of the 29 `semstreams_*` names
the panels reference, none is an agent-runtime family, so nothing moves here; #475's step 3 (job label) is unblocked
by D1. (b) rename the job label here: touches a file #475 must re-audit against a live scrape anyway.

**D5 Enforcement.** Exercise the retired and replacement keys through startup validation, assert the renamed
families in the metric tests, and check the scoped deployment files for stale names. A repository-wide literal ban
is not used: it cannot tell an environment read from the migration diagnostic.

## Risks / Trade-offs

- Operators who miss the release note hit the D3 refusal or a missing config file; both name the fix. A host-side
  compose override the interpolation drops is not seen by the check; the release note covers it.
- Grafana or alerting outside this repository on `semstreams_*` agent series goes empty; the release note names it.

## Migration Plan

Ship in v0.4.0 with ADR-065's storage break; `docs/release.md` notes and `docs/getting-started.md` list the mapping.
Rollback is fix-forward, as ADR-065 §3.

## Open Questions

None beyond D1-D4, each with a recommended option above.
