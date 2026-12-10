# Adopt ATeam v0.6.1 for `/prepare` and `/coordinate` ahead of the SemEngine port

Approved-by: Coby Leuschke (2026-12-10) sha256:789733271ef8

Track: design. This change edits gate files (`.github/workflows/ci.yml`, `.github/workflows/merge-check.yml`) and agent
instruction files (`CLAUDE.md`, `.agents/protocol.md`, `.agents/rules-index.md`, contracts, skills). It changes no
spec Requirement (`skip_specs: true`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Shorten the Claude instruction file to its title and its one import line, because the new version rejects any other text there; nothing it said is lost.
- Add the new clean-up skill exactly as it ships, and keep the rule that an agent removes its own worktree after its merge.
- When a review reaches its round limit and an outside design read is chosen, let that read commit its one design note in the developer's worktree, as the tool expects, instead of keeping the design agent strictly read-only there.
- Keep judges running at high effort, rather than the tool's new medium default, so a judge can still rule on work a developer did at high effort.
- Let a judge keep placing an unplaced issue by its evidence, because this repository has no holding milestone of the kind the new judge text expects.
- Leave judges unable to approve proposals that touch gate files; those stay yours.
- Keep the current ranking of which models may review which; the newest Codex model stays unoffered until a separate change ranks it.

## Why

`main` pins ATeam `v0.4.14` (`.agents/ateam.json:3`, `Taskfile.yml:10`). The SemEngine port (epic #412, milestones
`semengine-port 2`..`5`) is to be prepared by `/prepare` and run by `/coordinate`, and `v0.4.15`..`v0.6.1` rework both:
host capacity limits, owner-message layout, round-limit design reads, judge write detection, and `prepare` readiness
checks. Milestone `semengine-port 2` waits on `After: harness: ateam v0.6.1`; only `v0.6.1`'s queue-check accepts a
closed `After:` milestone (ateam#740). Under `v0.6.1`, the stale queue-check Q3 findings on #260 and #261 are gone
(measured: only Q4 "unplaced" findings remain, 29 issues, which `/prepare` owns).

## What changes

- Bump the pin to `v0.6.1` everywhere it is written.
- Run the pinned `ateam init` without `--force`: it adds only the `cleanup` skill and its Claude and Gemini adapters.
- Replace four contracts and six skills that are byte-identical to the `v0.4.14` templates with the `v0.6.1` templates;
  hand-merge the architect contract's base text; drop the T3 Code card the new skills no longer read.
- Trim `CLAUDE.md` to the one-import shape `ateam doctor --check` now requires.
- Port the protocol text the new contracts point at (*Text read during work*, round-limit reads, the approval digest
  covering spec deltas, Playwright citations) into `.agents/protocol.md`, `.agents/rules-index.md`, `.agents/README.md`
  and the Ponytail skill. `AGENTS.md` needs no edit and stays at 23,976 bytes.

## Non-goals

- `ateam init --force` in this repository; `ateam statusline install` (per-user opt-in, v0.6.0).
- Running `/prepare` over the 29 unplaced issues, or any SemEngine port, runtime, pack, `configs/` or `ui/` change.
- Re-ranking `model_tiers` or setting `judge_gate_proposals` in `.agents/review-policy.json` (no edit to that file).
- Making the `/work` review overlay read `Verdict:` case-sensitively like the `v0.4.17` gate (filed as a follow-up).
- Renaming `task` aliases in SemTeams-owned text to the `ateam` commands the new templates name.

## Impact

- Every agent session reads the new contract and skill text; review, merge and spec gates run the `v0.6.1` binary.
- Editing an existing Playwright spec under `ui/e2e/` now requires a spec citation in that file (`task test:spec`).
- Installing the pin updates the main checkout's shared `.tools/bin/ateam`, so every worktree runs `v0.6.1` from then.

Closes #445; addresses #412.
