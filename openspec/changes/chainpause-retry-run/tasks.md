# Tasks: operator retry continues in a linked run (#465)

## 1. Approval

- [ ] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1-D4) and the spec delta at the digest `task spec:queue` prints.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Retry entry (D1, D3)

- [ ] 2.1 `chainpause.DecisionHandler.retry` (`cmd/semteams/chainpause/decision_handler.go:143-262`): resolve the pack from `agent.loop.role`; resolve the failed run from `agent.run.entity-id`, or else `agent.lineage.run-loop-entity-id`; require that run's origin to be a coordinator loop whose decision matches the pack; derive the UUIDv5 retry loop ID; `agentrun.Mint` with origin = that coordinator; write `agent.run.parent-entity-id`; apply the D3 repeat guard; publish the pack's first step (`LoopID` = `RunID` = retry ID, `ParentLoopID` = coordinator, lineage in `Metadata`); then stamp `agent.run.handoff`. Pass the lifecycle manager at `cmd/semteams/main.go:488`. Acceptance: unit tests for each fail-closed input (role, run, origin, mint, parent link → nothing published) and the repeat matrix (`completed`/`failed`/`executing` → 409; `dispatched` without loop → publish; with loop → handoff only); `task mutate:check` removing the phase guard reports detection.
- [ ] 2.2 First-step contract test: each pack's retry entry matches the `publish_agent` fields of `configs/rules/research/01-coordinator-research-spawn.json` and `configs/rules/autoresearch/01-coordinator-autoresearch-spawn.json` (role, model, `loop_max_iterations`, `tool_choice`, tools, `action_allowlist`, prompt meaning, property and lineage keys). A separate assertion checks each resolved ID: C for origin, `ParentLoopID` and the prompt's `read_loop_result` target; R for `LoopID`, `RunID`, `autoresearch-run` lineage and `run_loop_id`. Acceptance: a mutant changing one rule field is detected, and so is a mutant setting the autoresearch lineage to C.

## 3. Autoresearch answer path (D2)

- [ ] 3.1 Add `configs/rules/autoresearch/14b-retry-completed-result-to-origin.json` as D2-A says, with its pack contract-test row. File an issue for clarification forwarding inside a retried autoresearch run (design Risks), linked from the PR. Acceptance: `TestPredicateContract` and the autoresearch pack contract tests pass; a mutant without the parent-link condition is detected.

## 4. Proof per path (D4)

- [ ] 4.1 Planner delivery: extend `ui/e2e/agentic/qualify-run-failed-retry.spec.ts` and its fixture. Assert the parent link, that the retry run reaches `completed`, that the failed run stays `failed`, and that a `user.response.*` with the coordinator's answer reaches the original channel, told apart from the earlier failure message (the `/message-logger` assertion of `research-fanout.spec.ts`). Acceptance: passes on a fresh stack; with 2.1 reverted (`cp` + `shasum -a 256` restore) it fails at the run-completed assertion.
- [ ] 4.2 Gather delivery: a new mock-LLM probe and fixture in which a research gather fails and is retried. The planner in the retry run fans out and joins, and the probe makes the 4.1 assertions. Acceptance: passes on a fresh stack.
- [ ] 4.3 Autoresearch delivery: a new mock-LLM probe and fixture in which an autoresearch propose (lineage-only) fails and is retried. It makes the 4.1 assertions, with the answer published by `15` on the original coordinator after `14b`. Acceptance: passes on a fresh stack; a mutant dropping `14b` fails it.
- [ ] 4.5 Autoresearch state: a rule-rig integration test (`cmd/semteams`, integration tag) for a failed baseline and for a failed propose. After the baseline tool runs with the retry's actual metadata, cap and baseline land on R's run, `02` seeds and `05` dispatches on R, and the descendants carry R and R's run entity ID. Acceptance: `GOFLAGS=-tags=integration go test ./cmd/semteams/ -run <Test> -race -p 1`; a mutant swapping R back to C is detected.
- [ ] 4.4 `task validate` on a clean tree at the branch head.

## 5. Review and archive

- [ ] 5.1 `go-reviewer` lane cross-agent review records `Verdict: APPROVE` at the head.
- [ ] 5.2 `openspec archive chainpause-retry-run` in one documents-only commit.
