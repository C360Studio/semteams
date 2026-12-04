# Tasks: adopt ATeam v0.4.14 (#434)

## 1. Approval

- [ ] 1.1 Owner approves `proposal.md` and `design.md` (D1–D7) by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints. Hold: OPEN-Q proposal awaits owner approval

## 2. Pin and pinned init

- [ ] 2.1 Bump `v0.4.0` to `v0.4.14` at `.agents/ateam.json:3`, `Taskfile.yml:10`, `scripts/doctor.sh:62,73`, `.github/workflows/ci.yml:40,135`, `.github/workflows/merge-check.yml:57,104` and `.agents/rules-index.md:48,49,63`; add `"ateam_command": "scripts/ateam"` to `.agents/ateam.json` (D4); make `test/contract/workflow_gate_test.go:19` read the pin from `.agents/ateam.json` instead of a constant, keeping its sensitivity cases that detect a drifted workflow pin (D5). Acceptance: `task tools:ateam` installs `v0.4.14`; `task doctor`; `go test ./test/contract/... -run 'TestMergeCheckWorkflow|TestCIWorkflowGate'`.
- [ ] 2.2 Run `scripts/ateam init` from the worktree root, without `--force` or `--github` (D1). Acceptance: `git status --short` lists exactly the 10 new files in `design.md` § Context and no `*.ateam-backup-*` file.
- [ ] 2.3 Replace the base paragraphs of `.agents/contracts/architect.md:1-7` (and the `v0.4.0` cite at `:11`), `.agents/contracts/developer.md` and `.agents/contracts/reviewer.md` with the `v0.4.14` text, keeping SemTeams additions; bring the base text of `.agents/skills/{design,handoff,pickup,ponytail,preflight,review-pr}/SKILL.md` to `v0.4.14`, keeping SemTeams's gate selection in `preflight`. Acceptance: `task ateam:doctor` reports no violation.
- [ ] 2.4 Rewrite `.agents/hosts/enjoy.toml:12-15` from the `v0.4.14` shipped manifest so `[launch]` uses `{notify}` and names `origin/HEAD` for the review-pr skill (#600), keeping the SemTeams header comment (D4). Acceptance: `scripts/ateam doctor` prints no `enjoy.toml` warning; `scripts/ateam review request --dry-run <this PR>` prints a notify line starting `ATEAM_HOST=enjoy scripts/ateam review notify`.

## 3. Protocol and instruction sync

- [ ] 3.1 In `.agents/protocol.md`: Clarify (`:62-79`) gains the `## Decisions you are making by approving` section with its opening line and recommended options per question; the gate-file paragraph (`:75-78`) states D2; § 2 step 2 exempts the coordinator's own PR-less worktree from "no draft PR, no claim"; § 1 (`:31`) and § 2 step 5 (`:113-117`) take the D3 archive order; § 4 names `review-rounds-continue:` as the owner's line and takes the `v0.4.14` documents-only rule (#606): `AGENTS.md`/`CLAUDE.md` anywhere, the protocol, the rules index, contracts and skills are code for review (`:166-170`). Acceptance: `go test ./test/contract/... -run TestAgentSetupParity`.
- [ ] 3.2 Mirror 3.1 in `AGENTS.md` (`:171`, `:196`, `:200-201`, Roles `:207-213`) and its merge-gate row's "docs-only PRs take any agent's reviewer" (#606), and the matching `.agents/rules-index.md` rows (`:65`, `:70`, `:71` and the merge row); rewrite `.agents/README.md:7-20` to carry the coordinator and judge as ATeam-supplied roles with no adapters (D7), citing the owner decision of 2026-12-04 on #412. Acceptance: `wc -c AGENTS.md` under 24,000; `task ateam:doctor`.
- [ ] 3.3 Add the `v0.4.14` `proposal:` rules and the recommended-option wording of the `design:` rules to `openspec/config.yaml:48-56`, keeping SemTeams's rules. Acceptance: `task spec:check`.

## 4. Gates and archive

- [ ] 4.1 Run the gates on a clean tree at the pinned binary. Acceptance: `task ateam:doctor`, `task spec:check` and `task validate` pass; `scripts/ateam state sync && scripts/ateam state queue-check && scripts/ateam state next` exit 0, with their output quoted in a PR comment.
- [ ] 4.2 After the approving review record, archive this change (`openspec archive adopt-ateam-v0414`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
