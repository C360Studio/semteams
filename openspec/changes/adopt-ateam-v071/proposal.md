# Adopt ATeam v0.7.1

Approved-by: Coby Leuschke (2026-12-29) sha256:3d3df86d6c53

Track: design. This change edits gate files (`.github/workflows/ci.yml`, `.github/workflows/merge-check.yml`,
`.agents/review-policy.json`) and agent instruction files (contracts, skills, `.agents/protocol.md`,
`.agents/rules-index.md`, `.agents/README.md`). It changes no spec Requirement (`skip_specs: true`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Let a judge answer "yes, with these edits" when only wording is left to fix. The developer applies the quoted edits
  and the same judge checks them, instead of a full extra round. Judges still cannot approve gate-file proposals.
- Let the coordinator hold a new run when the subscription limit it would spend is used up, and tell you when it resets.
- Rank the six newer models the merge check does not know yet, including the Claude model sessions run on today, and
  drop one Gemini model Google has retired. No role moves to a different model.
- Count Codex's `ultra` effort as high effort, as ateam now does. Reviewers are still offered at `high`.

## Why

`main` pins ATeam `v0.6.5` (`.agents/ateam.json:3`); `v0.7.1` is the latest release (2026-12-26). The review policy does
not rank `claude-opus-5-6`, so a record under that name is unranked at the merge gate.

## What changes

- Bump the pin to `v0.7.1` everywhere it is written.
- Replace the five files byte-identical to the `v0.6.5` templates with the `v0.7.1` templates: contracts `coordinator`,
  `developer`, `judge`; skills `coordinate`, `review-pr`.
- Name "yes, with these edits" in `.agents/protocol.md` § 4 (D1).
- Update `model_tiers` and the codex `high` effort band (D2), and the retired model in two format examples.

## Non-goals

- A Claude desktop host manifest: it starts in ateam and is adopted here separately.
- `ateam init --force`; `judge_gate_proposals`; any other `.agents/review-policy.json` key; role model changes.
- Runtime, pack, `configs/` or `ui/` changes.

## Impact

- `v0.7.0` removes the board and `ateam serve`; nothing tracked here uses them outside archived changes.
- Installing the pin updates the main checkout's shared `.tools/bin/ateam`, so every worktree on this host runs `v0.7.1`
  from then, and an older branch fails `task ateam:doctor` on the pin until it merges `main`.

Closes #483.
