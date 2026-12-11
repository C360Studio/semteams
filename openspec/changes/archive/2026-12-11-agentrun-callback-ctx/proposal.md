# Milestone callbacks run under Start's ctx again

Approved-by: Coby Leuschke (2026-12-11) sha256:a128149a28a3

Track: design. The fix changes what an in-flight milestone delivery settles to when the subscriber's ctx ends
(ack behavior), and that ctx is the boot context (`milestone.Service.Start`). It touches one capability's
behavior with no new Requirement, so it is proposal-only (`skip_specs: true`); tests cite the existing
`framework-adoption` Requirement. Its tasks change no gate file (`.agents/review-policy.json`, `.agents/hosts/`,
`scripts/merge-check.sh`, `.github/workflows/`) and no agent instruction file.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- When the service that owns the agent-run milestone listener is aborted at boot or shut down, a milestone it is
  still processing is stopped at once and retried later, as before the SemEngine swap, instead of running on for
  up to 30 seconds after its owner ended it. The documented behavior becomes true again; nothing is only
  documented away.
- A milestone stopped that way is put back for a later retry after a short delay, using one of its five delivery
  attempts, the same as a milestone that times out today.

## Why

Since the SemEngine swap (#404, PR #454) the milestone listener's callbacks run on a context SemEngine owns, so
neither the boot context nor the listener's own cancel reaches them (#457). The listener's doc comment still
promises they do. A failed start rollback also waits on a callback its cancel cannot reach.

## What changes

- `internal/agentic/agentrun`: each milestone callback's context also ends when the listener's run context ends
  (one unexported function); the Start doc comment is checked against it.
- One unit test drives the real callback with a handler blocked on its ctx and shows that cancelling the run context
  ends it and the delivery settles as a delayed retry; mutation-checked.

## Non-goals

- A SemEngine API change or re-pin; controlled Stop ordering; editing PR #456's failed-rollback test.

## Impact

- `internal/agentic/agentrun/` only. No config, stored state, schema or UI change.

Closes #457.
