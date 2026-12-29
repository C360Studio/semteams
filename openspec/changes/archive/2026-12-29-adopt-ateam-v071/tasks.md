# Tasks: adopt ATeam v0.7.1 (#483)

## 1. Approval

- [x] 1.1 Owner approves `proposal.md` and `design.md` (D1, D2) by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. The owner approves, not a judge: this change edits gate files (`.github/workflows/ci.yml`, `.github/workflows/merge-check.yml`, `.agents/review-policy.json`).

## 2. Pin, templates and policy

- [x] 2.1 Bump `v0.6.5` to `v0.7.1` in the eight files `design.md` lists. Acceptance: `task tools:ateam` installs `v0.7.1`; `git grep -n 'v0\.6\.5' -- ':!openspec/changes'` is empty.
- [x] 2.2 Copy the `v0.7.1` templates over `.agents/contracts/{coordinator,developer,judge}.md` and `.agents/skills/{coordinate,review-pr}/SKILL.md` from a scratch `ateam init`. Acceptance: `cmp` passes for all five.
- [x] 2.3 Add the D1 clause to `.agents/protocol.md` § 4 and the D2 edits to `.agents/review-policy.json`, `.agents/README.md` and `.agents/protocol.md`. Acceptance: `task ateam:doctor` passes with no missing-tier warning; `go test ./test/contract/...` passes.

## 3. Gates and archive

- [x] 3.1 Run the gates on a clean tree. Acceptance: `task ateam:doctor`, `task spec:check`, `task test:spec` and `task validate` pass; `scripts/ateam state next` names the issue it named before the bump; output is quoted in a PR comment.
- [x] 3.1a Review round 1 (`943fa842`): add the usage hold, the warning-free proposal handoff and the wording-edit check to `AGENTS.md` § 5 and `.agents/rules-index.md`, shortening prose in `AGENTS.md` to stay under the cap. Acceptance: `task ateam:doctor` passes; `wc -c < AGENTS.md` under 24,000; `task validate` passes.
- [x] 3.2 After the approving review record, archive this change in one documents-only commit that ticks every task. Acceptance: `task spec:check` passes with `archived tasks: ok`.
