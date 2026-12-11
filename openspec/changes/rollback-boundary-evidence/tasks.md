# Tasks: prove the failed-start rollback contract (#287)

## 1. Approval

- [ ] 1.1 Approve `proposal.md` and `design.md` by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. Touches no gate file, so a judge may rule it under hold-my-beer. (Reopened: the first approval, Judged-by at `sha256:ee6f9e128c94`, covered the tests-only proposal; the seam revision needs a new one.) (Reopened again 2026-12-11: the owner's closure decision changed the last proposal decision bullet, so the approval at `sha256:8414ae7c3ed8` no longer matches.)
  Hold: OPEN-Q proposal awaits owner approval

## 2. Inventory

- [x] 2.1 Write `notes/2.1.md`: for each helper property (`lifecyclecleanup.go:30,36-57` at `v0.1.0-alpha.16`) and each caller obligation (lines 7-17), and for each caller (model, dispatch, loop incl. trajectory reconciler, tools, milestone, agentrun), name the test that proves it or mark it a gap. Acceptance: every cell names a test `file:line` or a task in § 3; the agentrun column and the unreached-branch section reflect the seam (reopened).

## 3. Tests

- [x] 3.1 dispatch: a failed `Start` whose rollback succeeds clears the cleanup obligation and leaves the component terminal (`dispatch/component.go:411-415`). Acceptance: test cites the spec; `task mutate:check` reports `detection` for removing the clear.
- [x] 3.2 agentrun internal caller test: the complete-lane acquisition (through `consumeInternal`, `design.md` D1) ends Start's ctx before returning its handle, so the failed lane's policy check fails and `agentrun.go:1054-1061` rolls back: cleared when the handle closes, retained (joined `DeadlineExceeded`, non-nil `stop`) when it stays open (D3). Acceptance: bounded waits and a once-only `t.Cleanup` release; `task mutate:check` `detection` for dropping the retained `stop`, dropping the joined error and skipping the rollback, under a short `-timeout`.
- [x] 3.3 Add the unexported `consumeInternal` field to `MilestoneSubscriber` and route both acquisitions through it, nil falling back to `client.ConsumeInternalStreamWithConfig` with arguments and order unchanged (#458's `runCtx` kept). An internal caller test fails the second acquisition with a sentinel while the first handle's `Closed` stays open past the 5 s budget: Start returns the sentinel joined with `DeadlineExceeded` and a non-nil `stop`; after the test closes `Closed`, `stop` returns nil, a second `stop` returns nil, and Drain was called once (`agentrun.go:1072-1077`, D2). Delete `rollback_retention_integration_test.go`. Acceptance: same bounds and mutant set as 3.2.
- [x] 3.4 Every other gap `notes/2.1.md` names, including any case where a controlled `Stop` and an aborted `Start` are not told apart. Acceptance: one test per gap; mutation `detection` each, recorded in `notes/3.4.md` (reopened for the agentrun mutants).
- [x] 3.5 Carried `deliverylane` tests (first-fatal latch, health-write before observer drain, exact-handle drain-once, observer join) stay green; external-consumer compilation is the #454 build at `0a734349` (cite its `Repository CI` run).

## 4. Gates, review and archive

- [ ] 4.1 `task validate` on a clean tree and `task test:integration` (serialized on the shared Docker host); `task test:spec` passes. Acceptance: both quoted in the PR's `Review request`; cross-agent `go-reviewer` review.
- [ ] 4.2 After the approving review record, archive this change (`openspec archive rollback-boundary-evidence`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
