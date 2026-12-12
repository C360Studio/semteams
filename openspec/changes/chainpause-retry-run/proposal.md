# An operator retry of a paused failed loop continues in a run that can complete (#465)

Approved-by:

Track: design. This change adds a `runtime-composition` Requirement and changes run lifecycle behaviour (a silent
failure class). Its tasks change no gate file (`.agents/review-policy.json`, `.agents/hosts/`,
`scripts/merge-check.sh`, `.github/workflows/`) and no agent instruction file. Revised to judge rulings No 1 and No 2 of 3
on PR #469.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- A retry starts a new run, linked to the failed one, at the first step of the failed pack: planning for research,
  the baseline for autoresearch. A failed gather, synthesis or review is redone from planning, and a failed autoresearch
  step is redone from the baseline, which spends the iteration budget again. The failed run stays `failed`, so the
  user still sees the original failure and the ops observer still diagnoses it (D1).
- The answer from a successful retry reaches the person who asked, on the original channel. For autoresearch, one new
  rule forwards the retried run's approval to the original coordinator, which already sends the answer today (D2).
- A retry that cannot set up its run or link it to the failed run spawns nothing. A repeated decision for the same
  failed loop never spawns work into a run that has already started or finished; it is refused (D3).
- Each retry path (planner, gather, autoresearch) gets a browser-suite probe that sees the answer reach the user on the
  original channel, separate from the earlier failure message. A rule test checks that a retried autoresearch run keeps
  its experiment state on the new run. Unit tests cover failed setup and repeated decisions (D4).

## Why

`POST /teams-loop/chain-pause/decide {verb:"retry"}` publishes the retry task with no run anchor
(`cmd/semteams/chainpause/decision_handler.go:230-243`), so the retried loops lose `agent.run.entity-id`. The chain
then finishes, but the run stays `failed` and no answer reaches the user (#465, seen in
`ui/e2e/agentic/qualify-run-failed-retry.spec.ts`). The failed run is terminal and cannot complete. The owner placed
#465 before v0.4.0 "so a retried run no longer stays failed in the first SemEngine-backed release".

## What changes

- `chainpause.DecisionHandler.retry` resolves the failed run and its origin coordinator, mints a retry run, links
  it, publishes the pack's first step into it, and then stamps the handoff. `main.go` passes the lifecycle manager.
- New rule `configs/rules/autoresearch/14b-retry-completed-result-to-origin.json`.
- Unit tests, rule-rig integration tests, and the extended Playwright probe.

## Non-goals

- Re-opening a terminal run, or changing the `agent-run` phase graph or the packs' failure rules.
- A user message for a retry that fails again: the per-loop failure response still reaches the user.
- A UI for chain-pause decisions; `kill`/`defer`; builder workspace reset (ADR-037 §D7).

Closes #465.
