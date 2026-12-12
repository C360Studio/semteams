# SemEngine workload qualification (#408)

This is the after-port record for Milestone 3 (`semengine-port 3: end-to-end workload qualification`). It grades
`main` on SemEngine against the frozen #403 floor ([`../semengine-port-baseline/README.md`](../semengine-port-baseline/README.md),
measured at `e6cd847005833733a53343741a30248c45b25acf`). The #403 files are not edited. Where this record has a proof
the floor never measured, its row says **no floor counterpart**. The design is
`openspec/changes/semengine-workload-qualification/design.md` (D1–D5), approved on PR #462.

Status: §§1–3 and §5 are measured. §4 (Playwright E2E and capability proofs, task 4.1) waits on #453 (PR #461).

## 1. Identities

| Subject | Value | Source |
| --- | --- | --- |
| SemTeams commit | `27bf49204349ab1b50ab077787289e8580547c5d` (branch `claude/semengine-qualification`, on `main` `3c64f0e5`), plus the two test-gate fixes in §2.3 | `git rev-parse HEAD` |
| SemEngine module | `github.com/c360studio/semengine v0.1.0-alpha.16`, commit `fc5b464e9a921702b0ab50a9589830023b2132f5`, `h1:bNuIpVhDajVAdGiw/N/ZaOyIhOM2ZwmD9+bqBbc1OnA=` | `go.mod:34`, `go mod download -json` |
| SemStreams | not in the module graph | Requirement "SemEngine-only module graph" |
| Go integration NATS | `nats:2.15.0-alpine@sha256:ac8f88a6494bffc2c2a5289a0ca61cb28a9145c11ba5677cf24265d07f46d8d4` | `internal/natstest/nats-image` (unchanged from #403 §1) |
| Playwright E2E NATS | pinned to the same reference (D1); was `nats:2.14.4-alpine` with no digest | `ui/docker-compose.agentic-e2e.yml:28`. The running digest is recorded in §4 |

## 2. Go and UI parity

### 2.1 Gates

| Gate | Command | Result here | #403 §2 | Comparison |
| --- | --- | --- | --- | --- |
| Go unit (`-race`) | `scripts/gopkgs.sh go test -race -count=1 -json ./...` | PASS: 61 packages with tests (8 without); **2,654** top-level passed, 3 skipped, 0 failed; **2,778** subtests passed, 26 skipped, 0 failed | 756 / 2 / 0 top-level | same (0 failed). The count rose because #404 absorbed the agent runtime and its carried tests |
| Go integration (`-p 1`) | `TESTCONTAINERS_RYUK_DISABLED=true scripts/gopkgs.sh go test -race -count=1 -tags=integration -p 1 -json ./...` | Full run: **2,850** top-level passed, 5 skipped, **1 failed** (`TestAutoresearchReplyNativeOrigin`, `listen tcp :8080: bind: address already in use`, #463). `cmd/semteams` rerun: 55/55 passed | 777 / 4 / 0 | same once the port clash is removed; the failure is an independent defect (§2.2) |
| Go repeat | `task test:repeat` (`-count=5 -cpu 1 -shuffle=on`) | First run FAIL (§2.3); after the fixes PASS in 13m34s | not measured | **no floor counterpart** |
| UI Vitest | `npm --prefix ui run test:unit -- --run` (inside `task validate`) | PASS: **194** files, **3,988** tests, 0 failed, 0 skipped | 201 + 1 skipped files; 4,197 + 12 skipped tests | same (0 failed). #406 and #454 deleted 8 test files with the graph-gateway and NLQ clients (`ui/src/lib/server/{ai/toolExecutors*,graphql/client*}`, `ui/src/lib/services/graph{Api,Transform}*`); no test file was added |
| Full parity | `task validate` (clean tree, head `6e5bb499`) | PASS in 14m03s: Go, UI (`svelte-check` 0 errors / 0 warnings) and Governance (`openspec` strict ok, `test-spec` all citations valid) | PASS | same |

Integration skips: `cmd/openapi-generator` ×2 (as in #403), `TestHandleActivityStream_NoClient` (carried dispatch test),
`test/integration` `TestSandboxDooDSmoke` and `TestSandboxProfileContract` (sandbox opt-in). The two paid-LLM tests
#403 counted as skips no longer appear as skips in this run.

### 2.2 Independent defect: fixed `:8080` in the rule-rig tests (#463)

The rule-rig integration tests boot the service manager on `:8080`; SemEngine maps `http_port: 0` to `8080`
(`semengine service/service_manager.go:165-166`). On this shared host another session held the port for short
spells. The clash failed three rig tests in the first `task validate` and one test in the full integration run;
the same tests pass when the port is free. It does not depend on the port to SemEngine's runtime and is filed as
#463, not fixed here (D4).

### 2.3 Port regressions in the repeat gate, fixed here

`task test:repeat` ran for the first time over the agent runtime absorbed in #404. Before that, the runtime lived in SemStreams.

- `TestRegisterToolCategory` (`internal/agentic/tools/categories_test.go`, carried from SemStreams `8b99efe9`) changed
  the process-wide category map and left it changed, so every run after the first failed (`expected "core", actual "meta"`;
  `go test -count=2` fails). It now removes its tool in `t.Cleanup`; `-count=5 -shuffle=on` passes.
- `internal/agentic/dispatch` takes about 150 s a run (163 s with `-race`), so five runs passed `go test`'s default
  10m timeout (`panic: test timed out after 10m0s`). `taskfiles/test.yml` `repeat` now passes `-timeout 30m`.

### 2.4 Runtime boundary suites

All of these passed in the integration run:
- #289 `TestConfiguredModelRetryBoundary`.
- #293 `TestRuleFamilyDecode`, `TestRuleFamilyEmission`, `TestRuleFamilyOracleRejectsDrift` and `TestRuleFamilyLiveSourceProjection`.
- #295 / #272 `TestConfiguredLoopFirstRequestBoundary`, `TestLoopCostStampingAcrossBootstraps`,
  `TestStatefulToolsUseDeclaredLoopAuthorityBucket`, `TestInfrastructureUsesMintedPlatformForRunAndLoopIDs` and
  `TestResearchLoopBudgetTerminalBoundary`.
- #268 `TestScheduledCronInflightAndCooldownContainment`, `TestScheduledCronPatternBKillSwitch`, and the
  `test/contract/program_pulse_contract_test.go` suite (6 tests).

The comparison with #403 §2 is the same for every suite.


## 3. Restart safety (D2): **no floor counterpart**

`TestComposedStackRestartRecoversState` (`cmd/semteams/composed_restart_integration_test.go`) runs on a real broker. It
boots the composed E2E components, completes a loop and its run, stores an override of
`coordinator/03b-respond-direct`, stops the stack, and boots a fresh composition on the same JetStream store. It then
checks four things:
- the first loop's record in the configured loop bucket and the loop and run entities read back unchanged;
- the stored override, not the file default, writes the reply;
- all seven components start with no stream or consumer conflict;
- a new loop ends in state `complete` (`agentic.LoopStateComplete`).

Mutation evidence is in `openspec/changes/semengine-workload-qualification/notes/2.2.md`. Purging the loop bucket on
acquire is detected, and so is a mock model that fails the second request.

## 4. Playwright E2E and capability proofs (task 4.1)

Pending: this section waits on #453 (PR #461). It will name, for every #408 capability:
- the observed assertion;
- the running NATS digest (`docker inspect semteams-ui-agentic-nats`);
- the cold-start `/teams-dispatch/loops` window, compared with #403 §3.2;
- a comparison by failure cause with #403 §4.2.

#403 §4.3 is historical: #422 fixed #420 (`1a4c38eb`).

## 5. Startup composition diagnostics

`composition.Validate` over the 9-factory catalog (`runtimecatalog.RegisterSchemaComponents`) gives the same result for
`configs/flow-bootstrap.json` and `configs/e2e-flow-bootstrap.json`: `status: warnings`, **0 errors, 8 warnings**
(#403 §3.1: 0 errors, 9 warnings).

| # | Type | Component | Port | #403 §3.1 row |
| ---: | --- | --- | --- | --- |
| 1 | `disconnected_node` | `objectstore` | — | 1, same |
| 2 | `orphaned_port` | `agentic-model` | `agent.stream` (no subscribers) | 2, same |
| 3 | `orphaned_port` | `agentic-tools` | `tool.list` (optional API unused) | 3, same |
| 4 | `orphaned_port` | `graph-ingest` | `graph_ingest_applied_seq` (optional index unwatched) | **no floor counterpart**: a SemEngine `graph-ingest` watch port |
| 5 | `orphaned_port` | `objectstore` | `stored` (no subscribers) | 6, same |
| 6 | `orphaned_port` | `objectstore` | `write` (no publishers) | 7, same |
| 7 | `orphaned_port` | `teams-dispatch` | `user.response` (no subscribers) | 8, same |
| 8 | `orphaned_port` | `teams-loop` | `trajectories` (optional index unwatched) | 9, same |

Two #403 rows are gone:
- Row 4 (`graph-gateway` `graph_index_queries`) dropped as #403 expected, when #406 trimmed the gateway.
- Row 5 (`objectstore` `events`) is not declared by SemEngine's `objectstore`.

## 6. Readiness under steady load (D3)

SemEngine exports `semengine_<producer>_readiness`, which may stay 0 under continuous load, and
`semengine_<producer>_staleness_seconds`, which is NaN when not known (`semengine graph/readiness/gauges.go:50-66`;
ADR-066). A search of `cmd/`, `internal/`, `ui/src`, `ui/e2e`, `ui/Taskfile.yml`, `scripts/` and `Taskfile.yml` for
`staleness`, `readiness ==` and `_readiness` (2026-12-12, head `27bf4920`) finds no reader of either gauge. The only
hits are the unrelated sandbox-attestation `staleness_seconds` and `analyze_proof_readiness`. E2E `stack:up` waits on
`/health`.

Rule for any future steady-load readiness wait: it must accept only a present, known `staleness_seconds` sample below
30 seconds. A missing sample fails the wait, and so does NaN. Do not wait on `readiness == 1`.
