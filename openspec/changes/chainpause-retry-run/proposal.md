# An operator retry of a paused failed loop continues in a run that can complete (#465)

Approved-by:

Track: design. This change adds a `runtime-composition` Requirement and changes run lifecycle behaviour (a silent
failure class). Its tasks change no gate file (`.agents/review-policy.json`, `.agents/hosts/`,
`scripts/merge-check.sh`, `.github/workflows/`) and no agent instruction file.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- When an operator retries a paused failed loop, the retried work starts a new run linked to the failed one, and that
  new run can reach `completed`. The failed run stays `failed`, so the user still sees the original failure, the ops
  observer still diagnoses it, and the run-failed journeys stay as they are. The issue's direction (re-use the failed
  run's anchor) is not enough on its own: the failed run is already terminal and cannot complete (D1).
- The answer from the retried chain goes back to the person who asked, on the same channel as the original request (D2).
- A retry that cannot set up the new run is refused with an error before any loop is spawned. Today it silently spawns
  a detached loop (D3).
- The existing retry probe is extended. It fails unless the new run reaches `completed`, carries a link to the failed
  run, and the answer is delivered (D4).

## Why

`POST /teams-loop/chain-pause/decide {verb:"retry"}` publishes the retry task with no run anchor
(`cmd/semteams/chainpause/decision_handler.go:230-243`), so the retried planner and every loop after it lose
`agent.run.entity-id`. The chain then finishes, but the run stays `failed` and no answer reaches the user (#465,
observed in `ui/e2e/agentic/qualify-run-failed-retry.spec.ts` on PR #462). The owner placed #465 before the v0.4.0 tag
"so a retried run no longer stays failed in the first SemEngine-backed release".

## What changes

- `chainpause.DecisionHandler.retry` mints a run for the retry, links it to the failed run, sets the retry task's
  `RunID` to it, and stamps the handoff marker after the task is published.
- `cmd/semteams/main.go` passes the lifecycle manager to the decision handler.
- Unit tests in `cmd/semteams/chainpause`, a rule-rig integration test, and the extended Playwright probe.

## Non-goals

- Re-opening a terminal run, or changing the `agent-run` phase graph or the live packs' failure rules.
- A UI affordance for chain-pause decisions; `kill` and `defer` behaviour; builder workspace reset (ADR-037 §D7).

Closes #465.
