# Design: native tasks (#533)

## Context

SemTeams read at `f0dc6500`, #531 as built at `560e06e6`, #532 at `f9bf50a4`, SemEngine at the pin `v0.1.0-beta.1` (`SE/`).

- **Names that exist:** `cmd/semteams/vocab/work.go:41-63` has state, status, priority, both dates, money, parent, blocked-by and assigned-to. It has no name for a
  description, a change, a comment or a handle. An undeclared name is refused.
- **One version, one revision:** SemEngine keeps no past version (`SE/graph/kvcatalog/kvcatalog.go`, `entityStates.History = 1`). A reconcile replaces one source's
  statements of a named group, and is refused when the entity has changed since (`canonical_mutations.go`, `handleCanonicalReconcile`).
- **#531:** a link is its maker's own statement, which only the maker can remove (its D5), and its route accepts any item. Its refresh asks GitHub's GraphQL for every
  issue each ten minutes, with parent and blockers, and replaces only its own statements. It leaves assignees to #533.
- **People:** each start writes title, authority and kind under the source `semteams-sign-in` (`signin/person.go:22-27`, `:128-154`). The sign-in file gives roles on
  all programs or a named one (`signin/settings.go:69-72`). Every backend route needs one on all programs (`signin/access.go:84-87`); the UI server hides the rest.
- **Work page:** one table or board for each repository inside its project (`PortfolioSections.svelte`), read live from GitHub. A project may have no repositories.
  **Agents:** `query_entity` returns the whole entity (`executors/graph_query.go:220-262`).

**Probe, 2027-01-02** (`go test -overlay`, real NATS, nothing committed; other tests ran on the host):

| Question | Result |
|---|---|
| A new status and its change record in one reconcile | Stored together; a second save from the old revision is refused and stores nothing |
| How many change records fit | 2,250 did; the write failed at 2,500 (1.06 MB, 424 bytes each, NATS's message limit), as "commit unknown" |
| Reading 1,000 tasks with 2,000 characters and 10 records each | 129 ms in 10 pages with the prefix read |
| The scan behind Runs, 1,640 issues, then with those tasks | 180 ms, then 305 ms |

**Framework alignment** (`cmd/semteams/tools/README.md`): SemEngine has no task or history primitive. This is product data on its mutation client, with no new tool, bucket
or stream. History drives nothing, so it does not compete with SemEngine #24.

## Goals / Non-Goals
Daily use without a second tool, and a stored form that later steps add to. Non-goals are in the proposal.

## Decisions

### D1. What a task is
- **A (recommended): a `work.item` with authority `native` and kind `semteams`,** ID `<org>.<platform>.semteams.work.item.<uuid>`. The browser makes the UUID, so
  sending a create again after a lost answer makes no second task. All values, links included, belong to the one source `semteams-work`, so any writer can correct them.
  A task has one or more projects, at most one parent and one assignee. Ends of `parent` and `blocked-by` are stored items, GitHub issues included, given as an ID or as
  `owner/repo#number`. Two matches for one number are refused. Its message type is #531's `work.item.v1`, which #531's route needs at a link's end.
- **B: links through #531's route.** Only its maker could remove a wrong blocker. **Adopter seam:** that route refuses a link from a task; the task route, a GitHub item.

### D2. What is stored now, and what gets a screen
| #492 names | Stored as | Written and shown in this change |
|---|---|---|
| Title, description, projects, links, assignee, status, priority, dates | `dc.terms.title`, new `work.item.body` (Markdown), and the names of #490 | Yes |
| Who changed what | new `work.item.change` (D3) | Yes |
| Comments | new type `work.comment`, one entity each: `work.comment.on`, `.author`, `.text`, `.posted-at`, `.edited-at` | No: shape and fixture only |
| Money | the `work.cost.` names of #490, and new `work.cost.change` in the form of D3 | No: the contract has none, so a write is refused |
| Roles per project | nothing: roles stay out of the graph (`sign-in`) | Per program (D6) |
| "My tasks" | `work.relation.assigned-to`, and new `work.item.assignee` and `work.person.github-handle` (D9) | Yes |

- **A (recommended): this table.** A comment is its own entity, so posting one never makes an open edit fail, and GitHub issues could have them too. Cost changes have
  their own name under `work.cost.`, so one filter hides amounts and their history. **B: names only when their writer comes.** The owner ruled for the complete shape.
- **Left out, and why adding it later is cheap.** Each is a new optional name that old tasks lack, and no stored value changes: labels, effort, order on a board,
  attachments, reminders and repeats. Several assignees: the link may repeat already. An amount for each payment: a new entity type beside the totals (#490 D4). A run
  started for a task: a name on new runs. **Not cheap, so decided here:** the words for status and priority (D4), history (D3), and a description's old text, which is lost.
- **Adopter seam:** the first writer of a cost builds the filter of `work-vocabulary` first, and records changes in `work.cost.change` only.

### D3. Change history
- **A (recommended): one statement on the task for each save of any field** (third ruling), in the same write as the new values. It is a JSON text: `at`, `by` (the
  person's entity ID) and `set`, a list of `field` with `from` and `to`, with `added` and `removed` for a list (projects, blockers), or alone for a description. The first
  says `created`. So one more blocker costs one ID, however long the list is. **Room for status:** size is that of the encoded write. A create, or a save that changes
  another field, also with the status, is refused over 512 KiB. A save of the status alone may use up to 768 KiB, below NATS's limit. One that leaves the task open is
  accepted only if one later save to Done, with its record, still fits for any permitted writer (a person ID has at most 256 bytes, `SE/pkg/types/entity_id.go:13`), and else
  refused before writing. How many fit depends on their encoded size. A shorter description makes room. The button to complete a task sends the status alone.
- **B: an entity for each change.** No limit, but two writes: a failure between them loses a change or records a false one. **C: a separate bucket or stream.** The same
  gap, and near the journal that ADR-061 forbids. **D: status only.** The owner ruled against it. **Adopter seam:** the records say when a task was created or closed, and
  the export of #532 writes every statement, so it holds them.

### D4. Status and priority
- **A (recommended): the fixed words of the proposal, stored as text,** with `work.item.state` set by the server: `closed` for Done and Cancelled, else `open`. The
  first three are the board's words today (`ui/src/lib/server/work/columns.ts:6`). Cancelled keeps dropped work out of "done". Renaming a word later rewrites tasks.
- **B: words set by the operator.** That is a custom field, which #492 leaves out. **Adopter seam:** count open work by `state`, never by status.

### D5. Two people at once
- **A (recommended): each change names the revision it was made from and only the fields it changes.** If the task has moved on, the answer is 409 with the current
  task. A request whose values are all stored already succeeds and adds no record. **B: merge different fields silently.** Someone could then close a task without
  seeing that its text changed. **C: last save wins,** which #533 rules out. **Adopter seam:** an unclear answer says so, and sending the same request again is safe.

### D6. Who may write
- **A (recommended): a role on each program of the task's projects.** To read: one of them. To write: all of them, before and after the change. The task routes need a
  session, and the handler checks the role; any other unlisted route still needs admin. A task that a person may not read answers as missing, and a linked item they may
  not read shows as hidden. Assignees are listed people who may read the task.
- **B: also a role on a project, now.** It needs the same check plus hidden projects on the whole page, for two operators who both see everything. One function gives
  the role on a project, so B later is one key in the sign-in file. **C: the write role on all programs,** as for #531's links: a person on one program could do
  nothing. **Adopter seam:** a task whose projects all left the portfolio, or got a new ID there, is shown apart to people with a role on all programs.

### D7. The Work page
- **A (recommended): one table and one board for each project.** Columns are those of its repositories, in order, then any status of a task that no column has, ignoring
  capitals; Cancelled only when used. Notices about a failed read stay per source. The browser reads `GET /api/work/tasks` and writes to the backend's
  `/work-graph/tasks`; the handle routes are under `/work-graph/` too, which #531 routes in the proxies. Cards are not dragged. **B: a section for tasks beside the repositories.** Smaller, but #533 asks for the same
  table and board.
- **Adopter seam:** a deployment without GitHub needs a portfolio with projects, `WORK_SOURCE=github`, and no token.

### D8. Agents
- **A (recommended): agents read tasks as they read issues.** **B: hide descriptions.** Agents could then not help with a task. **Adopter seam:** the cost filter will
  cover cost fields only, never an amount that someone typed as text.

### D9. Who a GitHub assignee is
- **A (recommended): the handle is the person's own statement, compared without capitals.** `work.person.github-handle` has its own source and contract, so a start
  keeps it. Only the person sets their own; an admin on all programs may clear anyone's, as when its holder left. #531's query also asks for `assignees`, which lists
  GitHub's agents too (read on a public issue). Each refresh stores every login as given in `work.item.assignee`, and adds `assigned-to` for each that matches one
  stored person. So a handle added later matches at the next refresh, and a cleared or renamed one stops matching. The page applies the same rule to what it reads live.
  A handle that someone else has is refused; if two are stored anyway, it matches nobody.
- **B: look up GitHub's numeric account ID when a handle is saved.** It survives a rename, but needs GitHub to answer. It can be added beside A later. **C: handles in
  the sign-in file.** The owner asked for a field that people fill in. **Adopter seam:** a typed handle is a claim. Never use it to sign in, to give a role, or as
  `core.identity.alias`. An item with only `work.item.assignee` is assigned to someone outside SemTeams, not unassigned.

## Risks / Trade-offs

- **Declared cost:** by the probe, 1,000 tasks add about 125 ms to each scan behind Runs, on top of #531's. Parents can form a circle, as in #531; the page shows one
  level up and down.

## Migration Plan

None. After a revert, tasks stay stored and the page no longer shows them.

## Open Questions

None.
