## 1. Approval

- [x] 1.1 Owner (or hold-my-beer judge) approves `proposal.md` and `design.md` at the digest `task spec:queue` prints.

## 2. Env and config path (design D1, D3)

- [x] 2.1 `cmd/semteams/flags.go:32-69,145-146`, `cmd/semteams/main.go:596,831`,
  `internal/agentic/model/client.go:467,475`: `SEMSTREAMS_` becomes `SEMTEAMS_`. Check: help test asserts
  `SEMTEAMS_CONFIG=/etc/semteams/config.json`; an env-override test reads `SEMTEAMS_LOG_LEVEL`.
- [x] 2.2 Startup check (D3) in `validateFlags` (`flags.go:92-96`, after the help/version return): before loading
  configuration, reject any of the eleven retired runtime keys present in the process environment, reporting only
  their names and actual replacements; ignore other keys, preserve help and version, accept no legacy aliases.
  Check: tests for stale `SEMSTREAMS_NATS_URLS` with a valid config (rejected), `SEMSTREAMS_ROOT` (ignored) and help
  with a retired key set (not rejected); mutation check shows the stale-NATS test fails when the check is skipped.
- [x] 2.3 `docker/Dockerfile:100-104,138-139`, `ui/docker-compose.dev.yml:59-62`,
  `ui/docker-compose.agentic-e2e.yml:113-114,170,180`, `ui/Taskfile.yml:1992`, `.env.example:59`,
  `scripts/qualify-migration-browser.py:45,58,138`: new names and `/etc/semteams`. Check: grep scoped to
  these listed files finds no `SEMSTREAMS_` or `/etc/semstreams`.
- [x] 2.4 `test/contract/schema_contract_test.go:188-276`, `openapi_contract_test.go:50`: `SEMTEAMS_ROOT`, help text
  names the SemTeams repository root.

## 3. Agent metrics (design D2)

- [x] 3.1 Each family formerly registered under `semstreams` (84 definitions under `internal/agentic/`) moves to
  `semteams` with the same subsystem and name; `agentic_tool_web_emit_failures_total` stays; full names in
  `agentrun/milestone_metrics_test.go`, `dispatch/metrics_test.go`, `tools/outcome_metrics_test.go`, the `agentrun`
  integration tests, `dispatch/README.md:219-221`, `model/README.md:250`, `loop/metrics.go:396` follow. Check: the
  metric tests gather `semteams_` names.
- [x] 3.2 `ui/src/lib/components/runtime/MetricsTab.svelte:104-105` strips `semteams_` and `semengine_`; update
  `MetricsTab.test.ts` and the `runHealth`/`RunHealthPanel` fixtures. Check: `task ui:test`.

## 4. Checks and docs (design D5)

- [x] 4.1 Exercise the retired and replacement keys through startup validation (2.2), assert the renamed families in
  the metric tests (3.1), and check the scoped deployment files for stale names (2.3). No repository-wide literal ban.
- [x] 4.2 `docs/getting-started.md:263-266,353,355`: new names; `docs/release.md`: v0.4.0 rename note with the
  mapping, the PromQL consequence, and host-side compose overrides (`ui/docker-compose.agentic-e2e.yml:170`
  interpolation can drop an old one before the startup check sees it).
- [x] 4.3 File the `semstreams_nats_max_delivery_exhaustions_total` log-text defect as an issue (design Context): #480.

## 5. Verification

- [x] 5.1 `task validate`, `task test:integration`, `task ui:test:e2e` on the renamed compose; evidence in the PR.
- [ ] 5.2 Archive: `openspec archive semteams-operator-names` in one documents-only commit after `Verdict: APPROVE`.

## 6. Review round 1 (REQUEST CHANGES at 175203e7)

- [x] 6.1 `cmd/semteams/retired_env_test.go`: tests control their env inputs: the parse test pins `SEMTEAMS_DEBUG=false`
  and restores `flag.Usage`; the unrelated-key test unsets the eleven retired keys and restores them. Check:
  `SEMTEAMS_DEBUG=true` and `SEMSTREAMS_DEBUG=true` reproductions pass.
- [x] 6.2 Non-blocking: `internal/agentic/model/debug_log_request_test.go` default case clears
  `SEMTEAMS_LOG_FULL_PAYLOAD`; `.env.example` names `SEMTEAMS_NATS_URLS` and the `:8083` debug port.
