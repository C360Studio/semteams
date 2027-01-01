# Tasks: four journeys in CI, outside Required (#507)

Gate file this change edits (`.agents/protocol.md` § 2 *Gate files*): `.github/workflows/ci.yml`. No other listed path.

Docker stacks, `task validate` and integration tests wait until the coordinator says the host is free.

## 1. Approval and base

- [x] 1.1 The owner approves `proposal.md` and `design.md` (D1 to D6) by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit.
- [x] 1.2 Merge `origin/main` once #517 has landed, and re-read the command, rule, fixture and spec names it chose. Acceptance: the tasks below use those names, and `git log` shows #517 in the branch's history.

## 2. Change

- [x] 2.1 Rename the two report specs to `status-requested.spec.ts` and `status-scheduled.spec.ts` and move the shared check to `ui/e2e/agentic/status_report.ts` (D4). Premise: the requested spec stops at the planner, and an artifact with no actors succeeds (`cmd/semteams/research/artifact.go:202`). Acceptance: both pass; a fixture copy whose report has no actors or integration points fails both, and a wrong command mapping in `cmd/semteams/product_commands.go` fails the requested one (`cp` and SHA-256 restore). Neither new file nor its tests say "pulse".
- [x] 2.2 In `work-board.spec.ts`, make the table test compare its row count with the board's cards, and give the in-page group a longer timeout (D3). Acceptance: both tests pass alone on a fresh stack; a table that renders no rows fails the first (`cp` and SHA-256 restore).
- [x] 2.3 In `ui/Taskfile.yml`, add `test:e2e:agentic:status-requested` and `test:e2e:agentic:status-scheduled`, add both to `test:e2e`, let `work-board` take extra Playwright arguments, and add `test:e2e:ci` (D2). Acceptance: `task ui:test:e2e:ci` runs exactly four tests and passes; `configs/e2e-status-scheduled.gen.json` is gone afterwards.
- [x] 2.4 Set `retries: 0` and `trace: "retain-on-failure"` in `ui/playwright.config.ts` (D5). Acceptance: a forced failure with `CI=1` runs once and leaves a trace.
- [x] 2.5 Add the `journeys` job to `.github/workflows/ci.yml` (D1, D5) and accept it in `test/contract/workflow_gate_test.go:250`. Acceptance: `TestCIWorkflowGate` and `TestValidateTaskMirrorsRepositoryCI` pass, with sensitivity rows for a missing draft guard, `continue-on-error`, and `required` needing `journeys`.
- [x] 2.6 Update the text that lists the CI jobs or says mock E2E is not in CI: `.agents/protocol.md` § 3, `README.md:210-223`, `openspec/project.md:46-49`, `openspec/config.yaml:34-39`; and add the D6 sentence to `.agents/protocol.md` § 4. Acceptance: `task ateam:doctor` and `task spec:check` pass.

## 3. Evidence, gates and archive

- [x] 3.1 Record the job's first hosted runs. Acceptance: the pull request gives the run id and time of `Journeys` and of Go at the head sent to review, and says which was longer.
- [x] 3.2 Show the failure path on a hosted runner: push a commit that breaks one journey, then revert it. Acceptance: the pull request links a run where `Journeys` is red, `Required` is green, and the uploaded files hold a trace and the backend log.
- [x] 3.3 Run `task validate` on a clean tree. Acceptance: it passes, and the result is in the pull request.
- [x] 3.4 After the approving review record, archive this change in one documents-only commit that ticks every task. Acceptance: `task spec:check` passes.
- [x] 3.5 Review round 1 (HIGH): say the D6 flake rule the same way in `.agents/skills/preflight/SKILL.md` and the flake rows of `AGENTS.md` and `.agents/rules-index.md`. Done in 12047ad2; round 2 closed it.
- [x] 3.6 Review round 1 (MEDIUM): say in `.github/workflows/ci.yml` that uploading logs after a hang is best effort. Done in 12047ad2; round 2 closed it.
