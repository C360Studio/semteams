# Adopt ATeam v0.6.5 ahead of `semengine-port 3`

Approved-by: Coby Leuschke (2026-12-12) sha256:b9f1d53657e4

Track: design. This change edits gate files (`.github/workflows/ci.yml`, `.github/workflows/merge-check.yml`,
`.agents/review-policy.json`) and agent instruction files (`AGENTS.md`, `.agents/protocol.md`, `.agents/rules-index.md`,
`.agents/README.md`, contracts, skills, `.codex/agents/`). It changes
no spec Requirement (`skip_specs: true`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Drop the protocol's exception about the missing `Under consideration` milestone, because the judge text that needed it
  is gone in the new version; judges still place an unplaced issue by its evidence, as they do today.
- Take the new rules for a third rejected review as they ship: the judge for it must run on a model different from both
  the implementer's and the reviewer's, and a fourth rejection on one pull request always comes to you, never a judge.
- Keep judges at high effort and leave judges unable to approve proposals that touch gate files (no change from today).
- Bring the model ranks up to the new version's reference table, and move Codex roles to OpenAI's newest models:
  architect and reviewers to `gpt-6.3-astra`; developers and the technical writer to `gpt-6.2-sol`, which ranks one
  tier below frontier, so Codex developers no longer run on the frontier tier (your ruling of 2026-12-12).
- Keep SemTeams's own preflight text instead of the reworded upstream paragraph it already replaces, since the new
  wording changes no step.

## Why

`main` pins ATeam `v0.6.1` (`.agents/ateam.json:3`, `Taskfile.yml:10`). `v0.6.5` is the latest release (2026-12-11).
`semengine-port 3`..`5` (epic #412) run under `/coordinate`, and `v0.6.3`..`v0.6.5` change the judge contract, the
coordinator's third-rejection handling and the wording of all nine canonical skills. Under `v0.6.5` today,
`ateam doctor --check` fails only on the pin and on the two drifted contracts (`coordinator.md`, `judge.md`); `state
next` names the same issue (#453) and `state queue-check` prints the same 34 findings as under `v0.6.1` (measured).

## What changes

- Bump the pin to `v0.6.5` everywhere it is written.
- Run the pinned `ateam init` without `--force` (measured: it adds no file).
- Replace the nine files byte-identical to the `v0.6.1` templates with the `v0.6.5` templates: contracts
  `coordinator`, `judge`; skills `cleanup`, `coordinate`, `design`, `handoff`, `pickup`, `prepare`, `review-pr`.
- Port the `v0.6.4` step-6 rewording into the Ponytail skill, keeping `task mutate:check`.
- Sync `.agents/protocol.md` § 4 with the new judge and coordinator text (D1, D2).
- Align `model_tiers` with ateam's reference table plus `gpt-6.3-astra` and `gpt-6.2-sol`, and repoint the Codex role
  files, the routing table and the model-tier rule in `AGENTS.md` and `.agents/rules-index.md` (D5).

## Non-goals

- `ateam init --force`; setting `judge_gate_proposals`; any `.agents/review-policy.json` edit beyond `model_tiers`.
- The relative hook-path, token-split and Codex hook-trust doctor warnings (warnings under both versions, not violations).
- Placing the 31 unplaced issues `state next` lists, or any SemEngine port, runtime, pack, `configs/` or `ui/` change.

## Impact

- Every agent session reads the new contract and skill text; review, merge and spec gates run the `v0.6.5` binary.
- Under `/coordinate`, a fourth `Verdict: REQUEST CHANGES` on one pull request now stops for the owner.
- Installing the pin updates the main checkout's shared `.tools/bin/ateam`, so every worktree runs `v0.6.5` from then.

Closes #459; addresses #412.
