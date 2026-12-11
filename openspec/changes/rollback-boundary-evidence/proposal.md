# Prove the failed-start rollback contract on the absorbed agent runtime (#287)

Approved-by:
Judged-by: codex (gpt-6-astra, high) sha256:8414ae7c3ed8

Track: design (revised after review round 1 on #456 and the judge's ruling
https://github.com/C360Studio/semteams/pull/456#issuecomment-7625109215). Tests plus one private acquisition seam in
`MilestoneSubscriber.Start`; the nil default preserves the existing client call. That production edit touches the
boot path (`cmd/semteams/main.go:991` registers the milestone service, whose Start calls this one), so the change
carries `design.md`. It adds no spec Requirement, no exported surface and no durability or ack change, and its tasks
change no gate file (`.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **One private hook in the milestone subscriber, nothing else in production code.** The subscriber gets a hidden
  hook its own tests can fill to stand in for the message bus when it binds its two listeners. Left empty, as it is
  everywhere outside tests, the subscriber binds exactly as today. Defects a test finds are still filed separately,
  not fixed here.
- **The cleanup-failure case is proven with a controlled stand-in, not a live message bus.** The test holds the first
  listener open past the five-second cleanup budget and checks that start reports both failures and hands back a
  cleanup it can finish later. The earlier live-bus test, which could not control the order of events, is removed.
- **The same hook also proves the earlier rollback branch** that was recorded as unreachable: the test ends the
  start context while the first listener binds. No second hook is added.
- **The pull request closes #287 when it merges.** The owner dropped the issue's separate close confirmation on
  2026-12-11 (https://github.com/C360Studio/semteams/issues/287#issuecomment-7625634679).

## Why

#404 (PR #454) adopted SemEngine's public `RollbackFailedStart` in the absorbed components; #287 asks for proof per
caller that the contract still holds, including a retained cleanup that survives a failed rollback. The helper's
guarantees at `v0.1.0-alpha.16` are in `notes/2.1.md`. Review round 1 rejected the real-NATS agentrun test because
callback admission raced the failing acquisition, and no seam-free boundary orders them (`design.md` Context).

## What changes

- Caller tests for model, dispatch, loop, tools and milestone (done; bounded after round 1).
- `MilestoneSubscriber` gains an unexported `consumeInternal` field used for both acquisitions, in order.
- An internal agentrun caller test proves both rollback branches (`agentrun.go` policy-failure and acquisition-
  failure sites) with controlled handles; `rollback_retention_integration_test.go` is deleted.

## Non-goals

- Any other production change, the callback-context fix (#457, PR #458), SemEngine changes, pack activation,
  payload transfer, durability guarantees, paid runs or retained-state conversion.

## Impact

- `internal/agentic/agentrun/agentrun.go` (one field, two call sites) and a new internal test; caller tests in
  `internal/agentic/{model,dispatch,loop,tools,milestone}`; this change's `notes/` and `design.md`.
- Lands after #458, merged from `origin/main`, keeping #458's `runCtx` arguments at both call sites.
