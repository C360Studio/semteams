# Design: adopt ATeam v0.6.5 (#459)

## Context

Pinned today: `v0.6.1` at `.agents/ateam.json:3`, `Taskfile.yml:10`, `scripts/doctor.sh:62,73`,
`.github/workflows/ci.yml:40,135`, `.github/workflows/merge-check.yml:57,104`, `.agents/rules-index.md:48,49,63`, the
base-text cite `.agents/contracts/architect.md:15` and the defaults cite `.agents/README.md:27`.
`test/contract/workflow_gate_test.go:103-122` reads the pin from `.agents/ateam.json`; historical cites stay
(`.agents/protocol.md:183`, `.agents/rules-index.md:65`).

Inventory (claude `claude-opus-5-5`, 2026-12-12, at `e8d65dd0`): release notes `v0.6.2`..`v0.6.5`; `v0.6.1` and
`v0.6.5` binaries in scratch `GOBIN`s; fresh `ateam init --dir` of each into two empty repos, diffed, and every
`v0.6.5` template file compared with this tree. Measured:

- 11 template files differ between `v0.6.1` and `v0.6.5`. Nine are byte-identical here to `v0.6.1` and take `v0.6.5`
  verbatim: `.agents/contracts/{coordinator,judge}.md`, `.agents/skills/{cleanup,coordinate,design,handoff,pickup,
  prepare,review-pr}/SKILL.md`. Two carry SemTeams text: `.agents/skills/ponytail/SKILL.md` and
  `.agents/skills/preflight/SKILL.md`. No other template changed (adapters, `protocol.md`, hooks, MCP configs).
- `v0.6.5 doctor --check` on this tree: three new violations: the pin, and "missing or drifted review instructions" for
  `coordinator.md` and `judge.md`. Every other line is a warning shared with `v0.6.1`.
- `state next`: `semengine-port 3`, next `#453`, the same unplaced list, under both binaries. `state queue-check`:
  byte-identical output (34 lines: 2 Q1, 31 Q4, 1 Q6) under both. So `v0.6.3`'s `Order:` refusal (ateam#789),
  cross-repository `Depends on:` (ateam#784) and hyphenated-milestone Q3 fix (ateam#779) change nothing here today.

## Behaviour changes, classified

- `v0.6.2` board regroup (ateam#767): UI only, API unchanged. No action.
- `v0.6.3` judge feature freeze moved out of the shipped contract (ateam#782): `judge.md` loses its `Under
  consideration` placement sentence. Acts on `.agents/protocol.md:235-237` (D1).
- `v0.6.3` state fixes (#778, #779, #784, #789): measured no-ops above. No action.
- `v0.6.4` skill rewording (ateam#781): verbatim for the seven skills above; Ponytail and preflight per D3.
- `v0.6.5` third rejection (ateam#783): coordinator starts that judge on a model different from both runs' models (a
  different provider when offered; not the implementer's while `cross_provider`), else stops for the owner; one judged
  continuation per pull request, a fourth rejection stops for the owner; the judge first asks whether a mechanism
  argued across rounds needs to exist, and an outside-read ruling carries `review-rounds-continue: 3`. Acts on
  `.agents/protocol.md:216-220,243` (D2).
- `v0.6.5` model routing panel (ateam#786): UI only. No action.

## Goals / Non-Goals

Goals: the pin and gates on `v0.6.5`; template files current; protocol § 4 truthful against the new contracts.
Non-goals: see `proposal.md`; `.agents/review-policy.json` changes only `model_tiers` (D5), so D4 and D6 of
`adopt-ateam-v061` stand; D5 supersedes D7 of `adopt-ateam-v061`.

## Decisions

### D1. `Under consideration` exception — recommended: A

A: delete the sentence at `.agents/protocol.md:235-237` ("`judge.md`'s `Under consideration` sentence does not apply
here … (D5)"); the shipped `judge.md` no longer says it, and its milestone-scope text already places by evidence.
B: keep it as a dead pointer. A, because the rule it overrides no longer exists.

### D2. Third and fourth rejection — recommended: A

A: amend the third-`REQUEST CHANGES` bullet (`:216-220`) and table row (`:243`) to the `v0.6.5` text above, and add
the row "A fourth or later `Verdict: REQUEST CHANGES` on one pull request | **owner**". B: override `v0.6.5` and let
a judge continue past a fourth. A, because the cap is the shipped coordinator rule and B would need a policy field
ateam does not offer.

### D3. Ponytail and preflight — recommended: A

A: Ponytail step 6 takes the `v0.6.5` sentences (split into three, the property-test clause made conditional),
keeping `task mutate:check` for `ateam mutate`. Preflight keeps SemTeams's text: `v0.6.4` only rewords the base
paragraph that SemTeams's § 1 table and gate list already replace, adding no step. B: re-merge preflight from the new
base. A, because B changes words, not behaviour.

### D4. Judge effort and gate proposals — recommended: A

A: unchanged: judges start at `high` (D4 of `adopt-ateam-v061`), `judge_gate_proposals` unset. `v0.6.5`'s
model-different-from-both rule constrains the model, not the effort, so it composes with D4.

### D5. Model ranks and Codex roles — owner ruling of 2026-12-12

`v0.6.5 doctor` warned that `model_tiers` disagrees with `internal/bootstrap/reference-tiers.json` (codex `gpt-6-sol`,
`gpt-6.1-sol` and `gemini-4-argon` frontier here, workhorse there; `gemini-3.8-flash` workhorse here, light there; 8
entries missing). Take the reference ranks, keep local aliases it does not list (`gemini:pro`, `flash`, `flash_lite`,
older Opus/Sonnet ids), and add `codex:gpt-6.3-astra` (frontier) and `codex:gpt-6.2-sol` (workhorse), both newer than
the table and listed in the local Codex model cache. Codex architect and reviewers move to `gpt-6.3-astra`; Codex
developers and technical writer to `gpt-6.2-sol`, so Codex developers run one tier lower (owner chose this over moving
them to astra). The model-tier rule (`AGENTS.md`, `.agents/rules-index.md`, `.agents/README.md`) and
`TestAgentSetupParity`'s role table say so. A Claude `opus` implementer's Codex reviewer stays frontier.

## Risks / Trade-offs

- Installing the pin moves the shared `.tools/bin/ateam` for every worktree on this host, including the open
  `claude/delta-study-docs` (#351). Its templates match `v0.6.1`, so its `ateam:doctor` fails until it merges `main`.
- A fourth rejection now costs an owner prompt under `/coordinate` (bounded by D2's cap).

## Migration Plan and Open Questions

One PR, tasks in `tasks.md`. Gate-file approval (`gate-change-approved`) at the final head after the archive commit.
No open questions beyond D1–D5.
