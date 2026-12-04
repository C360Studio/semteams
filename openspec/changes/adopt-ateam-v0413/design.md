# Design: adopt ATeam v0.4.13 (#434)

## Context

Pinned today: `v0.4.0` at `.agents/ateam.json:3`, `Taskfile.yml:10`, `scripts/doctor.sh:62,73`,
`.github/workflows/ci.yml:40,135`, `.github/workflows/merge-check.yml:57,104`, `test/contract/workflow_gate_test.go:19`,
`.agents/rules-index.md:48,49,63`, and as literal text in `openspec/specs/repository-governance/spec.md:64,70,180,226`.
Inventory method (architect run, claude `claude-opus-5-5`, effort `medium`): release notes `v0.4.1`..`v0.4.13`
(`gh release view`); `ateam@v0.4.13` installed to a temp `GOBIN`; `git archive HEAD` of `claude/ateam-v0413` extracted
twice to `/tmp`; `ateam init` in one copy, `ateam init --force` in the other, then `git status`/`git diff`, `ateam doctor
--check`, `ateam state spec-check` and `go test ./test/contract/...`.

Measured:
- `init` (no `--force`) writes 10 new files and changes none: `.agents/contracts/{coordinator,judge}.md`,
  `.agents/skills/{coordinate,prepare}/SKILL.md`, `.claude/skills/{coordinate,prepare}/SKILL.md`,
  `.gemini/commands/{coordinate,prepare}.toml`, `openspec/{specs,changes}/.gitkeep`. No `.claude/agents` or `.codex`
  adapter, and `.agents/hosts/` is never written.
- `init --force` rewrites 17 tracked files (198 insertions, 824 deletions) and backs up only `AGENTS.md`, `CLAUDE.md`,
  `.agents/protocol.md` and `.agents/rules-index.md`. It replaces `.agents/README.md`, the SemTeams additions of
  `.agents/contracts/architect.md` (no backup) and `openspec/config.yaml`, and turns `scripts/ateam` into bare `ateam`
  in `.agents/hooks.json` and `.agents/plugins/ateam/mcp_config.json`.
- After `init`, `v0.4.13` `doctor --check` fails on `.agents/contracts/{architect,developer,reviewer}.md` ("missing or
  drifted review instructions") and on the `v0.4.0` pin. With the three base texts refreshed and the pin bumped, it
  passes, leaving warnings: 5 `model_tiers` drifts, 7 relative `scripts/ateam` paths, `enjoy.toml` spelling out
  `ateam review notify`, a shared forge token, and Codex hook trust. `go test ./test/contract/...` passes in that state.
- `AGENTS.md` is 23,982 bytes, 18 under the cap.

## Behaviour changes, classified

| Release | Change | Here | File and fix |
| --- | --- | --- | --- |
| 0.4.1 | Probe job needs `checks: read` | compatible | `merge-check.yml:38` already grants it |
| 0.4.1, 0.4.5, 0.4.8, 0.4.12, 0.4.13 | Contract base text (section fallback, blocking bar, required-check wait, invariant note) | breaks | `doctor --check` fails; refresh base paragraphs of `architect.md:1-7` (and its `v0.4.0` cite at `:11`), `developer.md`, `reviewer.md` |
| 0.4.2, 0.4.5, 0.4.10 | Upstream `model_tiers` re-ranks (Carbon frontier, Argon and `gpt-6-sol` workhorse) and doctor's stale-table warning | warns only | D6: keep; ranking stays `.agents/review-policy.json`'s |
| 0.4.2 | Doctor warns on relative hook and MCP paths | warns only | `scripts/ateam` is deliberate (#413); sessions start at a checkout root |
| 0.4.3, 0.4.4 | `state debt` scans `.rs`, `.py` | not applicable | 0 `.rs` files, 0 `shortcut:` lines in `.py` |
| 0.4.5 | `spec-check` fails a `design.md` change with no decision bullet | breaks future changes | Clarify text in `protocol.md:62-79`, `AGENTS.md:171`, `rules-index.md:70`, `openspec/config.yaml:49-52`, design skill |
| 0.4.5 | `design_paths` enforcement | not applicable | key unset; non-goal |
| 0.4.6 | Other-host writer lease counts as competing | compatible | one writer per worktree already (`protocol.md` § 2 step 2) |
| 0.4.6 | `Judged-by:` fails without `hold_my_beer` | compatible | no such line; #435 |
| 0.4.6, 0.4.13 | Coordinator, judge, `coordinate`, `prepare` installed | new files | D7; `README.md:7-20` says judge is "not carried" and needs a recorded decision |
| 0.4.7 | `doctor` fails without a real `verify` task | compatible | `Taskfile.yml:173-176` has its own `cmds`; the measured doctor passed. #434's candidate is wrong |
| 0.4.7 | Third `REQUEST CHANGES` stops `review request` | compatible | add to `protocol.md` § 4 that `review-rounds-continue:` is the owner's line |
| 0.4.7 | Archive after the approving record (GitHub) | breaks | D3: `protocol.md:31,113-117`, `AGENTS.md:200-201`, its `rules-index.md` row |
| 0.4.7 | `pull_request_target` support | not applicable | public repo keeps `pull_request` |
| 0.4.8 | Coordinator worktree with no PR kept by prune | breaks wording | "No draft PR, no claim" (`AGENTS.md:196`, `protocol.md` § 2 step 2): add the coordinator exception |
| 0.4.8 | Gate-file approval is the owner's yes in the claiming developer's run | breaks wording | D2 |
| 0.4.9 | Stricter `implemented-by:` and record-run checks | compatible | last 25 merged PRs name at most one agent; no bot authors |
| 0.4.9 | `Gate files` in `ATEAM_REQUIRED_CHECKS` | not applicable | only ateam's own workflow (`v0.4.13` `merge-check.yml:106`); the gate reads the env (`gatecmd.go:58`); ours stays `merge-check.yml:111` |
| 0.4.9 | `.claude/skills/review-pr/` counts as code | breaks wording | documents-only list in `protocol.md:166-170` and its `rules-index.md` row |
| 0.4.10 | Compare ranks by the default branch's policy | compatible | `main` is the default |
| 0.4.11 | Codex hook output shape | compatible | binary side; `.codex/hooks.json` equals a fresh init's |
| 0.4.11 | `{notify}` and `ateam_command` | breaks | `enjoy.toml:12-15` spells out `ateam review notify`; `ateam` is not on a reviewer's `PATH` (`scripts/ateam:17-21`); D4 |
| 0.4.12 | herdr hosts, Gemini-under-herdr refusal | not applicable | only `enjoy.toml` exists |
| 0.4.12 | MCP `dir`, `state next` flags | compatible | optional or new |
| 0.4.13 | Delta Requirement over 500 characters fails | compatible | this delta's two bodies are under 350 |
| 0.4.13 | Open task in a newly archived change fails | compatible | `protocol.md:31` already requires every task ticked; CI has history (`ci.yml:110`) |
| 0.4.13 | No lease on `main`; BLOCKED only from `Hold:`; `merge:check` keeps a record across a docs-only `main` merge | compatible | primary checkout is discovery-only; holds already use `Hold:` |

## Goals / Non-Goals

Goals: the pinned `v0.4.13` passes `task ateam:doctor`, `task spec:check` and `task validate`; `scripts/ateam state
sync`, `queue-check` and `next` run; every "breaks" row is fixed. Non-goals: as `proposal.md`.

## Decisions

### D1. Refresh method — recommended: A
A. Pinned `init` without `--force`, then hand-merge base text. Cost: one diff read per file. Keeps every SemTeams file.
B. `init --force`, then restore from backups. Cost: restoring 17 files, 4 with backups; `architect.md`, `README.md`,
`openspec/config.yaml` have none. Forecloses nothing, but invites a silent loss. Seam: same end state as A.

### D2. Gate files — recommended: A
A. Keep the list in `protocol.md:75-78`, checked by review; add that SemTeams has no `scripts/gate-files.sh` and that a
developer touching a listed path quotes the paths and asks for `gate-change-approved: <sha>` per the developer contract.
Cost: prose. Risk: the base contracts read "no script, no gate files", so a coordinator trusts the protocol override.
B. Add `scripts/gate-files.sh` with our list, no workflow. Cost: an adapted script and its fixture test.
C. B plus a required `Gate files` workflow and ruleset entry. Reverses #372; admin ruleset edit. Seam: #435 needs a
mechanical gate before a judge rules; deciding C there keeps this change to the pin.

### D3. Archive order — recommended: A
A. Upstream order: mark ready unarchived; after `Verdict: APPROVE`, archive in one documents-only commit, then arm.
The merge check already exempts documents-only commits after a record (`reviewer.md` Record section). Drops the
"narrow reviewer check" step. B. Keep archive-before-ready. Cost: coordinated developer runs follow the base contract
and contradict `protocol.md`. Seam: authors stop archiving before ready.

### D4. Notify command — recommended: A
A. `"ateam_command": "scripts/ateam"` in `.agents/ateam.json`, `{notify}` in `enjoy.toml`. B. `{notify}` only; reviewers
without `ateam` on `PATH` send nothing and the requester never wakes.

### D5. Spec wording — recommended: A
A. Scenarios name "the version `.agents/ateam.json` pins"; `workflow_gate_test.go:19` reads that file instead of a
constant, so the scenario stays tested. B. Literal `v0.4.13`; every bump edits two Requirements.

### D6. Model ranks — recommended: A
A. Keep `.agents/review-policy.json` unchanged; the doctor warns. B. Adopt upstream ranks: `gpt-6-sol` and
`gemini-4-argon` fall to workhorse, contradicting the frontier rows in `AGENTS.md` and `README.md:27-34`, and recent
Gemini-implemented PRs would need stronger reviewers. A separate issue, before #435's judge strength check.

### D7. New roles — recommended: A
A. Carry the two contracts and two skills as ATeam-supplied; name them in `README.md` Roles and `AGENTS.md` Roles; no
adapters or routing rows (contracts default to frontier/high). B. Add `.claude/agents` and `.codex/agents` adapters and
table rows, with `TestAgentSetupParity` constants. More files; nothing launches them as subagents today.

## Risks / Trade-offs

- `AGENTS.md` has 18 bytes spare and needs longer rows (D3, decisions, roles): equal trims are part of the task.
- #431 stays open: `v0.4.13` still needs Go `1.26.4`, so CI installs keep the same toolchain-switch exposure.
- This pull request is itself a gate-file change: the owner's `gate-change-approved: <head sha>` comes last.

## Migration Plan

Merge order: after or beside #439 (no files at draft time); #435 and #436 after this. Rollback: revert the squash.

## Open Questions

All seven decisions need an owner ruling; approving accepts each recommended option.
