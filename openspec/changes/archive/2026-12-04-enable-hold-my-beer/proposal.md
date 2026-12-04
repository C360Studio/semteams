# Enable ATeam hold-my-beer mode: a judge takes routine gates, the owner keeps the rest

Approved-by: Coby Leuschke (2026-12-04) sha256:ea4b43d62177

Track: design. This change edits a gate file (`.agents/review-policy.json`) and agent instruction files, and moves
owner decisions to an agent. It changes no Requirement (`skip_specs: true`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Let a judge rule before an automated gate-file check exists: the coordinator hands each proposal judge the written list of gate files, a judge refuses any proposal that would change one, and your approval of gate-file changes stays a reviewed convention rather than a blocking check.
- Rank judges by the repository's current model table, so a judge from another vendor that this repository already trusts as a reviewer may also rule; adopting the stricter upstream ranking stays a separate question.
- Start judges at the tool's default strength and effort, with no repository override and no new agent adapter.
- Write the judge-versus-owner gate list once in the shared protocol and add one short rule row to the agent instructions and the rule index, trimming other wording to stay under the size cap.
- Add no new automated test: the tool's own spec check already refuses a judge's approval line while the mode is off.

## Why

The owner decided on 2026-12-04 (#412, item 4) that `/coordinate` runs the SemEngine port and that routine gates go
to a judge instead of the owner. ATeam `v0.4.14` (pinned in `.agents/ateam.json:3`) starts a judge only while
`.agents/review-policy.json` sets `"hold_my_beer": true` (`.agents/contracts/coordinator.md:9`); it is absent today,
so every coordinated gate still waits for the owner. #434 (archived `2026-12-04-adopt-ateam-v0414`, D2) deferred the
gate-file question to this change.

## What changes

- Set `"hold_my_beer": true` in `.agents/review-policy.json`.
- `.agents/protocol.md` gains a hold-my-beer bullet in § 4 with the judge/owner gate table from `design.md`, tells the
  coordinator to quote the gate-file list in a proposal judge's evidence, and drops "off here; #435" at `:216`;
  `.agents/README.md:23` drops the same note.
- One new row in `AGENTS.md` § 5 and `.agents/rules-index.md` § 5; `AGENTS.md` stays under 24,000 bytes.

## Non-goals

- A `scripts/gate-files.sh`, a `Gate files` workflow, a ruleset entry or a `gate-change-approved` label (design D1).
- Re-ranking `model_tiers` to ATeam's reference table (design D2), or adding judge or coordinator adapters.
- Running `/coordinate` or `/prepare` (#436), or the Go toolchain install failure (#431).
- Any runtime, pack, `configs/`, `ui/` or SemEngine port change; the product's own runtime coordinator is unrelated.

## Impact

- Under `/coordinate`, proposal approval, design and developer questions, a third `REQUEST CHANGES`, milestone
  scope/order and clearable `status:` labels go to a judge; a judged proposal shows `judged by ...` in `task spec:queue`
  and `task merge:check` notes it as not owner-reviewed.
- Sessions without a coordinator are unchanged: nothing starts a judge outside `/coordinate`.
- This pull request is approved by the owner, not a judge: it edits a gate file, and its last step is the owner's
  `gate-change-approved: <head sha>`.

Closes #435 (claimed by draft PR #441 on `claude/hold-my-beer`); addresses #412.
