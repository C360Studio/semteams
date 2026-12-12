# Design: an operator retry continues in a run that can complete (#465)

## Context

- Retry builds a `TaskMessage` with no `RunID`, `ParentLoopID` or route fields
  (`cmd/semteams/chainpause/decision_handler.go:230-243`) and publishes it to `agent.task.<role>` (`:245-248`). The
  handler already reads the failed loop's run anchor (`:158-165`).
- A loop gets `agent.loop.run` and `agent.run.entity-id` only from `TaskMessage.RunID`
  (`internal/agentic/loop_execution_entity.go:136-140`). With no `RunID`, `research/07` cannot fill
  `$entity.triple.agent.run.entity-id`, which is the "tokens that did not fill" log in #465.
- A planner failure stamps `agent.run.outcome=failed` on the run (`configs/rules/research/09-loop-failed-run-outcome.json`)
  and `agent-run/04` moves the run `executing→failed`. The same failure also pauses the chain (`research/08`). So the
  run is already `failed` before an operator can retry.
- `failed` has no out-edges (`internal/agentic/agentrun/agentrun.go:58-65`). SemEngine refuses any transition out of a
  terminal phase: `pkg/lifecycle/manager.go:572-575` and `:793-796` at `v0.1.0-alpha.16` return `ErrTerminalPhase`.
  `agent-run/03` (`executing→completed`) also requires `phase==executing`. So a retried chain that re-uses the failed
  run's anchor can deliver a result but can never complete that run.
- Terminal delivery resolves the origin route from the loop's `RunID` first and then walks parents
  (`internal/agentic/dispatch/terminal_settlement.go:463-485`, `:507-551`). Rule-spawned loops carry `ParentLoopID`
  (`internal/agentic/rulefamily/publish_agent.go:243`), so a walk from the failed loop reaches the routed coordinator.
- `agentrun.Mint` (`agentrun.go:299`) creates a run in `dispatched` keyed by a canonical loop token, with a required
  origin entity. `agent.run.parent-entity-id` (`agentrun.go:86`, `:141`) links a run to its parent. `agent-run/02`
  moves `dispatched→executing` once `agent.run.handoff` is set on the run. `main.go:254` already builds the lifecycle
  manager; `main.go:488` builds the decision handler without it.
- No UI posts `chain-pause/decide` (`grep -r chain-pause ui/src` is empty); it is operator API only.

## Goals / Non-Goals

Goals: the retried chain runs inside a run that reaches `completed` on success; its answer is delivered on the original
channel; a retry that cannot be anchored fails before it spawns anything. Non-goals: as in `proposal.md`.

## Decisions

### D1. Which run the retried chain belongs to

- **A. A new run, linked to the failed one (recommended).** Retry mints a run keyed by the failed loop's ID (a
  canonical loop token; origin = the failed loop entity), writes `agent.run.parent-entity-id` = the failed run, sets
  `task.RunID` to the failed loop ID, and stamps `agent.run.handoff` on the new run only after `PublishTask` succeeds,
  so `agent-run/02` moves it to `executing` as it does for a dispatched run. Research rules then complete or fail
  the new run unchanged. Cost: about 40 lines in `chainpause` plus one wiring argument. The failed run keeps its
  terminal phase, its failure answer and its ops diagnosis. `/work` and run lists show two runs for one request,
  linked by the parent predicate. Retrying the same failed loop twice reaches the same run, because `Mint` is idempotent.
- **B. Re-use the failed run's anchor (the issue's direction).** One line (`task.RunID` = the failed run's root).
  Delivery works, but the run stays `failed` and gains a second `agent.run.outcome=success` triple, which
  `agent-run/04` says is an audit divergence. This does not meet the owner's milestone reason.
- **C. A pause parks the run instead of failing it.** Change `research/09` and `autoresearch/12`/`13` so that a pausable
  failure moves the run to `awaiting_approval`, with retry going back to `executing` and kill going to `cancelled`.
  The same run completes. Cost: changes to both live packs and new `agent-run` rules. The run-failed journeys break,
  the ops observer no longer fires on a failed research run until someone kills it, and with no UI a failed request
  would wait on an operator who has no view of it.

Adopter seam: rule authors change nothing. A reader of a run that has `agent.run.parent-entity-id` should read it as
an operator retry of the parent. If nothing is done, every retry stays detached and its run stays `failed`.

### D2. Delivery route

- **A. Rely on the run anchor (recommended).** With `RunID` set to the failed loop, terminal settlement loads that
  loop and walks its `ParentLoopID` to the routed coordinator (`terminal_settlement.go:463-551`). No route fields are
  copied.
- **B. Copy `ChannelType`/`ChannelID`/`UserID` onto the retry task.** This needs a loop-record read that the handler
  does not have today, and it creates a second source of truth for the route.

### D3. Failure handling

- **A. Fail closed before publishing (recommended).** A `Mint` error or a malformed loop token returns an error
  (HTTP 500/400) and publishes nothing. A handoff-stamp error after a successful publish is returned and logged, naming the
  run. That run stays `dispatched`, and a later loop failure still fails it through `agent-run/04b`.
- **B. Publish anyway and log.** This is today's silent detachment.

### D4. Proof

Extend `ui/e2e/agentic/qualify-run-failed-retry.spec.ts`: the failed run stays `failed`; the retried planner carries
`agent.run.entity-id` = `…chain.agent.execution.<failedLoopID>`; that run has `agent.run.parent-entity-id` = the failed
run and reaches `completed`; a `user.response` with the coordinator's answer is delivered. Add unit tests for task
shape, ordering and fail-closed behaviour, and a rule-rig integration test asserting `dispatched→executing` from the
handoff stamp.

## Risks / Trade-offs

- Two runs for one request (D1-A). The parent link makes this auditable, and the UI does not yet render the link.
- Keying the new run by the failed loop ID means a double retry of one loop shares a run while spawning two planners.
  This is today's double-spawn behaviour, now in one run.
- Autoresearch roles below the iteration driver anchor on `agent.lineage.run-loop-entity-id`, not `RunID`
  (`configs/rules/autoresearch/13-loop-failed-run-outcome.json`). A retried propose, synthesize or reviewer loop
  gets the new run but not that lineage, so its run cannot complete through `autoresearch/08`. This change proves
  research only. Task 4.1 files the autoresearch case as an issue, unless the probe shows it completes.

## Migration Plan

No stored-state change. The new behaviour applies to retries issued after deploy.

## Open Questions

1. D1: new linked run (A, recommended), re-used anchor (B), or park-instead-of-fail (C)? Owner ruling.
