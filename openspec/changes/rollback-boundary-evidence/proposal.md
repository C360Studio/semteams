# Prove the failed-start rollback contract on the absorbed agent runtime (#287)

Approved-by:
Judged-by: codex (gpt-6-astra, high) sha256:ee6f9e128c94

Track: quick. The change adds tests only, under `internal/agentic/`; it adds no spec Requirement (new tests cite
`framework-adoption` "Frozen framework adoption preserves qualified product behavior"), adds no exported surface, and
changes no boot path, durability or ack behavior. Its tasks change no gate file (`.agents/review-policy.json`,
`.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Tests only, no production change.** Each gap is closed with a test against the code as merged in #454. If a test
  shows the code breaks the contract, the defect is filed as its own issue and this change does not fix it, so
  approving here never approves a runtime change. (Alternative: fix defects in this change, which moves it to the
  `design` track and back to approval.)
- **The agentrun retained-cleanup case runs against real NATS and waits out the five-second budget.** The helper's
  budget is a constant in SemEngine (`pkg/lifecyclecleanup/lifecyclecleanup.go:30`), so the only way to make the
  rollback fail without a production seam is a callback that holds the first consumer open past it. That adds one
  ~5 s integration test (`task test:integration`, Docker). (Alternative: an unexported test seam in `agentrun.go`.)
- **A branch no test can reach without a seam is recorded, not forced.** The policy check at `agentrun.go:1051`
  fails only on an ended context or invalid input after the first lane bound; if no real-NATS test triggers it
  deterministically, `notes/2.1.md` records it as unreached with the reason. (Alternative: add a seam for it.)
- **The pull request says `Addresses #287`, not `Closes`.** The issue makes closure the owner's `CONFIRM-CLOSE`.

## Why

#404 (PR #454) adopted SemEngine's public `RollbackFailedStart` in the absorbed components; #287 is the evidence that
each caller still keeps the frozen contract. What the helper itself guarantees at `v0.1.0-alpha.16`
(`lifecyclecleanup.go:36-57`): parent values kept, parent cancellation and deadline dropped
(`WithTimeout(WithoutCancel(parent), 5s)`, line 52), synchronous call, a fresh 5 s budget per call (line 30), the
rollback error joined with the budget's error (line 56), nil parent and nil rollback refused before anything runs
(lines 45-50). The caller's obligations are the five in the package comment (lines 7-17).

Carried tests (`lifecycle_causal_test.go` in model, dispatch, loop, tools; `milestone_service_test.go`;
`TestIntegration_MilestoneSubscriberSecondFailureRollsBackFirstHandle`) already exercise most of this. A unit
coverage run at `0a734349` shows what they do not reach:

- `dispatch/component.go:411-415`: the successful-rollback branch (obligation cleared, component terminal).
- `agentrun/agentrun.go:1054-1061`: rollback after the `agent.failed.*` delivery-policy check fails.
- `agentrun/agentrun.go:1072-1077`: a rollback that fails and returns the retained `stop` closure.
(`tools/component.go:249-253` is also unreached, but it is the committed-start path, not rollback.)

## What changes

- One test per gap above, each with an independent oracle and `task mutate:check` evidence.
- An inventory note mapping each helper property and each of the five obligations to the test that proves it for
  model, dispatch, loop (with the trajectory reconciler), tools, milestone and agentrun.

## Non-goals

- Any change to production code, SemEngine, pack activation, payload transfer, durability guarantees, paid runs or
  retained-state conversion (#287 scope).

## Impact

- Tests in `internal/agentic/{dispatch,agentrun}` (others where the inventory finds a gap); this change's `notes/`.

Addresses #287.
