# Tasks: run each Go test once per gate run (#505)

Gate file this change edits (`.agents/protocol.md` § 2 *Gate files*): `.github/workflows/ci.yml`. #505 also calls
`scripts/validate.sh` a gate file; the protocol's list does not name it.

## 1. Approval

- [ ] 1.1 The owner approves `proposal.md` and `design.md` (D1 to D3) by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. The owner approves, not a judge: 2.1 edits a gate file. Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 Remove the `task test:race` step from `.github/workflows/ci.yml` (`:45-46`) and the line from `scripts/validate.sh` (`:89`), and update the expectations in `test/contract/validate_task_contract_test.go` (`:41`, `:183`, `:442`). Acceptance: `TestValidateTaskMirrorsRepositoryCI`, `TestValidateTaskAndDocsContract` and `TestValidateScriptCommandCompositionAndWorktreePreservation` pass, and putting the step back in either file fails one of them.
- [ ] 2.2 Set the package parallelism by operating system in `taskfiles/test.yml` (`:42-47`) and rewrite its comment. Acceptance: `task --dry test:integration` prints `-p 1` on macOS and the CI log prints `-p 2`.
- [ ] 2.3 Add the build-constraint check (D3) to `test/contract/` with a sensitivity case, citing the Requirement. Acceptance: it passes on the tree, and `task mutate:check` reports `detection`.
- [ ] 2.4 Update the lines that describe these steps: `AGENTS.md` (`:75`, `:148`), `.agents/rules-index.md` (`:51`), `.agents/contracts/go-developer.md` (`:80`), `.agents/skills/preflight/SKILL.md` (`:22`), `README.md` (`:226-227`). Acceptance: `task ateam:doctor` passes; `wc -c < AGENTS.md` is under 24,000.

## 3. Evidence, gates and archive

- [ ] 3.1 Compare the tests that ran: the package/test names from the old two passes against the new single pass, by `go test -list`. Acceptance: none is missing, with the counts in the pull request.
- [ ] 3.2 Run `task validate` on a clean tree. Acceptance: it passes, with its lane timings in the pull request.
- [ ] 3.3 Record the Go job's times before and after, over five consecutive green runs at the head sent to review (D2). Acceptance: the pull request lists the run ids and step times; if packages running together caused a failure, Linux is back at `-p 1` and the log is quoted.
- [ ] 3.4 After the approving review record, archive this change in one documents-only commit that ticks every task. Acceptance: `task spec:check` passes.
