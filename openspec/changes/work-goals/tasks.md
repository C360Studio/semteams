# Tasks: goals that work serves (#488)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

Docker stacks and `task validate` wait while another session on this host runs one. No real-model run is part of this change.

## 1. Approval

- [ ] 1.1 `proposal.md`, `design.md` (D1 to D7) and the four spec deltas are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval
- [ ] 1.2 Merge `main` once #537, #538 and #539 are in it. Acceptance: #531 and #533 as merged still fit D2, D3 and D5, which were checked at `560e06e6` and against the design at `9fbd3c6c`; the deltas of `sign-in`, `observable-work` and `work-vocabulary`, which build on those of #533, match the living specs word for word outside this change's edits. Hold: BLOCKED #537, #538 and #539 are not merged

## 2. Backend

Each task writes its failing tests first, and `task mutate:check` reports `detection` for each condition it names.

- [ ] 2.1 `vocab/work.go`: the four names (D2-A, D3-A). Premise: it has `work.goal`, `work.relation.serves` and `work.relation.parent`, and no name for a goal's state, text or history. Acceptance: *The declared names* and *Standard and local terms*; the reference programs carry a goal's state and history and a changed link, with no branch on the program.
- [ ] 2.2 `workgraph`: the goal's payload type, contract on `*.*.semteams.work.goal.*`, create and change, through #533's code for records, size and revision (D2-A). Premise: `graph-ingest` creates an entity only of a registered type; the payload registry test lists them. Acceptance, on real NATS: every scenario of the first two Requirements of `work-goals`, and #532's restore and export tests with a goal in them. Mutants: the circle check, the revision, the larger limit for the state alone, the record on a save without changes.
- [ ] 2.3 `workgraph`: goal links on an issue, a project and a program, and the field `goals` of a task (D3-A). Premise: the probe in `design.md`; #531's `restate` keeps the first time of a statement that stays and reads again after a conflict. Acceptance, on real NATS: every scenario of the third Requirement. Mutants: the stored type of each end, the record of a removal, the repeat, the kept links of other goals.
- [ ] 2.4 `workgraph/observe.go`: each repository keeps the IDs that its last complete read listed (D5-A). Premise: `observeRepository` sees every issue of a pass and keeps none. Acceptance: *Work that is gone*; a pass that fails part of the way leaves the IDs of the last complete one. Mutant: taking the IDs of a partial pass.
- [ ] 2.5 The findings, as one function from entities and source states to the answer, with a table test whose expected results are written by hand (D4-A, D5-A). Acceptance: every scenario of the fourth, fifth and sixth Requirement except the failed graph read. Mutants: each way of inheriting, the closed goal between, the sub-items in the waiting rule, the closed blocker, the unknown blocker, the completeness check of each gap, the guard against each circle.
- [ ] 2.6 The routes, the read of all pages, and the roles (D5-A, D6-A). Premise: `signin/access.go` `routeRoles`; a route that is not there needs admin; a prefix page is short when NATS's message limit is reached. Acceptance: *The graph stops part of the way*, *The graph does not answer*, *A role on one program*, *The read role*, and *Which role a route needs*; a list over several pages is complete. Measure the read with 1,640 issues and 1,000 tasks, and record it in the pull request.

## 3. Work page

- [ ] 3.1 `GET /api/work/goals` reads the backend as the caller (D7-A). Acceptance: a failed or malformed answer is `failed` with its reason; *A write to the work API*.
- [ ] 3.2 The Goals view: nested goals with state, count and gaps, work without a goal by project, and the notice about sources that were not read (D7-A). Premise: `ui/src/routes/work/+page.svelte` has two views and keeps them in the URL. Acceptance: *No goals*, *One repository fails* and *The graph stops part of the way* as far as they are about the page; *A circle that two saves made*.
- [ ] 3.3 The goal panel: form, state, history, and the programs, projects and items that serve it, with adding a program or project and removing any link. It uses #533's form, history and conflict parts. Acceptance: *Two edits at once*, *The read role*, *Keyboard and screen reader*.
- [ ] 3.4 Goals on an opened issue, and in the task form. Acceptance: *From a gap to the work*, *A goal through a project*, and the page part of *A role on one program*.
- [ ] 3.5 One Playwright journey on the mock-LLM stack: create a goal, see that it has no work, link a project to it, and see the gap go. Acceptance: it passes on a fresh stack, and the stored entities hold the same.

## 4. Documents

- [ ] 4.1 `docs/getting-started.md`: goals, what inherits, the three gaps, when one is unknown, and the roles. `docs/demo-mvp-claims.md`: what Work shows about goals.

## 5. Gates, review and archive

- [ ] 5.1 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [ ] 5.2 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
- [ ] 5.3 In one documents-only commit, archive this change with every task ticked. Acceptance: `task spec:check` and `task test:spec` pass.
