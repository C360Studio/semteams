# Tasks: record which work item a run was started for (#464)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

Docker stacks and `task validate` wait while another session on this host runs one. No real-model run is part of this change.

## 1. Approval

- [ ] 1.1 `proposal.md`, `design.md` (D1 to D3) and the spec deltas are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval

## 2. Runtime

- [ ] 2.1 Merge `main` once PR #527 is in, and read `ChatBar.svelte` and `internal/agentic/dispatch/` again. Acceptance: the line numbers these tasks cite are corrected where they moved.
- [ ] 2.2 Failing tests first, then D1-A in Go: `issue_ref` on `HTTPMessageRequest`, `UserMessage` and `TaskMessage`, checked in `UserMessage.Validate`, copied in `buildTaskMessage`, compared in `validateRetainedDispatchTask`. Premise: `internal/agentic/dispatch/http.go:171-182`, `component.go:1047-1065`, `task_recovery.go:183-215`. Acceptance: both lanes carry a good value to the published task and refuse a bad one with an answer naming `issue_ref` and no task published; a redelivery with a different value is a mapping conflict; `task mutate:check` reports `detection` for the dropped copy, the dropped check and the dropped comparison.
- [ ] 2.3 Failing tests first, then the two writes of D2-A: the loop's birth fact and its entry in `BirthPredicates`; the `AgentRun` field, its name in `agentrun`'s `init()`, and the new `Mint` parameter passed from the firing loop. Premise: `loop_execution_entity.go:101-160`, `agentrun.go:95-107` and `:299-349`, `publish_agent.go:299-313`. Acceptance: a loop or run with no reference has no such fact; a repeated mint changes nothing; `detection` for the value dropped at each write.
- [ ] 2.4 Failing tests first, then the two restarts of D2-A: the rule handler's read of the firing loop's run, and the copy in `cmd/semteams/chainpause/retry.go`. Premise: `publish_agent.go:336-345`, `retry.go:184-195` and `:430`. Acceptance: both new runs carry the reference; an unreadable run gives an unlinked run and one error log; `detection` for each copy removed.
- [ ] 2.5 One integration test in `cmd/semteams`, on real NATS with the live rule files: a message with `issue_ref` through dispatch, then a stored `research` decision, gives a run entity with the exact text. Acceptance: it fails with the `Mint` argument emptied.
- [ ] 2.6 Correct the description in `cmd/semteams/vocab/vocab.go:266-268` and its test, which say nothing writes it yet. Run `task schema:generate` and regenerate the UI types. Acceptance: both drift checks pass.

## 3. Work page and chat bar

- [ ] 3.1 Failing tests first, then D1-A in `agentApi.ts` and `ChatBar.svelte`: the reference goes out exactly when the Work item line does. Premise: `agentApi.ts:224-233`, `ChatBar.svelte:103`. Acceptance: tests cover plain text, `/status`, `/research` and `/optimize` with an item open, and no reference with no item open, with a task selected, and for the lookup commands of #522; a mutation that drops the field fails (`cp` and SHA-256 restore).
- [ ] 3.2 Failing tests first, then D3-A in `overlays.ts`: remove the message listing and `extractScopedWorkItemRef`; remove `GITHUB_RUNS_UNSUPPORTED` from `source.ts`; correct the comments and the unmatched reason. Premise: `overlays.ts:45-46`, `:307-320`, `:410-510`, `source.ts:56-57`. Acceptance: with 50 unrelated loops the one linked run is found and the lookup is `complete`; a loop with only the header is not matched; no match is still `partial`; a mutation that puts the listing back fails.
- [ ] 3.3 Change `ui/e2e/agentic/qualify-work-item-ref.spec.ts` to open the item and send from the chat bar, and keep its unmatched step. Premise: its `startRun` posts the header with no reference. Acceptance: it passes on a fresh mock-LLM stack, and the browser's request carries `issue_ref`.
- [ ] 3.4 Update `docs/adr/065-semengine-substrate-cutover.md:108` and `docs/migrations/semengine-qualification/README.md:14,137` with a dated note that the link is now written. The measured results stay as recorded.

## 4. Gates, review and archive

- [ ] 4.1 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [ ] 4.2 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
- [ ] 4.3 In one documents-only commit, archive this change with every task ticked. Acceptance: `task spec:check` and `task test:spec` pass.
