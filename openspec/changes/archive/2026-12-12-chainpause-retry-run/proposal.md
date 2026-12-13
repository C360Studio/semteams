# An operator retry of a paused failed loop continues in a run that can complete (#465)

Approved-by: Coby Leuschke (2026-12-12) sha256:b59d06e27352

Track: design. This change adds a `runtime-composition` Requirement, modifies a `framework-adoption` Requirement and
changes run lifecycle behaviour (a silent failure class). Its tasks change no gate file (`.agents/review-policy.json`, `.agents/hosts/`,
`scripts/merge-check.sh`, `.github/workflows/`) and no agent instruction file. Revised to the outside design read
(`design.md` § Round-limit read) after judge rulings No 1–3 on PR #469.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- A retry starts a new run, linked to the failed one, at the first step of the failed pack: planning for research,
  the baseline for autoresearch. A failed gather, synthesis or review is redone from planning, and a failed autoresearch
  step is redone from the baseline, which spends the iteration budget again. The failed run stays `failed`, so the
  user still sees the original failure and the ops observer still diagnoses it (D1).
- The retry run is its own starting point, linked back to the failed run, so the existing reply rules work on it
  unchanged. An autoresearch retry sends its final answer, any mid-run clarifying question, and any second failure
  report through the retry run's own entry step to the original channel. Research needs no rule change (D2).
- A retry of something that cannot be retried, or that cannot set up and link its run, spawns nothing. A repeated
  decision for the same failed loop never spawns work into a run that has already started or finished (D3).
- Each retry path (planner, gather, autoresearch) gets a browser-suite probe that sees the answer reach the user on the
  original channel, separate from the earlier failure message. A rule test checks that a retried autoresearch run keeps
  its experiment state on the new run, and covers clarification and a second failure. Unit tests cover bad input,
  failed setup and repeated decisions (D4).

## Why

`POST /teams-loop/chain-pause/decide {verb:"retry"}` publishes the retry task with no run anchor
(`cmd/semteams/chainpause/decision_handler.go:230-243`), so the retried loops lose `agent.run.entity-id`. The chain
then finishes, but the run stays `failed` and no answer reaches the user (#465, seen in
`ui/e2e/agentic/qualify-run-failed-retry.spec.ts`). The failed run is terminal and cannot complete. The owner placed
#465 before v0.4.0 "so a retried run no longer stays failed in the first SemEngine-backed release".

## What changes

- `chainpause.DecisionHandler.retry` validates the failed loop, walks to the root coordinator, mints a self-origin
  retry run, links it, publishes the pack's first step into it, and then stamps the handoff. `main.go` passes the
  lifecycle manager.
- New rules `configs/rules/autoresearch/{15b,17b,19b}-retry-origin-*-to-coordinator.json`, wired in both bootstraps.
- A `framework-adoption` MODIFIED delta adding a linked-retry scenario.
- Unit tests, rule-rig integration tests, and the extended Playwright probe.

## Non-goals

- Re-opening a terminal run, or changing the `agent-run` phase graph or the packs' failure rules.
- A UI for chain-pause decisions; `kill`/`defer`; builder workspace reset (ADR-037 §D7).

Closes #465.
