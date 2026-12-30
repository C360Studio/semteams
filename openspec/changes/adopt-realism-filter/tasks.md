# Tasks: adopt the realism filter (#501)

## 1. Approval

- [ ] 1.1 The owner approves `proposal.md` and `design.md` (D1 to D6) by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. The owner approves, not a judge (#501, Track). Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 Write the filter into `.agents/protocol.md` § 2 step 3 (`:105-117`) and the `later` sentence into § 1 (`:27`), as `design.md` § Text gives them. Acceptance: `git grep -n 'always filed' -- .agents AGENTS.md` is empty.
- [ ] 2.2 Add the audit bullet to `.agents/contracts/go-reviewer.md` and `svelte-reviewer.md`, and the handoff clause to `go-developer.md` (`:88`), `svelte-developer.md` (`:84`) and `technical-writer.md`. Acceptance: `go test ./test/contract/... -run TestAgentSetup` passes; `.agents/contracts/reviewer.md` is unchanged.
- [ ] 2.3 Replace the defect row in `AGENTS.md` (`:163`) and `.agents/rules-index.md` (`:66`), and shorten the Clarify row in `AGENTS.md`. Acceptance: `task ateam:doctor` passes; `wc -c < AGENTS.md` is under 24,000.

## 3. Gates and archive

- [ ] 3.1 Run the gates on a clean tree. Acceptance: `task ateam:doctor`, `task spec:check` and `task validate` pass, with the output quoted in a PR comment.
- [ ] 3.2 After the approving review record, archive this change in one documents-only commit that ticks every task. Acceptance: `task spec:check` passes.
