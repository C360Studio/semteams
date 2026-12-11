# Design: rollback-boundary-evidence (#287)

## Context

Line numbers are at `a5f40f13` (main `0a734349` plus this branch's tests); #458 shifts them by about two.

- `internal/agentic/agentrun/agentrun.go:522` `MilestoneSubscriber` struct; `:943` `Start(ctx, client
  *natsclient.Client, cfg)`. It acquires two durable lanes through the concrete client:
  `client.ConsumeInternalStreamWithConfig` at `:1000` (complete) and `:1064` (failed).
- Rollback sites: `:1054-1061` after the failed lane's `ValidateHeartbeatDeliveryPolicy` (`:1051`) fails, and
  `:1072-1077` after the failed acquisition fails. Both call `lifecyclecleanup.RollbackFailedStart(ctx, stop)` and
  return `stop` only when the rollback failed.
- The rollback budget is a SemEngine constant (`pkg/lifecyclecleanup/lifecyclecleanup.go:30` at `v0.1.0-alpha.16`).
- `owner.stop` (`agentrun.go:848-908`) drains each binding once, waits for `Closed` under its ctx and keeps the
  bindings when a wait fails (`:901`); `milestone_owner_internal_test.go:116` covers its drain-once re-await.
- Boot path: `cmd/semteams/main.go:991` registers `milestone.NewService(sub, natsClient, ...)`;
  `internal/agentic/milestone/milestone_service.go:111` calls `s.subscriber.Start`.
- Sibling pattern: model, dispatch, loop and tools carry an unexported `consumeStream` field that replaces the client
  call when set (`internal/agentic/model/component.go:68`, used at `:414`).
- Review round 1 (https://github.com/C360Studio/semteams/pull/456#issuecomment-7624713356) rejected
  `rollback_retention_integration_test.go`: callback admission raced the second acquisition, with no seam-free
  boundary that orders them. The judge chose a seam
  (https://github.com/C360Studio/semteams/pull/456#issuecomment-7625109215).
- PR #458 (#457) changes the third argument at both call sites to `s.consumeLane(runCtx, ...)`; it lands first.

## Goals / Non-Goals

Goals: prove both agentrun rollback branches deterministically, covering the joined error, the retained `stop`, and
release of the exact handle without a second Drain; keep production behavior identical when the seam is unset.

Non-goals: callback-context behavior (#457/#458); any other seam; a configurable budget; exported injection API.

## Decisions

**D1. Where the seam sits.**
- (a, recommended) An unexported field on `MilestoneSubscriber`, `consumeInternal func(context.Context,
  natsclient.StreamConsumerConfig, func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error)`. `Start`
  picks it, or `client.ConsumeInternalStreamWithConfig` when nil, once, and uses it at both sites with unchanged
  arguments and order. Cost: one field and three lines. Blast radius: `agentrun` only. Forecloses nothing.
- (b) An interface parameter on `Start` replacing `*natsclient.Client`. This is exported surface reachable from
  `milestone` and `cmd/semteams`, and touches three packages. Rejected.
- Adopter seam: nobody outside the package can set the field; doing nothing keeps today's behavior.

**D2. How the retained branch is proven.**
- (a, recommended) An internal test (`package agentrun`). The first acquisition returns a fake handle whose
  `Closed` stays open; the second returns a sentinel error. `Start` runs the real helper, which spends its 5 s
  budget. The test asserts `errors.Is` sentinel and `context.DeadlineExceeded`, a non-nil `stop`, then closes
  `Closed` and asserts `stop` returns nil, a second `stop` returns nil, and Drain was called once. A
  `t.Cleanup` once-only close is registered when the handle is made, and every wait is bounded.
- (b) Keep real NATS and order the callback with a retry loop. Rejected in round 1.

**D3. The policy-failure branch.** With the same seam, the complete-lane fake cancels Start's ctx before returning
its handle, so `ValidateHeartbeatDeliveryPolicy` at `:1051` fails on the ended context (`delivery_settlement.go:165`
at the pinned tag) and `:1054-1061` runs. Recommended: prove it (both the cleared and retained outcomes). Alternative:
keep it recorded as unreached.

## Risks / Trade-offs

- The proof uses a fake handle, not NATS. Real consumer lifecycle stays covered by the carried integration tests
  (`agentrun_integration_test.go:374`, `:444`); the new test is labelled an internal caller test.
- Each retained case spends the real 5 s budget: about 10 s added to `go test ./internal/agentic/agentrun`.
- Merge overlap with #458 at both call sites: resolved by merging `origin/main` after #458 and keeping `runCtx`.

## Migration Plan

None: an unset field preserves behavior; no config, data or API change.

## Open Questions

None open. D1 to D3 carry recommended options; the judge's ruling settled seam versus disclosure.
