# Design: milestone callbacks run under Start's ctx again (#457)

## Context

Line numbers are at `0a734349` (main), SemEngine `v0.1.0-alpha.16`, frozen SemStreams `8b99efe9`.

- `MilestoneSubscriber.Start` documents "The ctx controls callback authority" and that Stop "cancels it" after both
  Closed signals (`internal/agentic/agentrun/agentrun.go:932-935`). It derives `runCtx` from Start's ctx
  (`agentrun.go:967`) and passes it to `client.ConsumeInternalStreamWithConfig` for both lanes
  (`agentrun.go:1000-1002`, `1064-1066`). The owner's stop calls `o.cancel()` only after both Closed waits
  (`agentrun.go:888-892`); the failed-rollback closure reaches the same `o.cancel()`.
- Frozen SemStreams ran each handler on the caller's ctx (`semstreams natsclient/stream.go:525`, `msgCtx := ctx`).
- SemEngine uses that ctx for setup only and runs handlers on a client-owned root
  (`semengine natsclient/stream.go:473-474`, `:563`; `clientOwnedHandlerContext()` at `:460-462`), adding trace
  values and a 30 s per-message timeout (`:578-588`). It offers a caller handler context only for port consumers
  (`ConsumeStreamWithConfigContexts`, `:727-739`), which #454 used for dispatch, model and tools (`18e36660`). There
  is no internal-stream variant, so nothing cancels an in-flight milestone callback when `runCtx` ends.
- The callback is `consumeLane` (`internal/agentic/agentrun/milestone_settlement.go:258-277`). It hands its ctx to
  `deliverylane.Consume` → `ConsumeDeliveryWithHeartbeat`, which on `ctx.Done()` cancels the work, joins it and
  settles the work's own decision (`semengine natsclient/delivery_settlement.go:369-372`).
- A handler or resolution that returns `context.Canceled`/`DeadlineExceeded` is Transient (`milestone_settlement.go:141-142`,
  unknown resolution errors `:199-204`), so the delivery settles as a delayed Retry, not Ack or Terminate.
- Start's ctx is the boot ctx: `milestone.Service.Start` passes its own ctx straight through
  (`internal/agentic/milestone/milestone_service.go:111`), registered at `cmd/semteams/main.go:991-992`.

## Goals / Non-Goals

Goals: an in-flight milestone callback's ctx ends when Start's ctx ends or the owner cancels, as on the frozen pin,
while keeping SemEngine's trace values, per-message timeout and client-close cancellation; the Start doc comment is
true again.

Non-goals: changing controlled Stop ordering (it cancels after Closed, so no callback is in flight); asking
SemEngine for a new API; asserting the cancel inside #456's failed-rollback test (that file belongs to PR #456).

## Decisions

### D1. Restore cancellation locally in `consumeLane` (recommended)

Options:

1. **Local merge (recommended).** `consumeLane` takes `runCtx`; per delivery it derives
   `ctx, cancel := context.WithCancel(msgCtx)` and `stop := context.AfterFunc(runCtx, cancel)`, deferring both. The
   callback ctx then ends on whichever comes first: Start's ctx, the owner's cancel, SemEngine's per-message timeout,
   or client Close. About ten lines in one unexported function; no exported surface; no SemEngine change.
   Forecloses nothing: if SemEngine later adds an internal-stream handler context, the merge can be dropped.
2. **Documentation only.** Rewrite `agentrun.go:932-935` to say callbacks are bounded by the 30 s per-message
   timeout, not Start's ctx. No behavior change, but a boot abort or shutdown keeps a callback writing to the
   graph for up to 30 s after its owner ended it, and a failed rollback's retained stop waits on a callback its
   cancel cannot reach. Users already reach both, so choosing this is a disclosure the owner must accept.
3. **Upstream API.** Ask SemEngine for `ConsumeInternalStreamWithConfigContexts` and pass `runCtx`. Cleanest end
   state, but blocks #457 on a SemEngine release and a re-pin outside this milestone's scope.

Adopter seam: nothing exported changes. A developer adding a milestone handler gets the frozen contract back: its ctx
ends when the subscriber's owner ends it, and a cancelled handler is retried later (D2). Doing nothing leaves the
documented contract false.

### D2. A cancelled delivery settles as a delayed Retry (consequence, recommended to keep)

With D1.1, a callback cancelled mid-work returns a cancellation error, classified Transient, and the delivery is
NAKed with `milestoneRetryDelay` and redelivered to the next subscriber, using one of `MaxDeliver: 5` attempts. That
is the frozen behavior and already the outcome when the per-message timeout fires. The alternative, leaving it
unsettled so AckWait (30 s) redelivers it, would need a new decision path and would not consume less of the budget.

## Risks / Trade-offs

- A handler cancelled after a partial graph write is redelivered; handlers must already tolerate redelivery (the
  per-message timeout and MaxDeliver exist today), so this adds no new class of partial work.
- `context.AfterFunc` registers one callback per delivery; `stop()` in a defer releases it. No goroutine leaks when
  `runCtx` outlives the delivery.
- After `MaxDeliver` attempts on repeated aborted boots, a milestone reaches the counted exhaustion path, as on the
  frozen pin.

## Migration Plan

No stored state or config changes. Revert is the one commit.

## Open Questions

1. **Owner:** fix (D1.1) or disclose (D1.2)? Recommended: D1.1. This case already reaches users, so the choice is the
   owner's (protocol § 4 *Hold-my-beer*, "Fix or disclose a case users already reach").
