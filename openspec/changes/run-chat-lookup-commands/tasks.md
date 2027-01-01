# Tasks: run the chat lookup commands (#522)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

Docker stacks and `task validate` wait while another session on this host runs one.

## 1. Approval

- [x] 1.1 `proposal.md`, `design.md` (D1 to D5) and the spec deltas are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit.

## 2. Dispatch

- [x] 2.1 Failing tests first in `internal/agentic/dispatch/`, through `POST /message` with no channel id. A bare `/loop` shows: the research loop at work when the operator's coordinator loop has finished (premise: `rulefamily/publish_agent.go:232-240` sets no user); the run whose first loop started last, when an older run has the newer loop; an approval-waiting loop; never another user's run, a finished run or the ops observer; and "No active loop" when none is left. A channel with one unfinished loop still shows it, and one with several still answers 409. A bare `/cancel` with no channel match still cancels nothing. An id read from the `/loops` answer is accepted by `/loop <id>` (premise: `commands.go:311`, `loop_admission.go:228`). Acceptance: the new-behavior cases fail before 2.2.
- [x] 2.2 Apply D1-A, D2-A and D3-A in `commands.go` and `http_activity.go`; update `README.md:106-107`, `doc.go:79-80` and the `/loop` help text; move the bare `/loop` case in `cmd/semteams/product_commands_test.go:112` to a named one. Acceptance: 2.1 and the package's tests pass with `-race`, and `task mutate:check` reports `detection` for each of: matching on the loop's own user, ordering by the loop's start instead of the run's, and the shortened id put back.
- [x] 2.3 From round 1 of the review: find the run of an `/optimize` step by its lineage id and the owner of a linked retry through its parent, ordering a retry by its own start (`notes/2.3.md`). Acceptance: `TestBareLoopShowsTheLatestActiveRun` covers both packs' retry steps, an intervening run, another user and another deployment, and `task mutate:check` reports `detection` for the lineage, the deployment check, the parent walk and the retry's own start each removed.
- [x] 2.4 From round 1 of the review: a bare `/loop` reads the sender's channel whether or not `auto_continue` is on, over HTTP and the bus; `/cancel` does not change; the `/loop` help text matches the README. Acceptance: `TestLatestRunFallbackLeavesTheChannelRuleAndCancelAlone` passes for both settings and fails with the setting put back in front of `/loop`.

## 3. Chat bar

- [x] 3.1 Failing tests first in `ui/src/lib/components/layout/ChatBar.test.ts`: `/loop`, `/loop <id>`, `/loops` and `/help`, each with a Work item open, with an artifact attached and with neither, send exactly the command and show the reply's text; the artifact stays attached; the answer goes away when closed and on the next send; a refusal shows on the error line; `/status`, `/research` and `/optimize` keep the Work item line. Acceptance: the lookup cases fail before 3.2.
- [x] 3.2 Apply D4-A and D5-A in `ChatBar.svelte`. Acceptance: 3.1 passes, and three mutations of the component each fail a test (`cp` and SHA-256 restore): the Work item line put back in front of a lookup, the artifact put back after one, and the answer discarded.
- [x] 3.3 Add a browser test to `ui/e2e/agentic/work-board.spec.ts`: with a Work item open, `/help` and `/loops` show the backend's answer and the loop list is unchanged. Acceptance: it passes on a fresh mock-LLM stack.

## 4. Gates, review and archive

- [ ] 4.1 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [ ] 4.2 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
- [ ] 4.3 In one documents-only commit, archive this change with every task ticked. Acceptance: `task spec:check` and `task test:spec` pass.
