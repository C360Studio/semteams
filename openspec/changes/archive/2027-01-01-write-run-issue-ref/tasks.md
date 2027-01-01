# Tasks: record which work item a run was started for (#464)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

Docker stacks and `task validate` wait while another session on this host runs one. No real-model run is part of this change.

## 1. Approval

- [x] 1.1 `proposal.md`, `design.md` (D1 to D4, D4 as option A or B) and the spec deltas are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit.

## 2. Runtime

- [x] 2.1 Merge `main` once PR #527 is in, and read `ChatBar.svelte` again. Acceptance: the line numbers these tasks cite are corrected where they moved, and `/loop`, `/loops` and `/help` still go out without the line.
- [x] 2.2 Failing tests first, then D1-A and D3-A: the parser, and the birth fact in `LoopExecutionEntity.Triples()` with its entry in `BirthPredicates`. Premise: `loop_execution_entity.go:101-160`, `component.go:1054`. Acceptance: the header variants of `overlays.test.ts:506-526` and a mixed-case one give the lower-case reference; a malformed or misplaced header, and every other role, give none; a prompt longer than the stored description limit still does; a message that continues a live loop leaves its reference as it was (`loop/handlers.go:935-945`, `graph_writer.go:132-141`); `task mutate:check` reports `detection` for the role check, the start anchor and the lower-casing removed.
- [x] 2.3 Failing tests first, then the run write of D2-A: the `AgentRun` field, its name in `agentrun`'s `init()`, and the new `Mint` parameter passed from the firing loop. Premise: `agentrun.go:95-107` and `:299-349`, `publish_agent.go:299-313`. Acceptance: a run with no reference has no such fact; a repeated mint changes nothing; `detection` for the dropped value.
- [x] 2.4 Failing tests first, then the two restarts of D2-A: the rule handler's read of the firing loop's run, and the copy in `cmd/semteams/chainpause/retry.go`. Premise: `publish_agent.go:336-345`, `retry.go:184-195` and `:430`. Acceptance: both new runs carry the reference; an unreadable run gives an unlinked run and one error log; `detection` for each copy removed.
- [x] 2.5 One integration test in `cmd/semteams`, on real NATS with the live rule files: a header-only message through dispatch, then a stored `research` decision, gives a run entity with the reference. Acceptance: it fails with the `Mint` argument emptied.
- [x] 2.6 Correct the description in `cmd/semteams/vocab/vocab.go:266-268` and its test: lower case, and written. Acceptance: the package's tests pass.
- [x] 2.7 From round 1 of the review: read the Work item header exactly as `main`'s reader did. Whitespace is JavaScript's, no line break is accepted between the number and the closing bracket, and U+017F and U+212A are not read as ASCII letters. Correct two comments in `overlays.ts`. Acceptance: the record's six rows and one for U+212A in the words `Work item` are in `work_item_headers.json`, and the rows that differed fail on the earlier parser; a throwaway comparison with `main`'s `extractScopedWorkItemRef` finds no difference.

## 3. Work page

- [x] 3.1 Failing tests first, then D4-A in the lookup of `overlays.ts`: one listing for the lower-case reference, rows by identity, and a run's coordinator from the listed loop with its instance, else its handoff. Remove the listing of `agent.loop.description`, `extractScopedWorkItemRef` and `GITHUB_RUNS_UNSUPPORTED`; fixture bindings by prompt keep their path. `WORK_ITEM_REF_UNMATCHED_REASON` becomes "No matching run reference was found." Premise: `overlays.ts:45-46`, `:312-320` and `:410-512`, `source.ts:56-57`, `work-board.spec.ts:432`. Acceptance, each with a mutation that fails (`cp` and SHA-256 restore):
  - one test for each of states 1 to 24 in `notes/3.1.md`, in entity-ID order, and one for a listing cut short;
  - ruling 3: a reply inside an unscoped run is one row with no run, and a reply listed first inside a run of the same item leaves that run its own coordinator; both stay so when the run's handoff names the reply as well (state 18);
  - a stamped run is found for an item spelled in another case, and no match is `partial`;
  - with a header-only run A and a stamped run B on one item, only B is listed and the lookup is `complete`.
- [x] 3.2 Failing tests first, then D4-A in `WorkItemOverview.svelte` and `workView.ts`. Premise: `WorkItemOverview.svelte:67-69`, `:97-110`, `:372-384`, `:456-485`, `workView.ts:110-120`. The test fixtures that pair `run-1` with `loop-1` get matching IDs. Acceptance, each with a mutation that fails (`cp` and SHA-256 restore):
  - a failed run with one retry, and with two, has an option for each; choosing one reads that run's graph facts and presses exactly one;
  - with a retry chosen, the health and waiting panels are absent, and they return with the first run;
  - a run and a reply listed on the same item each open their own loop, trajectory and link;
  - a chosen row with no run stays chosen when a reload gives it one, while another run is listed first;
  - the complete A and B case reads "1 run recorded for this item."; a direct answer and a listing cut short keep their rows and reason and show no total;
  - two rows with no run have different names, and "at least N runs" counts neither;
  - the work-board journey passes with the new text.
- [x] 3.3 Share the header cases between `workContext.test.ts` and the Go parser's tests. Premise: `workContext.svelte.ts:41-47`. Acceptance: changing the line's format in `formatWorkScopeHeader` fails a test that names the parser.
- [x] 3.4 Keep the header-only HTTP case of `ui/e2e/agentic/qualify-work-item-ref.spec.ts` with its unmatched step, and add one that opens the item and sends from the chat bar. Acceptance: both pass on a fresh mock-LLM stack, and the run entity carries the reference in each.
- [x] 3.5 Update `docs/adr/065-semengine-substrate-cutover.md:108` and `docs/migrations/semengine-qualification/README.md:14,137` with a dated note that the link is now written. The measured results stay as recorded.

## 4. Gates, review and archive

- [x] 4.1 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [x] 4.2 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
- [x] 4.3 In one documents-only commit, archive this change with every task ticked. Acceptance: `task spec:check` and `task test:spec` pass.
