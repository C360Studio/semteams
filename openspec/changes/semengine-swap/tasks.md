# Tasks: atomic SemEngine v0.1.0-alpha.16 swap (#404)

## 1. Approval

- [x] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1-D5) and the spec delta at the digest `task spec:queue` prints.
- [x] 1.2 Owner re-approves at the new digest after the framework-adoption delta and D6 (judge ruling on PR #454, Q3: the existing `Approved-by` takes precedence, so no judge line).

## 2. Module and absorption (D4, D5)

- [ ] 2.1 D4: Copy the remaining 20 agent-runtime units byte-for-byte into their internal destinations and preserve the MIT notice; verify the copied files against their manifest digests. Exclude gateway/graph-gateway from this copy step: #406 already implemented its trimmed trajectory route. Preserve internal/gateway/trajectory and its tests, adapting only imports or symbols required by the SemEngine swap. Keep all 21 donor units in the frozen provenance record. Follow the copy commit with separate adaptation commits. (manifest "21 absorbed units"; `internal/agentic/LICENSE`). Acceptance: every copied file's digest matches `docs/migrations/semengine-port-manifest/manifest.json`; `internal/gateway/trajectory` differs from `053e8361` only in swap-required imports or symbols.
- [ ] 2.2 `go.mod`/`go.sum` per #404 Contents (`semengine@v0.1.0-alpha.16`, `go 1.26.11`, `nats.go v1.56.0`, `nats-server/v2 v2.15.3`, `testcontainers-go v0.45.0`, `prometheus/client_golang v1.25.0`, `moby/moby/{api v1.57.0, client v0.6.3}`; S `go.mod:3,15-23`); `semstreams` removed; `task doctor` pins. Acceptance: `task tidy:check`.
- [ ] 2.3 Rewire the 137 importing files (61 non-test, 76 test at `053e8361`, `internal/gateway/trajectory` included) and adapt every ledger symbol row, one concern per commit; `ExecutorRegistry` injection (manifest D2); `ProvWasDerivedFrom`, `PredicateRole`/`WithRole` (manifest D3.6); `pkg/lifecyclecleanup.RollbackFailedStart` with a non-nil closure. Acceptance: `go build ./...`, `task test:unit`.
- [ ] 2.4 D2: lost delivery ownership reports `HealthDegraded`, `Healthy: false`, cause in `LastError` in loop, dispatch, model and tools (F `agentic-loop/component.go:527-531`). Acceptance: one test per processor; `task mutate:check` detection.
- [ ] 2.5 D5: manifest generator and test resolve F by `go mod download -json` (`scripts/generate-semengine-port-manifest.go:543-567`); retire ledger and baseline measurement tests with a frozen-record header on their docs; add the guard per design D5 (`go/parser` imports over every `.go` file including test and build-tagged ones, `go mod edit -json` for `go.mod`; provenance constants, comments and fixture strings allowed, no exemption list). Acceptance: `task mutate:check` with a real reintroduced import reports detection; the generator's `semstreamsModule` constant and manifest-test fixture strings pass the guard; `TestSemEnginePortManifest` passes.

## 3. Rule actions

- [ ] 3.1 `publish_agent` as a `rule.ActionHandler` in `internal/agentic/rulefamily`, registered with `rule.RegisterWith(registry, rule.Extensions{Handlers, LifecycleManager})` (S `processor/rule/register.go:29,45`), lifecycle manager built first; preserve `tool_choice`, `response_format`, `loop_max_iterations`, `action_allowlist`, `related_loops`, `run_scope`, `for_each`. Acceptance: all 19 live actions load; `TestRuleFamily*`, `TestResearchSpawnLoopBudgets`, `TestLiveCronRulesHaveCooldownAndLoopBudget` pass.
- [ ] 3.2 Handler fidelity test against the frozen executor's outputs for the same action (stamps via `Outputs.AddTriple`). Acceptance: test cites the new Requirement; mutation detection.
- [ ] 3.3 D3: the handler returns publish errors; PR body and a #404 comment record the `semengine#24` case (unit, what must survive, today's behaviour). Acceptance: comment link in a PR comment.
- [ ] 3.4 Remove rule-level `max_iterations` from research 05, 06 and autoresearch 09, 10, 10b and `entity_watch_buckets`; empty or invert `TestRuleLevelBoundsStatedOnAction` (#405 D3). Acceptance: `task test`.

## 4. Boot (D1)

- [ ] 4.1 `rules.Start` after `ConfigureRulePackMutations` (`cmd/semteams/main.go:308`) on `service.ComponentsImplementing[*rule.Processor]`, `rules.Stop` on later boot failure and first in shutdown (`main.go:1002-1021`), each under a fresh bounded cleanup context, with `StopAll` still attempted when `rules.Stop` fails and after a failed `StartAll` (judge ruling on PR #454, Q1); delete `rule_config_service.go` and its tests. Edit `AGENTS.md` section 1 boot row and Product-Shell Wiring line, `.agents/rules-index.md`, ADR-029. Acceptance: `task ateam:doctor`; AGENTS.md under 24,000 bytes.
- [ ] 4.2 Restart integration test: a stored disabled rule and a stored modified rule; with explicit synchronization prove no boot-set action fires before reconciliation; a refused stored rule fails boot before any component starts; a unit test with a failing rule `Stop` proves `StopAll` is still called, also after a failed `StartAll`. Acceptance: `GOFLAGS=-tags=integration go test ./cmd/semteams/ -run <Name> -race`; mutation moving `rules.Start` after `StartAll` reports detection.

## 5. Configs and docs

- [ ] 5.1 Both bootstrap configs: `graph-query` `query_timeout_ms: 30000` without `query_timeout`/`max_depth`; `semengine.graph.mutation` on `graph-ingest` and `rule-processor`; graph-ingest `ports.outputs` deleted; `graph-gateway` reduced per #406 D4, registered from SemEngine's `gateway/graph-gateway` (`internal/runtimecatalog/components.go:12,43`); `trajectory-gateway` registration (`:44`) and its own config keys keep their #406 shape. Delete or rewrite `configs/examples/{bm25-semantic-search,pathrag-graph-traversal}.json`. Acceptance: `TestConfigDispatch`; `task schema:generate` and `npm run generate-types:check` zero drift.
- [ ] 5.2 `max_pending: 536870912` in `ui/docker-compose.dev.yml` and `ui/docker-compose.agentic-e2e.yml` (#407 D4). Acceptance: E2E stack boots.
- [ ] 5.3 State the SemEngine pin in `AGENTS.md` "What this is for", `openspec/config.yaml`, `openspec/project.md`. Acceptance: `grep -rn 8b99efe9` hits only frozen records and provenance.

- [ ] 5.4 Q1/Q2/Q4 rulings: carried-test citations by behaviour group in an adaptation commit; stutter rename, package comment and 27 line-scoped function-length disables (revive diagnostics checked, not only the exit code); lesson curator source `ops-emit-lesson` on metadata and triples with a failing-first regression test (real emit then curate) and a mutation proof on the reverted source. Acceptance: `task test:spec`, `task lint` with zero new revive warnings, `task test:integration`.

## 6a. Review round 1 (https://github.com/C360Studio/semteams/pull/454#issuecomment-7608474380)

- [ ] 6a.1 HIGH: `wireSummaryClient` keeps the donor client's bounded retry and cancellation (frozen `graph/llm/openai_client.go:260-309`); `notes/2.3.md` corrected. Acceptance: tests through `wire.NewClient` → `NewLLMSummarizer` → `Compactor` for transient-then-success, exhausted retries and cancellation; mutation removing the retry reports detection.
- [ ] 6a.2 MEDIUM: failed-publish residual corrected in `proposal.md`, design D3 and the PR description (no on_enter retry on a still-matching rewrite). Acceptance: owner re-approves the new digest. Hold: OPEN-Q proposal awaits owner approval
- [ ] 6a.3 MEDIUM #455: consumer owner component names its own component in dispatch, model and tools, or is left to #455. Acceptance: assertions on the five callers, or #455 stays open and linked.

## 6. Verification and archive

- [ ] 6.1 `task validate` green on a clean tree at the review head; `task test:integration` and `task ui:test:e2e` per the preflight skill, serialized with other Docker users, fresh storage noted in the PR body. Acceptance: results quoted in the `Review request` comment.
- [ ] 6.2 Archive (`openspec archive semengine-swap`) after `Verdict: APPROVE`, one documents-only commit moving test citations to `openspec/specs/runtime-composition/spec.md`.
