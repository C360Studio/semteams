# Tasks: run the chat lookup commands (#522)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

## 1. Approval

- [ ] 1.1 `proposal.md` and the spec delta are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 Failing tests first in `ui/src/lib/components/layout/ChatBar.test.ts`: `/loop`, `/loop <id>`, `/loops` and `/help`, each with a Work item open, with an artifact attached and with neither, send exactly the command and show the reply's text; the artifact stays attached; the answer goes away when closed and on the next send; a refusal shows on the error line; `/status`, `/research` and `/optimize` keep the Work item line. Acceptance: the lookup cases fail before 2.2 and pass after it.
- [ ] 2.2 Implement in `ui/src/lib/components/layout/ChatBar.svelte`. Acceptance: 2.1 passes, and three mutations of the component each fail a test (`cp` and SHA-256 restore): the Work item line put back in front of a lookup, the artifact put back after one, and the answer discarded.
- [ ] 2.3 Add a browser test to `ui/e2e/agentic/work-board.spec.ts`: with a Work item open, `/help` and `/loops` show the backend's answer and the loop list is unchanged. Acceptance: it passes on a fresh mock-LLM stack.

## 3. Gates, review and archive

- [ ] 3.1 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [ ] 3.2 After the approving `svelte-reviewer` record, archive this change in one documents-only commit that ticks every task. Acceptance: `task spec:check` and `task test:spec` pass.
