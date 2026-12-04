# Design: enable hold-my-beer mode (#435)

## Context

Architect run: claude `claude-opus-5-5`, effort `medium`, read-only, against ATeam `v0.4.14` source (tag tarball)
and the pinned binary (`ateam v0.4.14 (module)`); probes in a `git archive HEAD` copy.

- **Switch.** `hold_my_beer` is a bool in `.agents/review-policy.json`, absent means off
  (`internal/review/policy.go:42-45`, whose comment calls turning it on a gate-file change). Today's policy has no
  such key (`.agents/review-policy.json:1-52`). The coordinator starts a judge only while it is true
  (`.agents/contracts/coordinator.md:9`, `.agents/contracts/judge.md:3`); nothing else starts one.
- **Spec check.** `ateam state spec-check` fails a filled `Judged-by:` with `judged approval without hold_my_beer`,
  even beside a filled `Approved-by:` (`internal/state/openspec.go:983-995`, `:699-701`). With the flag on, a
  `Judged-by:` bound to the current digest counts only while `Approved-by:` is empty (`internal/state/approval.go:103-123`);
  the digest leaves out both lines (`approval.go:72-88`). Spec-check reads the policy of the checkout it runs in
  (`internal/state/designpaths.go:19-21`); CI runs it on the PR tree (`.github/workflows/ci.yml:108`, `:142`).
  Probe results are quoted in task 2.1.
- **Merge gate.** `Merge check` reads the policy and script from the base commit (`.github/workflows/merge-check.yml:87-92`);
  for a judged change it only notes `judged by <agent>, not owner-reviewed`, verdict unchanged
  (`internal/review/gate.go:510-531`). It never reads `gate-change-approved`: only ATeam's `scripts/gate-files.sh`
  does (its header, lines 7-12), and SemTeams has neither that script nor the `gate-change-approved` label
  (`.agents/protocol.md:81`; `gh label list`).
- **Gate files.** SemTeams's list is review-only (`.agents/protocol.md:81-86`, #434 D2 A). #372 left a `Gate files`
  workflow out of scope as "ateam-repo specific; separate ruling if wanted" (issue body, Non-goals). Upstream reads a
  repository without `scripts/gate-files.sh` as having no gate files (`v0.4.13` release notes, #555/#591). The
  judge's own guard is "answer cannot decide when `tasks.md` names a path `scripts/gate-files.sh` matches"
  (`judge.md:7`); the coordinator starts no judge for a proposal whose handoff names a gate file or does not say
  (`coordinator.md:9`, #608); the developer names each gate file `tasks.md` will change, or says none
  (`.agents/contracts/developer.md:23`). The judge reads `AGENTS.md`, not the protocol (`judge.md:3`).
- **Strength.** `ateam review compare` ranks by tier, then effort band, using `origin/main`'s policy
  (`internal/review/compare.go:28-63`). Probes: judge `codex:gpt-6-sol:high` over `claude:claude-opus-5-5:high` passes;
  `gemini:gemini-3.8-flash:high` fails (workhorse); `codex:gpt-6-sol:medium` over `claude-opus-5-5:xhigh` fails (band);
  unranked `codex:gpt-6.2-sol` fails. `ateam doctor` warns that ATeam's reference table ranks `gpt-6-sol`,
  `gpt-6.1-sol` and `gemini-4-argon` workhorse (`internal/bootstrap/reference-tiers.json`); #434 D6 kept our ranks and
  named "a separate issue, before #435's judge strength check", which was not filed.
- **Ponytail.** `ateam state mode` reports `on`; a judge then walks "the Ponytail decision ladder in `AGENTS.md`"
  (`judge.md:9`), which SemTeams keeps in `.agents/skills/ponytail/SKILL.md` § 2 instead.
- **Text to change.** `.agents/protocol.md:214-216` ("a judge may only under `hold_my_beer`, off here; #435"),
  `.agents/README.md:20-23` (same note), `AGENTS.md` § 5 (`:157-179`, file 23,979 bytes, 21 spare),
  `.agents/rules-index.md` § 5 (`:56-78`). `openspec/specs/` has no Requirement on approval lines.

## Gate table

Judge column as `judge.md` and `coordinator.md:9` state it at `v0.4.14`, mapped onto SemTeams's homes.

| SemTeams gate | Home | Under `hold_my_beer` | Source |
| --- | --- | --- | --- |
| Proposal + design approval | `Hold: OPEN-Q`, empty `Approved-by:` (`protocol.md:62-75`) | judge writes `Judged-by: ... sha256:<12>` below `Approved-by:` and removes the hold, uncommitted; developer commits | `judge.md:7` |
| Design question marked for the owner; developer's question | `design.md` / PR comment | judge rules; for a design question a fresh judge then approves the proposal | `coordinator.md:9` |
| Third `Verdict: REQUEST CHANGES` | `protocol.md:214-216` | judge rules each finding blocking or not, ends with `review-rounds-continue: <n>`; never a record, never an approval | `judge.md:13` |
| Milestone scope/order, unplaced issue | milestone, `Order:`/`After:` (`protocol.md:27`) | judge edits `Order:` or the issue's milestone; `After:` only when evidence settles it | `judge.md:7` |
| `status:needs-decision` (incl. reviewer/implementer disagreement, `protocol.md:212-213`) | issue label (`protocol.md:26`) | judge posts `Ruling:` and removes the label | `judge.md:11` |
| `status:blocked`, every `Depends on:` closed/merged | issue label | judge quotes each state and removes the label | `judge.md:11` |
| Proposal of a gate-file change | `protocol.md:81-86` list | **owner**; judge answers "cannot decide" | `judge.md:7`, `coordinator.md:9` |
| `gate-change-approved: <sha>` | PR comment (no label here) | **owner's** own yes in the developer's session | `judge.md:11,13`, `developer.md:17` |
| `class:flake` label or waiver | `protocol.md:217-221` | **owner** | `judge.md:11` |
| Any other `status:blocked` | issue label | **owner** | `coordinator.md:9` |
| `CONFIRM-CLOSE` | issue (`protocol.md:148`) | **owner**; no judge gate exists for it | `coordinator.md:9` lists none |
| Tags and releases | `protocol.md:159` | **owner** | `judge.md:13` |
| `Approved-by:` | `proposal.md` | never written by a judge; an owner's line wins | `judge.md:7`, `approval.go:103-107` |

## Goals / Non-Goals

Goals: the flag is on; the protocol, `AGENTS.md` and the rules index state the table. Non-goals: as `proposal.md`.

## Decisions

### D1. May a judge rule before a mechanical gate-file check exists — recommended: A (owner ruling)
A. Yes. The protocol tells the coordinator to quote the `protocol.md:81-86` list in every proposal judge's Evidence,
and tells the judge to read it as the list `judge.md:7` means by `scripts/gate-files.sh`. Cost: prose. Forecloses
nothing. Residual: a developer who wrongly says "none" (`developer.md:23`) and a coordinator who misses it let a judge
approve a gate-file proposal; review still sees the path, and merge never checks `gate-change-approved` (true today).
B. Add `scripts/gate-files.sh` (ATeam's, with our four paths), no workflow. The judge and developer checks become
literal. Cost: a 169-line script, a fixture test with sensitivity, and an ADDED `repository-governance` Requirement for
it to cite (`task test:spec`); the script is itself a gate file.
C. B plus a required `Gate files` workflow, the label and a ruleset entry (admin edit). Merge then enforces the owner's
approval. Reverses #372's scoping; every gate-file PR waits on a red check until approved.
D. Turn the flag on, but keep proposal approval with the owner until C lands. Judges take only the other gates.
Note: A departs from #434 D2's seam ("#435 needs a mechanical gate before a judge rules"). The argument for A: the
only gate-file question a judge meets is "is this proposal one", guarded three times in prose; what C adds, merge-time
enforcement of `gate-change-approved`, guards a gate no judge ever rules. Seam: a developer must always name gate
files or "none" in a proposal handoff, or the coordinator will not start a judge.

### D2. Judge strength and model ranks — recommended: A
A. Keep `model_tiers`; `ateam review compare` against it is the rule (`coordinator.md:9`). A Codex `gpt-6-sol` or
Gemini `gemini-4-argon` judge may rule on an Opus run. B. Adopt ATeam's reference ranks first: Claude-authored PRs then
need a `gpt-6-astra` or `gemini-4-carbon` judge, and the frontier rows in `AGENTS.md` and `.agents/README.md:37-42`
change. Separate issue; it touches reviewers too. C. Keep ranks but require judges to be upstream-frontier in prose.
Unenforced, and diverges from what reviewers need. Seam: a judge names a resolved model; Gemini `inherit` cannot pass
compare; an unranked model (`claude-fable-5-1`, `gpt-6.2-sol`) fails until listed.

### D3. Judge tier and effort — recommended: A
A. ATeam's default, `frontier`/`high` (`judge.md:17`, coordinate skill § Hold-my-beer); no README row or adapter.
B. A SemTeams row pinning `xhigh` or a per-provider model. Cost: README row, parity constants, adapters nothing launches.

### D4. Where the rule lives — recommended: A
A. Table in `protocol.md` § 4; one row in `AGENTS.md` § 5 and `.agents/rules-index.md` § 5 naming the owner-only
gates and that the Ponytail ladder is the `ponytail` skill (the judge reads `AGENTS.md`); trim equal bytes of non-rule
text. B. A row pointing only at `judge.md`. Saves bytes; a judge never learns SemTeams keeps `CONFIRM-CLOSE` or where
the ladder is.

### D5. Tests and spec — recommended: A
A. No new test or Requirement: the guard is ATeam's spec-check, tested upstream; the row's gate is `spec:check+review`.
B. A contract test that the protocol table names every owner-only gate, with a Requirement to cite. Cost: a prose test.

## Risks / Trade-offs

- Once the flag is on, any agent can write `Judged-by:`; it is self-reported, like `reviewed-by:` (ATeam
  `docs/model-review.md:164`). A judge also rules on simplicity while `ateam state mode` is `on` (`judge.md:9`).
- `AGENTS.md` has 21 bytes spare; the drafted row is 488 bytes, so trims are part of task 3.1.

## Migration Plan

One PR, after #434 (merged). Owner approves; reviewed by another agent (instruction files are code, `protocol.md:179-185`);
archive after the approving record; the owner's `gate-change-approved` last. Rollback: set the flag false or revert; a
committed `Judged-by:` then fails spec-check until replaced by `Approved-by:`.

## Open Questions

D1 needs an owner ruling (recommended A); D2-D5 carry recommendations that approval accepts.
