# Tasks: native tasks (#533)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

Docker stacks and `task validate` wait while another session on this host runs one. No real-model run is part of this change.

## 1. Approval

- [ ] 1.1 `proposal.md`, `design.md` (D1 to D9) and the five spec deltas are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval
- [ ] 1.2 Merge `main` once #537 and #538 are in it. Acceptance: #531's design as merged still fits D1 and D9, which were checked at `560e06e6` (PR #537 in review); the two deltas that build on #531 (`sign-in`, `work-entities`) still match the living specs word for word outside this change's edits. Hold: BLOCKED #537 and #538 are not merged

## 2. Backend

Each task writes its failing tests first, and `task mutate:check` reports `detection` for each condition it names.

- [ ] 2.1 `vocab/work.go`: the type `work.comment` and the ten names (D2-A, D3-A, D9-A). Premise: `vocab/work.go:41-63` has none of them; `work_programs_test.go` holds the reference programs, whose check has no branch on the program. Acceptance: both scenarios of *declared at boot*, *Standard and local terms*, and *Changes and comments have one stored form*; the check finds an amount recorded outside `work.cost.`.
- [ ] 2.2 `workgraph`: the task's builder, its contract on `*.*.semteams.work.item.*` without `work.cost.` names, and the change record in the same write (D1-A, D3-A, D4-A, D5-A). Premise: #531's `restate` retries after a conflict, which a task must not do; its contracts already hold the message type `work.item.v1`. Acceptance, on real NATS: every scenario of the first three Requirements of `native-tasks` except the export; an oversized save is refused before it is sent. *Many edits before a status change* fills one task through the same code as the routes, once with edits of a long list and once with the largest title and description that fit, and then stores 500 status changes of the size that the probe used, each read back. *The last reopen* uses long valid task and person IDs, and a description that fills the task to 512 KiB before the status changes. Mutants: the revision, the record on a save without changes, the limit for other edits, the larger limit for status, the room kept for Done after a reopen, the longest person ID in that room, the test that a save changes the status alone, the added and removed entries of a list, the state from the status, the old value in a record.
- [ ] 2.3 `signin`: the task routes need a session, and the handler gets the person's roles (D6-A). Premise: `signin/access.go:22-41`, `:84-87`; an unlisted route needs admin and must keep doing so. Acceptance: the scenario *The task routes*; a new unlisted path under `/work-graph/` still needs admin. Mutant: the fallback to admin.
- [ ] 2.4 `workgraph` routes: list, read, create and change, with the roles by program, hidden links, `owner/repo#number`, and tasks outside the portfolio (D1-A, D6-A). Premise: the prefix read `graph.ingest.query.prefix` pages through stored entities, and a page is short when NATS's message limit is reached. Acceptance: every scenario of the fourth Requirement except the page; a list over several pages is complete, and a failed page fails the list. Mutants: the role before the change, the role after it, the read role on a link's end.
- [ ] 2.5 #531's link route refuses a link that starts at a task. Acceptance: the scenario *A link that starts at a task*.
- [ ] 2.6 GitHub handles: their contract on `work.person` with its own source, the routes under `/work-graph/`, and the assignees in #531's GraphQL read and refresh (D9-A). Premise: #531 already treats a short list of blockers as `partial`; `signin/person.go:91-102` names three predicates and one source, so a start leaves others alone. Acceptance, on real NATS with a stand-in GitHub: every scenario of the last Requirement of `native-tasks` except the page. Mutants: the comparison without capitals, the match of two people, setting for somebody else, clearing by someone who is no admin, the raw names of unmatched assignees, the kept assignees of a short list.
- [ ] 2.7 #532's restore and export tests include tasks with history. Acceptance: the scenario *Backup, restore and export*.

## 3. Work page

- [ ] 3.1 `GET /api/work/tasks` and `/api/work/tasks/{id}` read the backend as the caller (D7-A). Premise: `hooks.server.ts` checks the session before any `/api/*` route. Acceptance: a failed or malformed answer is `failed` with its reason; *A write to the work API*.
- [ ] 3.2 One table and one board for each project, with both kinds (D7-A). Premise: `PortfolioSections.svelte` draws one for each repository; a repository may be in two projects, and items sort last without a value. Acceptance: *A project with both*, *One source fails*; the `work-board` journey passes with its selectors updated.
- [ ] 3.3 The task panel: show with its parent and sub-items, create, edit, complete (which sends the status alone), history of every field, and the refusal of a stale save. The description is shown through `renderMarkdown`. Acceptance: *Sub-items*, checked in both parents' panels before and after the move; *Only a task can be edited*, *Two edits at once*, *The graph does not answer*, *The read role*, *Keyboard and screen reader*.
- [ ] 3.4 The handle in `PersonMenu.svelte`, where an admin on all programs also sees who has one and can clear it, people in place of matched assignees, the filter for the signed-in person's work, and the section for tasks outside the portfolio. Opening a task clears the item that Chat is about, because a run can name only a GitHub issue. Acceptance: *Assigned to me*, *A project that left the portfolio*, *An issue without an assignee*, and the page parts of the other handle scenarios.
- [ ] 3.5 One Playwright journey on the mock-LLM stack: create a task, assign it, complete it, reload, and read its history. Acceptance: it passes on a fresh stack, and the stored entity holds the same.

## 4. Documents

- [ ] 4.1 `docs/getting-started.md`: tasks, roles by program, GitHub handles, a deployment without GitHub, and what agents can read. `docs/backup.md`: the export holds history. `docs/demo-mvp-claims.md`: Work is no longer read-only for tasks.

## 5. Gates, review and archive

- [ ] 5.1 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [ ] 5.2 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
- [ ] 5.3 In one documents-only commit, archive this change with every task ticked, and correct the Purpose of `observable-work`, which says that the lens asserts no write path. Acceptance: `task spec:check` and `task test:spec` pass.
