# Tasks: adopt ATeam v0.6.5 (#459)

## 1. Approval

- [ ] 1.1 Owner approves `proposal.md` and `design.md` (D1–D5) by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. This change is approved by the owner, not a judge: it edits gate files (`.github/workflows/ci.yml`, `.github/workflows/merge-check.yml`, `.agents/review-policy.json`). Hold: OPEN-Q proposal awaits owner approval

## 2. Pin and templates

- [x] 2.1 Bump `v0.6.1` to `v0.6.5` at `.agents/ateam.json:3`, `Taskfile.yml:10`, `scripts/doctor.sh:62,73`, `.github/workflows/ci.yml:40,135`, `.github/workflows/merge-check.yml:57,104`, `.agents/rules-index.md:48,49,63`, `.agents/contracts/architect.md:15` and `.agents/README.md:27`. Acceptance: `task tools:ateam` installs `v0.6.5`; `task doctor`; `go test ./test/contract/... -run 'TestMergeCheckWorkflow|TestCIWorkflowGate'`; `git grep -n 'ateam.*v0\.6\.1\|v0\.6\.1.*ateam' -- ':!openspec/changes/archive'` is empty.
- [x] 2.2 Run `scripts/ateam init` from the worktree root, without `--force` or a positional path. Acceptance: `git status --short` lists no new file and no `*.ateam-backup-*` file.
- [x] 2.3 Replace `.agents/contracts/{coordinator,judge}.md` and `.agents/skills/{cleanup,coordinate,design,handoff,pickup,prepare,review-pr}/SKILL.md` with the `v0.6.5` templates byte for byte, from a scratch `ateam init --dir <empty repo>` run with the pinned binary. Acceptance: `cmp` against the scratch copy for all nine files.
- [x] 2.4 `.agents/skills/ponytail/SKILL.md` step 6 takes the `v0.6.5` wording with `task mutate:check` kept (D3); `.agents/skills/preflight/SKILL.md` unchanged. Acceptance: `task ateam:doctor` passes with no violation.

## 3. Protocol sync

- [x] 3.1 In `.agents/protocol.md` § 4: delete the `Under consideration` exception at `:235-237` (D1); amend the third-`REQUEST CHANGES` bullet (`:216-220`) and table row (`:243`) and add the fourth-rejection **owner** row (D2). Acceptance: `go test ./test/contract/... -run 'TestAgentSetupParity|TestSharedWorkProtocolParity'`; `wc -c < AGENTS.md` under 24,000.

- [x] 3.2 Set `model_tiers` in `.agents/review-policy.json` per D5; Codex `architect`, `go-reviewer`, `svelte-reviewer` to `gpt-6.3-astra` and `go-developer`, `svelte-developer`, `technical-writer` to `gpt-6.2-sol` in `.codex/agents/*.toml`, `.agents/README.md` and `test/contract/shared_work_protocol_contract_test.go`; reword the model-tier row in `AGENTS.md` and `.agents/rules-index.md`. Acceptance: `task ateam:doctor` prints no `model_tiers` warning; `go test ./test/contract/...`; `wc -c < AGENTS.md` under 24,000.

## 4. Gates and archive

- [ ] 4.1 Run the gates on a clean tree at the pinned binary. Acceptance: `task ateam:doctor`, `task spec:check`, `task test:spec` and `task validate` pass; `scripts/ateam state sync`, `scripts/ateam state queue-check` and `scripts/ateam state next` exit 0, each run on its own, with output quoted in a PR comment and `next` naming the issue it named before the bump.
- [ ] 4.2 Name the gate files this PR touches (`.github/workflows/ci.yml`, `.github/workflows/merge-check.yml`, `.agents/review-policy.json`) in the PR description, with the owner's gate approval listed as a step after the archive commit, at the final head; the approval itself is not a task of this change. Acceptance: `gh pr view --json body` names both files and that order.
- [ ] 4.3 After the approving review record, archive this change (`openspec archive adopt-ateam-v065`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
