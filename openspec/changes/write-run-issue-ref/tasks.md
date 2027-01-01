# Tasks: record which work item a run was started for (#464)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

Docker stacks and `task validate` wait while another session on this host runs one. No real-model run is part of this change.

## 1. Approval

- [ ] 1.1 `proposal.md`, `design.md` (D1 to D4) and the spec deltas are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval

## 2. Runtime

- [x] 2.1 Merge `main` once PR #527 is in, and read `ChatBar.svelte` again. Acceptance: the line numbers these tasks cite are corrected where they moved, and `/loop`, `/loops` and `/help` still go out without the line.
- [ ] 2.2 Failing tests first, then D1-A and D3-A: the parser, and the birth fact in `LoopExecutionEntity.Triples()` with its entry in `BirthPredicates`. Premise: `loop_execution_entity.go:101-160`, `component.go:1054`. Acceptance: the header variants of `overlays.test.ts:506-526` and a mixed-case one give the lower-case reference; a malformed or misplaced header, and every other role, give none; a prompt longer than the stored description limit still does; `task mutate:check` reports `detection` for the role check, the start anchor and the lower-casing removed.
- [ ] 2.3 Failing tests first, then the run write of D2-A: the `AgentRun` field, its name in `agentrun`'s `init()`, and the new `Mint` parameter passed from the firing loop. Premise: `agentrun.go:95-107` and `:299-349`, `publish_agent.go:299-313`. Acceptance: a run with no reference has no such fact; a repeated mint changes nothing; `detection` for the dropped value.
- [ ] 2.4 Failing tests first, then the two restarts of D2-A: the rule handler's read of the firing loop's run, and the copy in `cmd/semteams/chainpause/retry.go`. Premise: `publish_agent.go:336-345`, `retry.go:184-195` and `:430`. Acceptance: both new runs carry the reference; an unreadable run gives an unlinked run and one error log; `detection` for each copy removed.
- [ ] 2.5 One integration test in `cmd/semteams`, on real NATS with the live rule files: a header-only message through dispatch, then a stored `research` decision, gives a run entity with the reference. Acceptance: it fails with the `Mint` argument emptied.
- [ ] 2.6 Correct the description in `cmd/semteams/vocab/vocab.go:266-268` and its test: lower case, and written. Acceptance: the package's tests pass.

## 3. Work page

- [ ] 3.1 Failing tests first, then the lookup in `overlays.ts`: ask only for the lower-case reference, and remove the listing of `agent.loop.description`, `extractScopedWorkItemRef` and `GITHUB_RUNS_UNSUPPORTED`. Premise: `overlays.ts:312-320` and `:410-510`, `source.ts:56-57`. Acceptance: a stamped run is found for an item spelled in another case; no match is still `partial`; with a header-only run A and a stamped run B on one item, only B is listed; a mutation of each fails (`cp` and SHA-256 restore).
- [ ] 3.2 Failing tests first, then the wording of D4-A in `WorkItemOverview.svelte` and `WORK_ITEM_REF_UNMATCHED_REASON`. Premise: `WorkItemOverview.svelte:380-383`, `overlays.ts:45-46`, `work-board.spec.ts:432`. Acceptance: the A and B case reads "1 run recorded for this item."; no match reads "no run is recorded for this item" under `unknown`; the work-board journey passes with the new text.
- [ ] 3.3 Share the header cases between `workContext.test.ts` and the Go parser's tests. Premise: `workContext.svelte.ts:41-47`. Acceptance: changing the line's format in `formatWorkScopeHeader` fails a test that names the parser.
- [ ] 3.4 Keep the header-only HTTP case of `ui/e2e/agentic/qualify-work-item-ref.spec.ts` with its unmatched step, and add one that opens the item and sends from the chat bar. Acceptance: both pass on a fresh mock-LLM stack, and the run entity carries the reference in each.
- [ ] 3.5 Update `docs/adr/065-semengine-substrate-cutover.md:108` and `docs/migrations/semengine-qualification/README.md:14,137` with a dated note that the link is now written. The measured results stay as recorded.

## 4. Gates, review and archive

- [ ] 4.1 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [ ] 4.2 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
- [ ] 4.3 In one documents-only commit, archive this change with every task ticked. Acceptance: `task spec:check` and `task test:spec` pass.
