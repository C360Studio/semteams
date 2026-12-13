## 1. Approval

- [ ] 1.1 Owner (or hold-my-beer judge) approves `proposal.md` and `design.md` at the digest `task spec:queue` prints.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Env and config path (design D1, D3)

- [ ] 2.1 `cmd/semteams/flags.go:32-69,145-146`, `cmd/semteams/main.go:596,831`,
  `internal/agentic/model/client.go:467,475`: `SEMSTREAMS_` becomes `SEMTEAMS_`. Check: help test asserts
  `SEMTEAMS_CONFIG=/etc/semteams/config.json`; an env-override test reads `SEMTEAMS_LOG_LEVEL`.
- [ ] 2.2 Boot guard (D3) in `cmd/semteams/`, run before flag parsing: refuse to start while any `SEMSTREAMS_`
  variable is set, naming each replacement. Check: unit test with an injected environment; mutation check shows the
  test fails when the guard is skipped.
- [ ] 2.3 `docker/Dockerfile:100-104,138-139`, `ui/docker-compose.dev.yml:59-62`,
  `ui/docker-compose.agentic-e2e.yml:113-114,170,180`, `ui/Taskfile.yml:1992`, `.env.example:59`,
  `scripts/qualify-migration-browser.py:45,58,138`: new names and `/etc/semteams`. Check: grep finds no
  `SEMSTREAMS_` or `/etc/semstreams` outside history.
- [ ] 2.4 `test/contract/schema_contract_test.go:188-276`, `openapi_contract_test.go:50`: `SEMTEAMS_ROOT`, help text
  names the SemTeams repository root.

## 3. Agent metrics (design D2)

- [ ] 3.1 The 84 `Namespace: "semstreams"` definitions under `internal/agentic/` become `semteams`; full names in
  `agentrun/milestone_metrics_test.go`, `dispatch/metrics_test.go`, `tools/outcome_metrics_test.go`, the `agentrun`
  integration tests, `dispatch/README.md:219-221`, `model/README.md:250`, `loop/metrics.go:396` follow. Check: the
  metric tests gather `semteams_` names.
- [ ] 3.2 `ui/src/lib/components/runtime/MetricsTab.svelte:104-105` strips `semteams_` and `semengine_`; update
  `MetricsTab.test.ts` and the `runHealth`/`RunHealthPanel` fixtures. Check: `task ui:test`.

## 4. Guard and docs (design D5)

- [ ] 4.1 Contract test under `test/contract/` fails on `Namespace: "semstreams"` or a `"SEMSTREAMS_` literal in
  production Go outside the guard's prefix constant, with a sensitivity test.
- [ ] 4.2 `docs/getting-started.md:263-266,353,355`: new names; `docs/release.md`: v0.4.0 rename note with the
  mapping and the PromQL consequence.
- [ ] 4.3 File the `semstreams_nats_max_delivery_exhaustions_total` log-text defect as an issue (design Context).

## 5. Verification

- [ ] 5.1 `task validate`, `task test:integration`, `task ui:test:e2e` on the renamed compose; evidence in the PR.
- [ ] 5.2 Archive: `openspec archive semteams-operator-names` in one documents-only commit after `Verdict: APPROVE`.
