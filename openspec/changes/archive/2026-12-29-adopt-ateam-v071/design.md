# Design: adopt ATeam v0.7.1 (#483)

## Context

Pinned today: `v0.6.5` in `.agents/ateam.json`, `Taskfile.yml`, `scripts/doctor.sh`, `.github/workflows/ci.yml`,
`.github/workflows/merge-check.yml`, `.agents/rules-index.md`, `.agents/contracts/architect.md`, `.agents/README.md`.

Measured 2026-12-29 at `6d329c7f`, with both binaries and a fresh `ateam init` of each into an empty repository:

- Seven template files differ between `v0.6.5` and `v0.7.1`. Five are byte-identical here to `v0.6.5` and take `v0.7.1`
  verbatim. The other two, `AGENTS.md` and `.agents/rules-index.md`, change only the hook-latency row, which SemTeams
  does not carry.
- `state next` names #427 and `state queue-check` output is byte-identical under both binaries. `state next` also
  prints milestone progress under `v0.7.1`.

## Behaviour changes, classified

- `v0.6.6`, `v0.7.1` reference tiers (ateam#797, ateam#829): D2.
- `v0.6.7` judge "yes with these edits", and a spec-check before a judge starts (ateam#799): D1.
- `v0.6.7` hook latency no longer fails `doctor --check` (ateam#800): no action.
- `v0.7.0` board and `ateam serve` removed (ateam#807): no tracked use outside archived changes. No action.
- `v0.7.0` `ateam usage` and the coordinator's usage hold (ateam#806, ateam#808): arrives with the `coordinate` skill.
- `v0.7.0` review rounds read from the pull request (ateam#819), and Gitea and prune fixes: binary only. No action.

## Goals / Non-Goals

Goals: the pin and gates on `v0.7.1`, template files current, no unranked current model. Non-goals: see `proposal.md`.

## Decisions

### D1. Judge "yes, with these edits" — recommended: A

A: take the shipped contracts and add one clause to the proposal-approval row of the `hold_my_beer` table in
`.agents/protocol.md` § 4. B: override it and keep yes/no only. A, because the same judge still checks the edit before
it counts, and B would add an override to maintain.

### D2. Model ranks — recommended: A

A: add the six entries `v0.7.1 doctor` reports missing (`claude-opus-5-6` and `claude-fable-5-2` frontier;
`claude-sonnet-5-6` workhorse; `claude-haiku-5-5`, `gpt-6.1-terra` and `gemini-helium` light), remove
`gemini:gemini-4-argon`, and append `ultra` to the codex `high` band. Local aliases the table does not list stay. The
two format examples naming `gemini-4-argon` (`.agents/README.md`, `.agents/protocol.md`) name `gemini-4-carbon`
instead; the UI test fixtures that parse the old name stay, as they test parsing of past records.
B: add only the Claude models. A, because `doctor` keeps warning under B.

## Risks / Trade-offs

- A past record naming `gemini-4-argon` becomes unranked. It matters only on an open pull request; re-check at merge.
- The shared `.tools/bin/ateam` moves for every worktree on this host.

## Migration Plan and Open Questions

One pull request, tasks in `tasks.md`. Gate approval at the final head, after the archive commit. No open questions.
