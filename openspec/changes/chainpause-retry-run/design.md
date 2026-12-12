# Design: an operator retry continues in a run that can complete (#465)

## Context

- Retry publishes a `TaskMessage` with no `RunID`, `ParentLoopID` or lineage
  (`cmd/semteams/chainpause/decision_handler.go:230-248`). The handler resolves the run only from
  `agent.run.entity-id` and rejects a loop that lacks it (`:158-165`). Lineage-only autoresearch roles therefore cannot
  be retried at all.
- Research: `research/01` mints the run keyed by the coordinator loop (`run_scope: new`;
  `internal/agentic/rulefamily/publish_agent.go:300-301`, origin = that coordinator). `research/02` fans gathers out
  with plan lineage, `03a` records each completed subtopic on `agent.lineage.plan-loop-entity-id`, and `03b` synthesizes
  from that plan. So a gather retried on its own cannot join a plan in the new run. A failure stamps
  `agent.run.outcome=failed` (`research/09`) and `agent-run/04` moves the run to `failed`.
- Autoresearch: `autoresearch/01` mints the run from the coordinator and spawns the baseline. Propose, synthesize and
  reviewer descend from the run entity (`05`) and carry `agent.lineage.run-loop-entity-id`, not `RunID` (`13`). `08`
  stamps approval on that run. `14` forwards approval to the origin only when the origin is the loop the run is keyed by,
  and `15` answers only from a coordinator whose decision was `autoresearch`.
- `failed` is terminal (`internal/agentic/agentrun/agentrun.go:58-65`). SemEngine refuses transitions out of a terminal
  phase (`pkg/lifecycle/manager.go:572-575`, `:793-796` at `v0.1.0-alpha.16`).
- `agentrun.Mint` (`agentrun.go:299`) is idempotent for the same key and origin and does not check phase.
  `agent.run.parent-entity-id` (`agentrun.go:86`) links runs. `agent-run/02` moves `dispatched→executing` on
  `agent.run.handoff`. A task carrying `LoopID` creates a loop with that ID (`internal/agentic/loop/handlers.go:931-951`).
  Lineage travels in `Metadata[agent.related_loops]` (`publish_agent.go:476-497`). The baseline and measurement tools
  write run state only to the run named by `related_loops["autoresearch-run"]`
  (`cmd/semteams/tools/emitautoresearchbaseline/executor.go:126-133,158-168`;
  `emitautoresearchmeasurement/executor.go:277-286`), not to `RunID`.
- Delivery resolves the route from `RunID`, then walks `ParentLoopID` (`internal/agentic/dispatch/terminal_settlement.go:463-551`).
- No UI posts `chain-pause/decide`.

## Goals / Non-Goals

Goals: each live retry path ends in a run that reaches `completed`, with its answer on the original channel. A failed
setup or a repeated decision publishes nothing into a started or finished run. Non-goals: as in `proposal.md`.

## Decisions

### D1. Where the retry starts and which run it belongs to

- **A. A new linked run, started at the pack's first step (recommended).** The handler reads the failed loop's
  `agent.loop.role` to pick the pack, and fails closed on any other role. It resolves the failed run from
  `agent.run.entity-id`, or else from `agent.lineage.run-loop-entity-id`. It reads that run's
  `agent.run.origin-entity-id` and requires a coordinator loop whose decision matches the pack. The retry loop ID is
  a UUIDv5 of the failed loop ID. The handler mints the run keyed by that ID with origin = the original coordinator,
  writes `agent.run.parent-entity-id` = the failed run, and publishes the first step with `LoopID` = `RunID` = the
  retry loop ID R and `ParentLoopID` = the original coordinator C. Research starts at `researcher-research-plan`, which
  reads C's decision. Autoresearch starts at `autoresearch-baseline`. C stays its origin, parent loop and the prompt's
  `read_loop_result` target. R is its `LoopID`, `RunID`, `autoresearch-run` lineage and `run_loop_id` property, so the
  baseline tool writes cap and baseline to R's run and `02`/`05` seed and dispatch there. Each first step matches its
  pack's `01` rule in role, model, iteration ceiling, tools, decide allowlist and prompt meaning, and a contract test
  checks those fields and, separately, which of C or R each resolved ID takes. Fan-out, join and the iteration driver then run on
  the new run unchanged. Cost: autoresearch spends its budget again, and a failed late step redoes the whole arc.
- **B. Resume at the failed role.** For a gather, synthesis or autoresearch step this needs plan or iteration state
  copied into the new run, which is the judge's counterexample.
- **C. Re-use the failed run (issue direction), or park instead of failing.** Re-use cannot complete a terminal run.
  Parking changes both packs' failure semantics and breaks the run-failed journeys.

Adopter seam: pack authors adding a live pack must add its first-step entry, or the retry is refused for its roles.
A run that has `agent.run.parent-entity-id` is an operator retry of the parent. If nothing is done, retries stay
detached and their runs never complete.

### D2. Answer on the original channel

- **A. Reuse existing paths (recommended).** Research: `research/07`'s wake-up coordinator inherits the retry `RunID`,
  and the route walk reaches the original coordinator through `ParentLoopID`. Autoresearch: a new rule `14b` fires on a
  `completed` run with one `autoresearch.reply.approved` and one `agent.run.parent-entity-id`. It copies the approval to
  `agent.run.origin-entity-id` (the original coordinator), and `15` publishes the answer as it does today. `14`'s
  equality guard keeps it off retry runs.
- **B. Copy route fields onto the task, or retarget `14`.** Copying adds a second source of truth. Retargeting `14`
  weakens its foreign-origin guard.

### D3. Failed setup and repeated decisions

- **A. Deterministic key with a phase guard (recommended).** An invalid role, an unresolvable run or origin, or a
  `Mint` or parent-link error returns an error and publishes nothing. On a repeat, `Mint` returns the same run, and the
  handler refuses (HTTP 409) unless the phase is `dispatched`. In `dispatched` it publishes only if the retry loop's
  entity is absent, and otherwise only re-stamps the handoff. The handoff is stamped only after publish succeeds.
- **B. A random key per decision.** This avoids terminal runs, but every repeated POST spawns another run.

### D4. Proof per path

Delivery, for planner, gather and autoresearch, in mock-LLM E2E probes: extend
`ui/e2e/agentic/qualify-run-failed-retry.spec.ts` (planner) and add gather and autoresearch probes. Each asserts the
parent link, that the retry run reaches `completed`, that the original run stays `failed`, and that a
`user.response.*` with the coordinator's answer reaches the original channel. Each reuses the `/message-logger`
assertion of `research-fanout.spec.ts` and tells the answer apart from the earlier failure message. Autoresearch
state, in a rule-rig integration test, for a failed baseline and for a lineage-only (propose) failure: cap and baseline
land on R, `02` and `05` seed and dispatch on R, and descendants carry R and its run entity ID. A mutant swapping R
back to C fails it. Unit tests cover failed setup and the repeat matrix (terminal/executing → 409; dispatched without
loop → publish; with loop → handoff only).

## Risks / Trade-offs

- Two runs for one request; the UI does not render the link yet.
- A repeat POST inside the graph-write window after a successful publish may republish. `CreateLoopWithID` then
  attaches to the live loop or refuses it (`handlers.go:933-941`), so no second loop is created.
- The first-step mirror duplicates `01` fields in Go; the contract test is the guard.
- A `needs_clarification` inside a retried autoresearch run is not forwarded to C: `16`'s origin guard excludes retry
  runs. The descendant's own loop result stays readable. This is outside #465 and is filed as an issue at task 3.1.

## Migration Plan

No stored-state change. The new behaviour applies to retries issued after deploy.

## Open Questions

1. D1-A for every live pack (recommended), or the owner scopes the release to planner-only? Owner ruling.
