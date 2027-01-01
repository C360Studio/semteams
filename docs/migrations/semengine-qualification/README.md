# SemEngine workload qualification (#408)

This is the after-port record for Milestone 3 (`semengine-port 3: end-to-end workload qualification`). It grades
`main` on SemEngine against the frozen #403 floor ([`../semengine-port-baseline/README.md`](../semengine-port-baseline/README.md),
measured at `e6cd847005833733a53343741a30248c45b25acf`). The #403 files are not edited. Where this record has a proof
the floor never measured, its row says **no floor counterpart**. The design is
`openspec/changes/archive/2026-12-12-semengine-workload-qualification/design.md` (D1–D5), approved on PR #462.

**Qualification head: `00ab60c94fcfe43ac7b92c05efdc9bc654115284`.** It holds the fixed runtime, every probe spec and
every fixture used here. Every result in §§2–4 was re-run at that head on a clean tree (review round 1 on PR #462).
The commit adding this record changes documents only. Earlier runs are kept only where they explain a cause (§§2.2–2.3,
§4.4).

Status: all sections measured. The explicit `run.issue.ref` link is unwired on both runtimes (§4.3, #464) and is recorded as such, not as a pass. *Note, 2027-01-01: #464 now writes the link; the results here stay as measured.*

## 1. Identities

| Subject | Value | Source |
| --- | --- | --- |
| SemTeams commit | `00ab60c94fcfe43ac7b92c05efdc9bc654115284` (branch `claude/semengine-qualification`, `main` `6a764114` merged). The E2E runner recorded `dirty=0` at its start and end | `git rev-parse HEAD`, `git status --porcelain` |
| SemEngine module | `github.com/c360studio/semengine v0.1.0-alpha.16`, commit `fc5b464e9a921702b0ab50a9589830023b2132f5`, `h1:bNuIpVhDajVAdGiw/N/ZaOyIhOM2ZwmD9+bqBbc1OnA=` | `go.mod:34`, `go mod download -json` |
| SemStreams | not in the module graph | Requirement "SemEngine-only module graph" |
| Go integration NATS | `nats:2.15.0-alpine@sha256:ac8f88a6494bffc2c2a5289a0ca61cb28a9145c11ba5677cf24265d07f46d8d4` | `internal/natstest/nats-image` (unchanged from #403 §1) |
| Playwright E2E NATS | pinned to the same reference (D1); was `nats:2.14.4-alpine` with no digest | `ui/docker-compose.agentic-e2e.yml:28` |
| Built E2E stack images (`00ab60c9`) | `backend` (`semteams-agentic-backend`): `sha256:699ee3c5d077a1139d7108d6255858cf73a37e169794ca729ca527e5a7088324` · `mock-llm` (`semteams-agentic-mock-llm`): `sha256:1c6fa709f3732436420b60dead5f357862841ea3823544f4f45ead3a652b79e1` · `sandbox` (`semteams-sandbox:dev`): `sha256:3179beda43830925b00bfc8a798c8b2f0c811dd0c697117b26ce1afbe8f8c6d3` · `ui` (`semteams-agentic-ui`): `sha256:e67e544f6c8002d67ffdf973c11dec8fe9ae568a9b167ef95be646c1200b36f3` · `caddy` (`caddy:2-alpine`): `sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0` · `nats`: `sha256:ac8f88a6494bffc2c2a5289a0ca61cb28a9145c11ba5677cf24265d07f46d8d4` | `docker inspect -f '{{.Config.Image}} {{.Image}}'` on the first probe stack, booted after all journeys. The tree stayed clean, so `SOURCE_HASH` and the build inputs did not change during the run |

## 2. Go and UI parity

### 2.1 Gates

| Gate | Command | Result here | #403 §2 | Comparison |
| --- | --- | --- | --- | --- |
| Go unit (`-race`) | `scripts/gopkgs.sh go test -race -count=1 -json ./...` | PASS at `00ab60c9`: 61 packages with tests (8 without); **2,654** top-level passed, 3 skipped, 0 failed; **2,785** subtests passed, 26 skipped, 0 failed | 756 / 2 / 0 top-level | same (0 failed). The count rose because #404 absorbed the agent runtime and its carried tests |
| Go integration (`-p 1`) | `TESTCONTAINERS_RYUK_DISABLED=true scripts/gopkgs.sh go test -race -count=1 -tags=integration -p 1 -json ./...` | PASS at `00ab60c9`: 62 packages with tests; **2,852** top-level passed, 5 skipped, 0 failed; **2,931** subtests passed, 26 skipped, 0 failed | 777 / 4 / 0 | same. An earlier run at `27bf4920` had 1 failure from a busy `:8080` (§2.2, #463) |
| Go repeat | `task test:repeat` (`-count=5 -cpu 1 -shuffle=on -timeout 30m`) | PASS at `00ab60c9` in 13m34s. The first run, before the §2.3 fixes, failed | not measured | **no floor counterpart** |
| UI Vitest | `npm --prefix ui run test:unit -- --run` (inside `task validate`) | PASS at `00ab60c9`: **194** files, **3,988** tests, 0 failed, 0 skipped | 201 + 1 skipped files; 4,197 + 12 skipped tests | same (0 failed). #406 and #454 deleted 8 test files with the graph-gateway and NLQ clients (`ui/src/lib/server/{ai/toolExecutors*,graphql/client*}`, `ui/src/lib/services/graph{Api,Transform}*`); no test file was added |
| Full parity | `task validate` (clean tree, head `00ab60c9`; includes `task test:integration`) | PASS in 14m19s: Go, UI (`svelte-check` 0 errors / 0 warnings) and Governance (`openspec` strict ok, `test-spec` all citations valid) | PASS | same |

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

Mutation evidence is in `openspec/changes/archive/2026-12-12-semengine-workload-qualification/notes/2.2.md`. Purging the loop bucket on
acquire is detected, and so is a mock model that fails the second request.

## 4. Playwright E2E and capability proofs (task 4.1)

All runs used mock-LLM only, at head `00ab60c9`: the 25 journeys, the 7 matrix scenarios and the 6 probes, run one after another by one script. Each run
started on fresh storage for its own project, through `stack:up`'s project-scoped `down -v` (#461).

### 4.1 Broker and cold start

- **Running E2E NATS:** `docker inspect semteams-ui-agentic-nats` gives image
  `nats:2.15.0-alpine@sha256:ac8f88a6494bffc2c2a5289a0ca61cb28a9145c11ba5677cf24265d07f46d8d4`, image ID
  `sha256:ac8f88a6…`, and `nats-server: v2.15.0`. This is the `internal/natstest/nats-image` line (D1); #403 ran
  `2.14.4`.
- **Cold-start `GET /teams-dispatch/loops`** (measured at `e491b000`; runtime code is the same as at `00ab60c9`, which changed only specs, fixtures and documents) was sampled from the start of `task ui:test:e2e:agentic:dev`. Offsets
  include the image build, so only the shape compares:

  | Status | Seen at | Backend `/readyz` |
  | --- | --- | --- |
  | `000` | 0.02 s | not ready |
  | `502` (proxy) | 14.86 s | not ready |
  | **`503`** | 20.32 s | **ready** |
  | `200` | 20.41 s | ready |

  #403 §3.2 is the same shape: `503` while `/readyz` is already `200`, clearing in about 0.1 s.

### 4.2 Suite and matrix

| Surface | Result here | #403 §4.1 | Comparison by cause |
| --- | --- | --- | --- |
| `task ui:test:e2e` (23 journeys) | 18 passed (25 tests), 5 explicit skips, 0 failed | 9 passed, 5 skipped, 9 failed | better. Four failures were the `stack:up` `/loops` race, fixed by #422. Four were spec and fixture defects (§4.3 in #403), historical since #422 (`1a4c38eb`). `approval-pause` and `approval-resume` now pass |
| `autoresearch`, `autoresearch-guardrails` | 2 passed at `00ab60c9`. Before the §4.4 port fix both failed | 2 passed | regressed by the port, then fixed here |
| Boundary matrix: `run-approval-boundary`, `approval-boundary-{approve,reject,cancel}`, `autoresearch-{descended-clarification,propose-failed,descended-status}` | 7 passed | 7 passed | same. Run as `task ui:test:e2e:agentic:dev` with each scenario's fixture and the config from `scripts/qualify-migration-browser.py` `derive_scenario_config`, then `npx playwright test <spec> --retries=0` |

Explicit skips, unchanged from #403 §4.4: `artifact-context-handoff`, `run-failed-coordinator`,
`run-failed-coordinator-inherit`, `ask-user-pause`, `clarification-resume`.

### 4.3 Capability map (#408)

| #408 capability | Observed assertion | Result |
| --- | --- | --- |
| Coordinator intake, `respond_direct`, `ask_user` | `coordinator-routing-matrix`, `coordinator-readiness-gate`, `coordinator-team-spawn` | pass |
| Autonomous clarification overlay | `clarification-autonomous` | pass |
| Research fan-out, synthesis, artifact | `research-mvp`, `research-fanout`, `chain-drill-in` | pass |
| Containment budget `1..4` (#272) | Go integration `TestResearchLoopBudgetTerminalBoundary` and `TestScheduledCron*` (§2.4) on a real broker | pass. **No floor counterpart** in E2E |
| Review retry (`research/05`) | probe `qualify-research-review-retry.spec.ts`: reviewer actions `[approved, insufficient]`, plan, gather and synthesize each ran twice, run `completed`, one result `user.response` | pass. **No floor counterpart** |
| `/pulse` operator command | probe `qualify-interactive-pulse.spec.ts` on a fresh stack with scheduling off. `/pulse qualify-408 …` sent through `POST /teams-dispatch/message` gives a coordinator task whose prompt equals `@pulse qualify-408 …`; that coordinator decides `research`, and a `researcher-research-plan` task names it. The mutant mapping `pulse` to `research` in `cmd/semteams/product_commands.go:33` was detected (`:73`; `cp` backup and SHA-256 restore verified). The `/pulse` chip render is covered by `action-chips` | pass. **No floor counterpart** |
| Scheduled Pulse profile | probe `qualify-scheduled-pulse.spec.ts`, rule 10 enabled: one cron-started coordinator task; plan, gather, synthesize and reviewer complete; `emit_research_artifact` succeeded; run `completed`; the 20h cooldown held later ticks | pass. **No floor counterpart** |
| `/work` live GitHub WorkSource | probe `qualify-work-live-github.spec.ts`, anonymous REST on `C360Studio/semteams`: the newest open issue, read directly from api.github.com, renders with its live title and state | pass. The lookup is `partial` (`pulls truncated at 100 items`), which is the declared truncation. **No floor counterpart** |
| Overlays and inline workbench | `work-board` (4 tests, fixture source) | pass |
| Work-scoped run link (`work_item_ref`, #314) | probe `qualify-work-item-ref.spec.ts`, fresh stack, fixture source. Before any run: #314's lookup is `partial` with zero rows and `linked-runs-unknown`. Then a run is sent through dispatch with the `[Work item: c360studio/semteams#314 — …]` header that ChatBar sends; after it settles, the lookup is `complete` with exactly one row, the submitted coordinator's run, at stage `known`/`completed`. A mutant pointing the header at #311 stays `partial` (detection at `:103`; `cp` backup and SHA-256 restore verified) | pass. **No floor counterpart** |
| Explicit `run.issue.ref` link | **unwired on both runtimes**: nothing writes `run.issue.ref` (`ui/src/lib/server/work/source.ts:56-57`), and SemEngine refuses the undeclared predicate in a rule. Tracked by #464. Judge ruling, PR #462 issuecomment-7656324594 | **not a pass**; retired from #408 by that ruling. *Note, 2027-01-01: since written by #464 (the source line cited is gone); this result stays as measured* |
| Run-scoped approval (`approvalpause`) | `run-approval-boundary`, `approval-boundary-*`, `approval-pause`, `approval-resume` | pass |
| Failure pause (`chainpause`) | `run-failed` (`chain.paused.marker`) | pass |
| Pause retry | probe `qualify-run-failed-retry.spec.ts`: `POST /teams-loop/chain-pause/decide` `retry` is accepted, and the retried planner completes and hands off | pass. The retried chain detaches from its run, so the run stays `failed` (#465). This is independent: that file is unchanged since `053e8361` except for imports. **No floor counterpart** |
| Cancellation | `approval-boundary-cancel` | pass |
| `ops` terminal observer | `ops-agent` (`ops-run-terminal.spec.ts`) | pass |
| `autoresearch` (5 `#280` proofs) | `autoresearch`, `autoresearch-guardrails`, and the three `autoresearch-*` matrix scenarios | pass, after §4.4 |

How to reproduce the probes. They are not in `task ui:test:e2e`:
- **Scheduled Pulse:** build the config with
  `jq --slurpfile r configs/rules/research/10-scheduled-program-pulse.json '.components.rule.config.rules_files |= map(select(endswith("10-scheduled-program-pulse.json")|not)) | .components.rule.config.inline_rules = [$r[0] + {enabled:true, schedule:"@every 20s"}]' configs/e2e-flow-bootstrap.json > configs/qualify-scheduled-pulse.gen.json`.
  Then run `task ui:test:e2e:agentic:dev FIXTURE=program-pulse.yaml AGENTIC_CONFIG=qualify-scheduled-pulse.gen.json`.
- **Live GitHub:** on that stack, recreate only `ui` with a compose override. The override sets `WORK_SOURCE=github`,
  `SEMTEAMS_PORTFOLIO_PATH=/portfolio/portfolio.json` and `GITHUB_TOKEN=`, and mounts a portfolio that names
  `C360Studio/semteams`. Then run `QUALIFY_LIVE_GITHUB=1 npx playwright test e2e/agentic/qualify-work-live-github.spec.ts`.
- **Interactive `/pulse`:** run `task ui:test:e2e:agentic:dev FIXTURE=program-pulse.yaml AGENTIC_CONFIG=e2e-flow-bootstrap.json`, then `npx playwright test e2e/agentic/qualify-interactive-pulse.spec.ts`.
- **All of §4 at one head:** the runner that produced these results ran each journey task, then each matrix scenario and probe as `task ui:test:e2e:agentic:dev` + `npx playwright test <spec> --retries=0`, tearing down between stacks.
- **Work-scoped link:** run `task ui:test:e2e:agentic:dev FIXTURE=ops-run-terminal.yaml AGENTIC_CONFIG=e2e-flow-bootstrap.json`, then `npx playwright test e2e/agentic/qualify-work-item-ref.spec.ts` on that fresh stack.
- **Review retry and pause retry:** run `task ui:test:e2e:agentic:dev` with
  `FIXTURE=qualify-research-review-retry.yaml` or `qualify-run-failed-retry.yaml` and
  `AGENTIC_CONFIG=e2e-flow-bootstrap.json`.

### 4.4 Port regression found and fixed: autoresearch iteration stalled

The first `autoresearch` run stopped after one execute, so no second propose spawned. The run entity held two
`autoresearch.iteration.pending` statements: `"initial"` from source `autoresearch-emit-baseline` and the execute loop
from `rule_engine`. It also held two `autoresearch.best.value` statements.

SemEngine `reconcile_predicates` replaces only the writing source's statements
(`semengine processor/graph-ingest/entity_writes.go:404-419`). So rule 05's clear never emptied the baseline tool's
seed, and its `pending ≠ ""` condition never re-entered.

The fix (`e491b000`): new rule `autoresearch/02-baseline-seed-run-state.json` seeds `run.status`, `best.value`,
`best.experiment-id` and `iteration.pending` as the rule source, and the baseline tool no longer writes them.
`TestAutoresearchBaselineSeedLetsTheDriverIterate` proves rule 05 re-enters. A mutant restoring the tool seed is
detected. Both journeys and the three matrix scenarios then passed.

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
