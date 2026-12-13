# Tasks: operator retry continues in a linked run (#465)

## 1. Approval

- [x] 1.1 Owner approves `proposal.md`, `design.md` (D1-D4 and the Round-limit read) and both spec deltas at the digest `task spec:queue` prints. After three judge Nos on this change the approval is the owner's, not a judge's.

## 2. Retry entry (D1, D3)

- [x] 2.1 (evidence and choices outside the design: `notes/2.1.md`) `chainpause.DecisionHandler.retry` (`cmd/semteams/chainpause/decision_handler.go:143-262`):
  - Require the failed loop L to have one live retryable role (`cmd/semteams/chainpause/pauser.go:127-139`, minus `dispatch`), `agent.loop.outcome` in `[failed, truncated]`, and one run or lineage anchor F.
  - Walk `agent.run.parent-entity-id` with `ReadEntityAll` (`cmd/semteams/chain/entity_reader.go:60-63,118-128`), at most 32 hops, to a root run whose single same-authority origin is a coordinator C that decided the matching pack.
  - Derive the UUIDv5 retry ID R. Mint `run(R)` with origin `loop(R)` and write `agent.run.parent-entity-id = run(F)`.
  - Apply the D3 repeat guard. Publish the pack's first step (`LoopID = RunID = R`, `ParentLoopID = C`, autoresearch lineage `autoresearch-run = R`), then stamp `agent.run.handoff = C`.
  - Map invalid input to HTTP 400 and a started run to HTTP 409 (`cmd/semteams/chainpause/http.go:77-90`). Pass the lifecycle manager at `cmd/semteams/main.go:488`, and update the legacy tests (`cmd/semteams/chainpause/decision_handler_test.go:55-180`).

  Acceptance: unit tests cover each 400 input and the mint and parent-link failures with nothing published, and the repeat matrix (`completed`/`failed`/`executing` → 409; `dispatched` without loop → publish; with loop → handoff only). `task mutate:check` removing the phase guard reports detection, and so does a mutant setting the origin to C.
- [x] 2.2 First-step contract test: each pack's retry entry matches the `publish_agent` fields of `configs/rules/research/01-coordinator-research-spawn.json` and `configs/rules/autoresearch/01-coordinator-autoresearch-spawn.json` (role, model, `loop_max_iterations`, `tool_choice`, tools, `action_allowlist`, prompt meaning, property and lineage keys). A separate assertion checks each resolved ID: C for `ParentLoopID`, the handoff and the prompt's `read_loop_result` target; R for origin loop, `LoopID`, `RunID`, `autoresearch-run` lineage and `run_loop_id`. Acceptance: a mutant changing one rule field is detected, and so is a mutant setting the autoresearch lineage to C.

## 3. Autoresearch return path (D2)

- [x] 3.1 Add `configs/rules/autoresearch/{15b-retry-origin-approved,17b-retry-origin-clarification,19b-retry-origin-failed}-to-coordinator.json` as the Round-limit read § Return mechanics says (`14`/`16`/`18` unchanged). Wire them in `configs/flow-bootstrap.json` and `configs/e2e-flow-bootstrap.json` (`test/contract/predicate_contract_test.go:237`). Classify them as `dispOriginReply` and sibling-sync them in `test/contract/agent_run_pack_test.go:801-918,1017-1039`; keep `test/contract/research_loop_budget_test.go:31-60` passing. Acceptance: contract tests pass; a mutant dropping the `agent.loop.run == $entity.instance` condition is detected.

## 4. Proof per path (D4)

- [x] 4.1 Planner delivery: extend `ui/e2e/agentic/qualify-run-failed-retry.spec.ts` and its fixture. Assert the parent link, that the retry run reaches `completed`, that the failed run stays `failed`, and that a `user.response.*` with the coordinator's answer reaches the original channel, told apart from the earlier failure message (the `/message-logger` assertion of `research-fanout.spec.ts`). Acceptance: passes on a fresh stack; with 2.1 reverted (`cp` + `shasum -a 256` restore) it fails at the run-completed assertion.
- [x] 4.2 Gather delivery: a new mock-LLM probe and fixture in which a research gather fails and is retried. The planner in the retry run fans out and joins, and the probe makes the 4.1 assertions. Acceptance: passes on a fresh stack.
- [x] 4.3 Autoresearch delivery: a new mock-LLM probe and fixture in which an autoresearch propose (lineage-only) fails and is retried. It makes the 4.1 assertions, with the answer published through `14` → `15b`. Acceptance: passes on a fresh stack; a mutant dropping `15b` fails it.
- [x] 4.5 Autoresearch state and returns: a rule-rig integration test in a new `cmd/semteams/autoresearch_retry_integration_test.go` (integration tag), apart from PR #466's `rule_rig_integration_test.go`. It runs for a failed baseline and for a failed propose. After the baseline tool runs with the retry's actual metadata, cap and baseline land on `run(R)`, `02` seeds and `05` dispatches on R, and the descendants carry R and R's run entity ID. A retried propose's clarification flows through `16` → `17b`, and a re-failed retry flows through `18` → `19b`, with no return fact on C or the failed run. Parent-link-only, `origin = C` and non-self-rooted baselines are rejected. Acceptance: `GOFLAGS=-tags=integration go test ./cmd/semteams/ -run <Test> -race -p 1`; a mutant swapping R back to C is detected.
- [x] 4.4 `task validate` on a clean tree at the branch head. Passed at `45acf86d` (Go, UI, Governance); this tick is the only later change.

## 5. Review and archive

- [x] 5.1 `go-reviewer` lane cross-agent review records `Verdict: APPROVE` at the head. codex (gpt-6.3-astra, high) at `e4c8ffd4`, after one round of REQUEST CHANGES at `432ee668`.
- [x] 5.2 `openspec archive chainpause-retry-run` in one documents-only commit.
