# Design: adopt ATeam v0.6.1 (#445)

## Context

Pinned today: `v0.4.14` at `.agents/ateam.json:3`, `Taskfile.yml:10`, `scripts/doctor.sh:62,73`,
`.github/workflows/ci.yml:40,135`, `.github/workflows/merge-check.yml:57,104`, `.agents/rules-index.md:48,49,63`, and
the base-text cite `.agents/contracts/architect.md:11`. `test/contract/workflow_gate_test.go:105-127` reads the pin from
`.agents/ateam.json`; the specs name no literal version (D5 of `adopt-ateam-v0414`). Historical cites stay
(`.agents/protocol.md:182`, `.agents/rules-index.md:65`). Inventory (architect run, claude `claude-opus-5-5`, effort as
launched, 2026-12-10, at `508a2158`): release notes `v0.4.15`..`v0.6.1`; the `v0.6.1` binary in a scratch `GOBIN`; fresh
`v0.4.14` and `v0.6.1` `ateam init` into two empty repos, diffed (23 files, +121/-79), each compared with this tree;
`git archive origin/main` copies with `init`, `init --force`, `doctor --check`, `state sync/queue-check/next`,
`test-spec`, `review compare` and `review request --dry-run`.

Measured:
- `init` (no `--force`) writes 3 files: `.agents/skills/cleanup/SKILL.md`, `.claude/skills/cleanup/SKILL.md`,
  `.gemini/commands/cleanup.toml`.
- Byte-identical to the `v0.4.14` templates here, changed upstream, so they take the `v0.6.1` text verbatim:
  `.agents/contracts/{coordinator,developer,judge,reviewer}.md`, `.agents/skills/{coordinate,design,handoff,pickup,
  prepare,review-pr}/SKILL.md`. `.agents/skills/handoff/t3-card.html` is identical too and `v0.6.1` no longer ships it.
- Hand-merged (SemTeams text): `architect.md` (base `:3-7` plus a new `## Round-limit read` section),
  `skills/ponytail/SKILL.md` (one capability sentence), `.agents/protocol.md` (a new `### Text read during work`, which
  the new developer, reviewer, coordinator and judge contracts point at), `.agents/README.md`, `.agents/rules-index.md`.
- `doctor --check` with only the pin bumped fails on `CLAUDE.md` (3 lines plus prose `:5`), all five contracts, and the
  missing `cleanup` skill. In a copy with the four contracts and six skills replaced, `architect.md` merged, `CLAUDE.md`
  cut to `# SemTeams` + `@AGENTS.md`, it passes; `TestAgentSetupParity`, `TestSharedWorkProtocolParity`,
  `TestValidateTaskAndDocsContract` and `TestCIWorkflowGate` pass, and `TestMergeCheckWorkflow` fails only on the
  unbumped `merge-check.yml` pin, as it should. Warnings: 4 rank drifts, 8 missing reference models, relative
  `scripts/ateam` paths (deliberate, #413), shared forge token, Codex hook trust.
- `AGENTS.md` is 23,976 bytes; this change does not edit it.

## Behaviour changes, classified

| Release | Change | Here | File and fix |
| --- | --- | --- | --- |
| 0.4.15 | `ateam bench` removed | not applicable | no caller; `.gitignore:95` `benchmarks/runs/` may stay (release note) |
| 0.4.15 | Approval digest covers `specs/*/spec.md` | compatible | no in-flight change; wording at `protocol.md:65-66` |
| 0.4.15 | `Order:` refuses a trailing issue reference | compatible | open milestones 5, 6, 7, 9, 10 carry only `#a -> #b` lists |
| 0.4.15 | Webhook, board and web limits | not applicable | no `ateam serve` in `Taskfile.yml`, `scripts/`, workflows |
| 0.4.16 | Templates name `ateam` commands, not `task` aliases | wording | verbatim contracts/skills take them; SemTeams text keeps `task` (non-goal) |
| 0.4.16 | Stricter `doctor --check`: `CLAUDE.md`, coordinator/judge contracts | breaks | D1; verbatim contract copies |
| 0.4.16 | New `cleanup` skill | new files | D2 |
| 0.4.16 | `init --force` backs up every file; `prune` keeps unproven sessions | not applicable / compatible | no `--force`; prune stricter only |
| 0.4.17 | Plain `doctor` no longer fails | compatible | `Taskfile.yml:66` already passes `--check` |
| 0.4.17 | Only a capitalised `Verdict:` counts | compatible for the gate | `/work` parser reads it case-insensitively (`ui/src/lib/server/work/githubSource.ts:817`): follow-up issue |
| 0.4.17 | `init` refuses a positional path; root from git | compatible | no script runs `init`; one `AGENTS.md` at the root |
| 0.4.17 | `Approved-by:` digest without a name fails | compatible | `v0.6.1` `state spec-check` passes on the archive copy |
| 0.4.18 | T3 Code removed | cleanup | delete `skills/handoff/t3-card.html`; new handoff/pickup drop its step |
| 0.4.18 | Developer runs default to the coordinator's provider | compatible | `cross_provider` then picks a reviewer of another agent |
| 0.4.18 | `judge_gate_proposals` setting | none | D6: left unset |
| 0.4.18 | Judge places new non-bug issues in `Under consideration` | conflicts | no such milestone here: D5 |
| 0.4.18-0.6.1 | Coordinator and judge default effort `high` -> `mid` (contract base text) | conflicts | `README.md:25`, `AGENTS.md:178`: D4 |
| 0.4.18-0.6.1 | Round-limit outside design read by an architect that commits `design.md` | conflicts | `architect.md:17-21` "fully read-only": D3 |
| 0.5.0 | `required_checks` refused | not applicable | `.agents/review-policy.json` has neither key |
| 0.5.0 | TypeScript found per test file | compatible | CI runs `npm ci` in `ui/` (`ci.yml:126-128`); no `node_modules`: both versions exit 2 |
| 0.5.0 | Playwright and `.extend` fixtures need citations | compatible under `--base` | unscoped finds 41 more (all `ui/e2e/`), `--base` passes; wording `protocol.md:164`, `rules-index.md:49`, `Taskfile.yml:131` |
| 0.6.0 | `statusline install` opt-in; `spec:queue` RED fix | not applicable / compatible | non-goal |
| 0.6.1 | `notify --host`, `gate --required-checks` | compatible | `{notify}` expands to `scripts/ateam review notify --host enjoy` (dry run); `merge-check.yml:111` env still read; both sides share `.tools/bin` (`scripts/ateam:17-19`) |
| 0.6.1 | `gpt-6.2-astra` ranked first among codex | compatible | our policy lists it nowhere: not offered (dry run), `compare` reports it unranked; D7 |
| 0.6.1 | Q7 accepts a closed `After:` milestone | needed | milestone 5 `After: harness: ateam v0.6.1` |

## Goals / Non-Goals

Goals: the pinned `v0.6.1` passes `ateam:doctor`, `spec:check`, `test:spec`, `validate`; `state sync/queue-check/next`
run; every "breaks" or "conflicts" row is settled. Non-goals: as `proposal.md`. Refresh method, gate-file list, archive
order and notify command stay as `adopt-ateam-v0414` D1-D4 decided.

## Decisions

### D1. `CLAUDE.md` shape — recommended: A
A. Keep `# SemTeams` and `@AGENTS.md`; drop the prose `:5` (it restates `AGENTS.md:3`). B. Only `@AGENTS.md`.
C. Move the sentence into `AGENTS.md`: 118 bytes against 24 spare, so foreclosed. Seam: `validate_task_contract_test.go:697`
checks only for `@AGENTS.md`.

### D2. `cleanup` skill — recommended: A
A. Add the three `init` files as shipped. It removes only through `ateam state prune` on the owner's one yes; the rule that
the claiming agent removes its own worktree after merge (`AGENTS.md` § 5) stays. B. Also rewrite protocol § 2 step 5
to route every removal through it: larger, not needed for the port. Skipping it fails `doctor --check`.

### D3. Round-limit design read — recommended: A
A. Take the upstream exception: an architect started by the coordinator for a round-limit read commits only
`design.md` in the developer's worktree; the subagent adapters stay read-only (they are not what `/coordinate`
launches: `v0.6.1` `coordinate` skill `:34` starts a host session). Edit the `architect.md:17-21` bullet and
`README.md:18`. B. Keep fully read-only: the architect returns the section as text, and the coordinator must relay it
to the developer run, a step the shipped skill does not describe, so `/coordinate` stalls at the round limit.

### D4. Judge effort — recommended: A
A. Keep the judge at `frontier`/`high` (`AGENTS.md:178`, `rules-index.md:79` unchanged); protocol § 4 *Hold-my-beer*
tells the coordinator to start judges at `high`, overriding the skill's `mid` (`coordinate` `:48`); the coordinator
itself takes `mid`; `README.md:25` says both. B. Follow upstream `mid`: edit both rows. Measured: `compare` fails a
`codex:gpt-6-astra:medium` judge over a `claude:opus:high` developer, and SemTeams escalates developers to `high` after
a failed review round (`README.md:48-50`), so those rulings fall back to the owner.

### D5. Unplaced-issue placement — recommended: A
A. Protocol § 4 states the judge contract's `Under consideration` sentence (`judge.md:7` in `v0.6.1`) does not apply
here: no such milestone exists; the `:238` row (judge places by evidence) stands. B. Owner creates the milestone; judges
park every unplaced non-bug issue there (29 today), each needing an owner move out. C. Judges leave them unplaced.

### D6. `judge_gate_proposals` — recommended: A
A. Leave it unset: gate-file proposals stay the owner's (`protocol.md:86`, `:241`). B. Set it with `hold_my_beer`: a
judge may approve such proposals; the head `gate-change-approved` stays the owner's. Edits a gate file.

### D7. Model ranks — recommended: A
A. Keep `.agents/review-policy.json` unchanged, as `adopt-ateam-v0414` D6 did. B. Add only `codex:gpt-6.2-astra` to
frontier (one line, a gate file). C. Adopt upstream ranks (demotes `gpt-6-sol`, `gemini-4-argon`).

## Risks / Trade-offs

- This PR edits gate files and instruction files: cross-agent review plus the owner's `gate-change-approved: <head sha>`.
- `task tools:ateam` replaces the shared `.tools/bin/ateam`; an in-flight worktree still on `v0.4.14` text sees a
  doctor pin violation until it merges `main`. No other PR is open but #351 (docs only).
- The `v0.6.1` contracts are written for ateam's own repository in places (`judge.md` bug definition); D5 and § 4 carry
  the overrides, and ateam has no adopter seam for them.

## Migration Plan and Open Questions

Merge before any `semengine-port 2` work; then `/prepare`. Rollback: revert the squash and reinstall `v0.4.14`.
Approving accepts each recommended D1-D7.
