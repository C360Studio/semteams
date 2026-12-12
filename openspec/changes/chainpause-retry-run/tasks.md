# Tasks: operator retry continues in a linked run (#465)

## 1. Approval

- [ ] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1-D4) and the spec delta at the digest `task spec:queue` prints.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Retry entry (D1, D3)

- [ ] 2.1 `chainpause.DecisionHandler.retry` (`cmd/semteams/chainpause/decision_handler.go:143-262`): resolve the pack from `agent.loop.role`; resolve the failed run from `agent.run.entity-id`, or else `agent.lineage.run-loop-entity-id`; require that run's origin to be a coordinator loop whose decision matches the pack; derive the UUIDv5 retry loop ID; `agentrun.Mint` with origin = that coordinator; write `agent.run.parent-entity-id`; apply the D3 repeat guard; publish the pack's first step (`LoopID` = `RunID` = retry ID, `ParentLoopID` = coordinator, lineage in `Metadata`); then stamp `agent.run.handoff`. Pass the lifecycle manager at `cmd/semteams/main.go:488`. Acceptance: unit tests for each fail-closed input (role, run, origin, mint, parent link → nothing published) and the repeat matrix (`completed`/`failed`/`executing` → 409; `dispatched` without loop → publish; with loop → handoff only); `task mutate:check` removing the phase guard reports detection.
- [ ] 2.2 First-step contract test: each pack's retry entry matches the `publish_agent` fields of `configs/rules/research/01-coordinator-research-spawn.json` and `configs/rules/autoresearch/01-coordinator-autoresearch-spawn.json` (role, model, `loop_max_iterations`, `tool_choice`, `action_allowlist`, properties, lineage keys). Acceptance: a mutant changing one field in a rule copy is detected.

## 3. Autoresearch answer path (D2)

- [ ] 3.1 Add `configs/rules/autoresearch/14b-retry-completed-result-to-origin.json` as D2-A says, and the pack contract-test row for it. Acceptance: `TestPredicateContract` and the autoresearch pack contract tests pass; the rule is refused without the parent-link condition.

## 4. Proof per path (D4)

- [ ] 4.1 Extend `ui/e2e/agentic/qualify-run-failed-retry.spec.ts` (and its fixture) for the planner path: retry run `completed`, parent link, failed run still `failed`, answer `user.response` on the original channel. Acceptance: passes on a fresh stack; with 2.1 reverted (`cp` + `shasum -a 256` restore) it fails at the run-completed assertion.
- [ ] 4.2 Rule-rig integration test (`cmd/semteams`, integration tag): retrying a failed research gather spawns a planner in the retry run; the fan-out and join land on it; the retry run reaches `completed`; the wake-up coordinator is published. Acceptance: `GOFLAGS=-tags=integration go test ./cmd/semteams/ -run <Test> -race -p 1`.
- [ ] 4.3 Rule-rig integration test: retrying a failed autoresearch step spawns a baseline in the retry run; after approval, the retry run reaches `completed`, `14b` copies the approval to the original coordinator, and `15` publishes the answer task. Acceptance: as 4.2; a mutant dropping `14b` is detected.
- [ ] 4.4 `task validate` on a clean tree at the branch head.

## 5. Review and archive

- [ ] 5.1 `go-reviewer` lane cross-agent review records `Verdict: APPROVE` at the head.
- [ ] 5.2 `openspec archive chainpause-retry-run` in one documents-only commit.
