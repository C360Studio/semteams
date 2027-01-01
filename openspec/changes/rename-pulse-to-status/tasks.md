# Tasks: rename Pulse to Status (#517)

Gate files (`.agents/protocol.md` § 2 *Gate files*): none of these tasks touches one.

Docker stacks, integration tests and `task validate` wait until the coordinator says the host is free.

## 1. Approval and base

- [ ] 1.1 `proposal.md`, `design.md` (D1 to D5) and the spec delta are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval
- [ ] 1.2 Merge `origin/main` once #494 (PR #511) and #467 (PR #515) have landed, and list the old word again with `git grep -il pulse`. Acceptance: both merges are in the branch's history, and any new current use is added to the tasks below.

## 2. Commands

- [ ] 2.1 Failing tests first in `cmd/semteams/product_commands_test.go`, through the real dispatch component: after `registerProductCommands`, `GET /commands` lists every product command with our help text, and `POST /message` with `/status`, `/status semteams` and a longer request reaches the hint, not the loop lookup or "Unknown command". Premise: `loadGlobalCommands` drops a duplicate name with a warning (`internal/agentic/dispatch/component.go:1459-1474`). Acceptance: they fail with only the hint renamed, and pass after 2.2.
- [ ] 2.2 Apply D1-A and D2-A: the built-in at `internal/agentic/dispatch/commands.go:30-36` becomes `/loop`, with handler, seam constant, comments, `README.md:106` and `doc.go:79` to match; `teamhint.New` takes a default request; `product_commands.go:33` registers `status`, with help that says it starts research across all configured projects by default and that `/loop [loop_id]` is the free lookup. Move the dispatch tests that type `/status` to `/loop`. Acceptance: a test matches `/loop`, `/loop <id>` and `/loops` to the right command; the dispatch unit tests pass; `task mutate:check` reports `detection` for the built-in's name put back to `status` and for the default request removed.
- [ ] 2.3 UI: `ChatBar.svelte:23,37,67`, `slashCommands.ts:30-41`, and D3-A on the `/health` aliases; update `ChatBar.test.ts`, `slashCommands.test.ts` and the two `SlashCommandMenu` test lists. Acceptance: Vitest passes, including `/status` parsing to the report command and both submissions of the Status button followed by Send: `/status` in an empty chat, and, with the existing ChatBar Work scope fixture, the Work header first and `/status` on the next line; putting the alias back fails a test (`cp` and SHA-256 restore).

## 3. Schedule, prompts and journeys

- [ ] 3.1 Rename the rule file to `10-scheduled-status-report.json` with its id, name, `trigger` and prompt (`@status`), and its path in `configs/flow-bootstrap.json:355` and `configs/e2e-flow-bootstrap.json:320`. Update `test/contract/program_pulse_contract_test.go` (renamed `status_report_contract_test.go`), `research_loop_budget_test.go`, `research_rule_pack_test.go` and `cron_containment_integration_test.go`. Acceptance: `go test ./test/contract/...` passes; the sensitivity case rejects a prompt that does not start with `@status`.
- [ ] 3.2 Update the coordinator and `researcher-research-*` fragments, keeping the phrases the mock fixtures match on. The `/status` hint says that after a `[Work item: ...]` header it is a status request scoped to that item. No rule is added for the plain word "status" (D2). Acceptance: a contract test fails when the hint that starts the scheduled prompt, or the one `/status` is rewritten to, is missing from `coordinator/20-delegation-rules.md`, or when the Work item scoping is.
- [ ] 3.3 Rename the journey to `test/fixtures/journeys/status-report.yaml` and change its text together with `test/e2e/mock/github_api.go:162`, whose title it quotes. Edit the text inside `qualify-interactive-pulse.spec.ts`, `qualify-scheduled-pulse.spec.ts` and `action-chips-personas.spec.ts`; #507 renames the first two and the generated config. Acceptance: the derivation contract test passes on the renamed fixture, and `task ui:check` passes.
- [ ] 3.4 Integration test on the composed rig (`cmd/semteams/rule_rig_integration_test.go:83`) with the mock model: publish `/status`, then `/status <request>`, as user messages. Acceptance: the bare command gives a coordinator task whose prompt is the exact `@status` request for all configured projects, and the other keeps its request word for word after `@status`; each is followed by a `researcher-research-plan` task. It fails when `status` is mapped to another hint and when the default request is a different one. With `TestScheduledCronPatternBKillSwitch`, which shows the schedule giving the same kind of coordinator task, this covers both ways in.
- [ ] 3.5 Delete the `pulse_run_id` fallback at `emitartifact/executor.go:491-495` and `githubread/executor.go:248-252`. Acceptance: both packages' tests pass unchanged.

## 4. Specs and documents

- [ ] 4.1 Apply D5-A: `git mv openspec/specs/program-pulse-github-read openspec/specs/status-report-github-read`, apply the wording there and in `research-containment` and `observable-work`, and point the test citations at the new names. Only names and wording change here; the new behavior arrives with the delta at 5.4. Acceptance: `git diff` of the three specs shows no other edit; `task test:spec` and `task spec:check` pass.
- [ ] 4.2 Update `README.md`, `AGENTS.md`, `.agents/rules-index.md`, the two svelte contracts, the `preflight` skill, `docs/ROADMAP.md`, `docs/demo-mvp-claims.md`, `docs/product/`, `configs/rules/*/README.md`, `openspec/project.md`, `openspec/config.yaml`, and the remaining code comments and fixture titles. Acceptance: `AGENTS.md` is under 24,000 bytes and `task ateam:doctor` passes.
- [ ] 4.3 List what still has the word in the pull request, with the reason. Acceptance: `git grep -il pulse -- ':!openspec/changes' ':!docs/adr' ':!docs/migrations'` prints only `docs/release.md` (v0.4.0 notes), the Svelte files with the CSS animation, and the two browser specs #507 renames.

## 5. Verify, review, archive

- [ ] 5.1 Once the host is free, run `task ui:test:e2e:agentic:action-chips` and both `qualify-*-pulse` specs on fresh stacks. Acceptance: all pass, with the results in the pull request.
- [ ] 5.2 `task validate` passes on a clean tree.
- [ ] 5.3 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
- [ ] 5.4 In one documents-only commit, run `openspec archive rename-pulse-to-status` with every task ticked. Acceptance: `task spec:check` and `task test:spec` pass.
