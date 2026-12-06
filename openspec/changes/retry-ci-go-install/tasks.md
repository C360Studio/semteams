# Tasks: retry the `go install` tool steps in required CI jobs (#440)

## 1. Approval

- [ ] 1.1 Owner approves `proposal.md` and `design.md` (D1–D3) by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. This change is approved by the owner, not a judge: it edits gate files (`.github/workflows/ci.yml`, `.github/workflows/merge-check.yml`).
  Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 Before editing, prove the D1 `retry` function under `bash --noprofile --norc -eo pipefail` (the runner's `run` shell): a command that fails twice then succeeds exits 0 after three tries with two `::warning::` lines; a command that always fails exits non-zero after three tries; a passing command runs once; a `VAR=value retry cmd` call passes `VAR` to `cmd`. Pauses shortened for the probe only. Acceptance: script and output quoted in a PR comment.
- [ ] 2.2 In `.github/workflows/ci.yml:36-40` and `:130-136` and `.github/workflows/merge-check.yml:54-57` and `:101-104`, define `retry` (D1, D2) at the top of each step and run every `go install` through it, keeping each step's `GOTOOLCHAIN` and `GOBIN` settings and leaving the `npm install --global` line unwrapped (D3). Acceptance: `grep -n 'go install' .github/workflows/ci.yml .github/workflows/merge-check.yml` shows only `retry` forms (seven lines).
- [ ] 2.3 Tighten the contract tests (D3): `isToolInstallStep` (`test/contract/validate_task_contract_test.go:62-77`) accepts the `retry() {` definition line, `retry go install ` with or without leading `VAR=value` assignments (`GOTOOLCHAIN=auto retry go install` at `ci.yml:40`, `GOBIN="$RUNNER_TEMP" retry go install` in `merge-check.yml`), and `npm install `, and no bare `go install`; `test/contract/workflow_gate_test.go:159` expects the retried Merge check install line. Add a sensitivity case to each test (a fixture with a bare `go install` fails it), citing `openspec/specs/repository-governance/spec.md` Requirements the tests already cite. Acceptance: `go test ./test/contract/ -run 'TestValidateTaskMirrorsRepositoryCI|TestMergeCheckWorkflow|TestCIWorkflowGate'` passes; `task mutate:check` on `isToolInstallStep` re-accepting `go install ` reports `detection`.

## 3. Gates, review and archive

- [ ] 3.1 Run `task validate` on a clean tree; once the PR is ready, quote the `Install pinned` step logs of `Repository CI` and `Merge check` at the head (installs succeed through `retry`). Acceptance: both quoted in the PR's `Review request`; request a cross-agent `go-reviewer` review (workflow and Go test changes make this a code PR, protocol § 4).
- [ ] 3.2 After the approving review record, archive this change (`openspec archive retry-ci-go-install`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
