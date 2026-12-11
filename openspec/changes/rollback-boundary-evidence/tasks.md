# Tasks: prove the failed-start rollback contract (#287)

## 1. Approval

- [ ] 1.1 Approve `proposal.md` by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. Touches no gate file, so a judge may rule it under hold-my-beer.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Inventory

- [ ] 2.1 Write `notes/2.1.md`: for each helper property (`lifecyclecleanup.go:30,36-57` at `v0.1.0-alpha.16`) and each caller obligation (lines 7-17), and for each caller (model, dispatch, loop incl. trajectory reconciler, tools, milestone, agentrun), name the test that proves it or mark it a gap. Acceptance: every cell names a test `file:line` or a task in § 3.

## 3. Tests

- [ ] 3.1 dispatch: a failed `Start` whose rollback succeeds clears the cleanup obligation and leaves the component terminal (`dispatch/component.go:411-415`). Acceptance: test cites the spec; `task mutate:check` reports `detection` for removing the clear.
- [ ] 3.2 agentrun: a delivery-policy failure on `agent.failed.*` rolls back the complete lane (`agentrun.go:1054-1061`). Acceptance: integration test with mutation `detection`, or `notes/2.1.md` records why no seam-free test reaches it.
- [ ] 3.3 agentrun: a rollback that outlives the 5 s budget returns the joined error and a non-nil `stop` that later releases the retained handle without a second Drain (`agentrun.go:1072-1077`). Acceptance: integration test; mutation `detection`.
- [ ] 3.4 Every other gap `notes/2.1.md` names, including any case where a controlled `Stop` and an aborted `Start` are not told apart. Acceptance: one test per gap; mutation `detection` each, recorded in `notes/3.4.md`.
- [ ] 3.5 Carried `deliverylane` tests (first-fatal latch, health-write before observer drain, exact-handle drain-once, observer join) stay green; external-consumer compilation is the #454 build at `0a734349` (cite its `Repository CI` run).

## 4. Gates, review and archive

- [ ] 4.1 `task validate` on a clean tree and `task test:integration` (serialized on the shared Docker host); `task test:spec` passes. Acceptance: both quoted in the PR's `Review request`; cross-agent `go-reviewer` review.
- [ ] 4.2 After the approving review record, archive this change (`openspec archive rollback-boundary-evidence`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
