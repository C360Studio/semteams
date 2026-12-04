# Adopt ATeam v0.4.14: coordinator, judge, `prepare`, and `state next`

Approved-by: Coby Leuschke (2026-12-04) sha256:e5d395d5f9a7

Track: design. This change edits gate files (`.github/workflows/ci.yml`, `.github/workflows/merge-check.yml`,
`.agents/hosts/enjoy.toml`) and MODIFIES two `repository-governance` Requirements.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Refresh the harness by adding only the new files and merging upstream wording by hand, so the repository's own rules, protocol and agent instructions are never overwritten.
- Keep gate files as a written list checked by review, with your approval comment on the pull request head, and leave a blocking automated check to the later judge-mode decision.
- Archive a finished change after its approving review instead of before marking it ready, so coordinated runs and the repository's protocol follow one order.
- Tell launched reviewers to run the repository's wrapper script when they report back, so their notification reaches the requester.
- Write the pinned version once in the specs as a reference to the settings file, so later upgrades change no Requirement.
- Add the coordinator and judge as roles the tool supplies, without new agent adapters or model rows.
- Keep the current ranking of which models may review which, and take the upstream ranking up separately.

## Why

`main` pins ATeam `v0.4.0` (`.agents/ateam.json:3`, `Taskfile.yml:10`). `v0.4.14` ships `ateam state next` and
`queue-check`, the optional coordinator and judge contracts, the `coordinate` and `prepare` skills, and the
gate-integrity fixes, under which agent instruction files are code for review. Epic #412 is
to be run by `/coordinate` (owner decision of 2026-12-04 on #412, item 4), and #435 and #436 depend on this pin.

## What changes

- Bump the pin to `v0.4.14` everywhere it is written, and set `ateam_command` to `scripts/ateam` in `.agents/ateam.json`.
- Run the pinned `ateam init` (no `--force`); it adds the coordinator and judge contracts and the `coordinate` and
  `prepare` skills with their Claude and Gemini adapters (10 files, measured in a throwaway copy).
- Bring the base paragraphs of the architect, developer and reviewer contracts and of six shared skills to `v0.4.14`
  (`ateam doctor --check` fails on all three contracts until then), and switch `.agents/hosts/enjoy.toml` to `{notify}`.
- Port the protocol changes of `v0.4.5`..`v0.4.14` into `.agents/protocol.md`, `AGENTS.md`, `.agents/rules-index.md`,
  `.agents/README.md` and `openspec/config.yaml`, keeping `AGENTS.md` under 24,000 bytes.
- Fix every behaviour change the design's table marks "breaks here".

## Non-goals

- Enabling `hold_my_beer` or a judge-ruled gate (#435); running `/prepare` over the backlog (#436).
- The `GOTOOLCHAIN=auto` install failure (#431); `v0.4.14` still needs Go `1.26.4` against our `go 1.26.3`.
- A `Gate files` required check or `scripts/gate-files.sh` (declined in #372; revisit with #435).
- Re-ranking `model_tiers` in `.agents/review-policy.json`, or adding `design_paths`.
- Any runtime, pack, `configs/`, `ui/` or SemEngine port change (#412 milestone 2).

## Impact

- Every agent session reads the new contract and protocol text; the coordinator and judge become available but unused.
- Review, merge and spec gates run the `v0.4.14` binary, which is stricter in places the design lists.

Closes #434 (claimed by draft PR #438 on `claude/ateam-v0413`); addresses #412.
