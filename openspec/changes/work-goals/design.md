# Design: goals that work serves (#488)

## Context

SemTeams read at `30822be8`, #531 as built at `560e06e6`, #533's approved design at `9fbd3c6c`, SemEngine at the pin `v0.1.0-beta.1`.

- **Names that exist:** `work.goal`, `work.relation.serves` ("program, project or item to a goal it serves") and `work.relation.parent` (also "goal to the goal above it"),
  `cmd/semteams/vocab/work.go`. Nothing writes the first two. A goal's state, description and history have no name. #490's reference programs write goals as `native`.
- **Programs and projects** come from the portfolio document, which the backend reads once at boot (`cmd/semteams/product_tools.go`, `portfolio.LoadFile`). #531 stores them, and
  its people's links start at an item only and can be removed only by their maker (`workgraph/links.go`, `relations`, `remove`).
- **#531's refresh** reads every issue each ten minutes and keeps a state for the document and each repository (`workgraph/observe.go`, `Status`). It removes nothing: a
  deleted issue, or one of a repository that left the portfolio, stays as last seen, perhaps open.
- **#533** stores a task under the one source `semteams-work`, with a change record in the same write, size limits, revisions, and a check of the person's role by program.
- **The Work page** has two views in the URL (`ui/src/routes/work/+page.svelte`) and reads at most 100 issues of a repository live (`githubSource.ts:30`).
- **GitHub milestones and labels,** which #488 asks to try first: GraphQL's `Issue.milestone` is one value, not a list (schema read 2027-01-02), and a milestone belongs to one
  repository. A goal spans repositories and an item may serve several. A label can repeat, but not on a task, a project or a program, and setting one writes to GitHub.

**Probe, 2027-01-02** (a scratch copy of `560e06e6` on real NATS, nothing committed):

| Question | Result |
|---|---|
| A goal link and its record in one reconcile, on a stored program, project and issue | Stored together on all three; a second write from the old revision is refused |
| #531's refresh afterwards, with a changed issue title | New title stored, link and record untouched |
| Reading 1,640 issues with the prefix read | 5 pages, 4.6 MB, 43 to 86 ms |

**Framework alignment** (`cmd/semteams/tools/README.md`): SemEngine has no goal or coverage primitive. This is product data on its mutation client and prefix read, with one payload
type and no new tool, bucket, stream or rule. The findings are computed on request and never stored, so nothing can go stale or compete with SemEngine #24.

## Goals / Non-Goals
Explicit links from work to goals, and gaps that are never claimed from an incomplete read. Non-goals are in the proposal.

## Decisions

### D1. Where a goal is written
- **A (recommended): in SemTeams, as a native entity, made and edited on the Work page.** Cost: a form and two write routes, built from #533's. #532's backup holds goals.
- **B: in the portfolio document, as #488 says.** Programs and projects would name their goals there, and git can keep the history if the operator keeps the file in it. But an edit
  needs the server's file system and a restart, SemTeams cannot say who made it, and a goal taken out of the file stays in the graph. A task has a generated ID, so its links
  cannot sensibly be in a file: links would then live in two places. Forecloses nothing: A could be added later.
- **C: a GitHub milestone or label is the goal.** See Context: it cannot express several goals, several repositories, or a task.
- **Adopter seam:** do nothing, and there are no goals and no findings. A goal is not in the portfolio document, and a restore of #532 brings it back.

### D2. What a goal is
- **A (recommended): a `work.goal` with authority `native` and kind `semteams`,** ID `<org>.<platform>.semteams.work.goal.<uuid>`, the UUID from the browser, so a repeated create
  makes no second goal. Values: `dc.terms.title`, new `work.goal.body` (Markdown), new `work.goal.state` (`open`, `reached`, `dropped`), at most one `work.relation.parent`, and new
  `work.goal.change` in #533's record form. Saves follow #533's D3 and D5: same write, same limits, a named revision. The larger limit is for a save of the state alone, so an open
  goal can always be closed. A parent that would close a circle is refused; two saves at once can still make one, so readers remember where they were.
- **Left out, and why adding it later is cheap:** a due day and an owner are new optional names that old goals lack. History is not cheap to add later, so it is here.
- **B: reuse `work.item.state`, `.status` and `.change`.** No new names, but a count of open items by state would count goals, and `closed` cannot say reached or dropped.
- **Adopter seam:** agents read goals with the graph tools, like tasks. `reached` is a person's word, never derived from the work.

### D3. Who states that work serves a goal
- **A (recommended): one source, `semteams-work`, and a change record in the same write,** on the entity that serves. For a task, `goals` is a field of #533's form and route,
  recorded in `work.item.change`. For a GitHub issue, a project and a program, `POST` and `DELETE /work-graph/goal-links` take `from` and `goal`, and the record is the new
  `work.relation.change`. `from` is an entity ID or `owner/repo#number`. Adding or removing one link keeps the others, so it names no revision: it reads again after a conflict.
  A repeat succeeds and adds no record. A write over #533's 512 KiB is refused.
- **B: #531's link route, with `serves` added.** Least code. But only its maker could remove a link, so one made by someone who left would hide a gap for ever, and a removal leaves
  no trace. **C: the goal lists what serves it.** One record for everything, but it turns #490's declared direction round, and a goal would fill up with links.
- **Adopter seam:** #531's route still refuses `serves`. `work.relation.change` records goal links only; #531's own links do not write it.

### D4. What counts as work for a goal
- **A (recommended): inherited.** An item serves a goal by its own link, or through its parent items, its projects, their programs, or a goal below that is open. A closed goal passes
  nothing up. For each open goal:
  - **No open work:** no open item serves it.
  - **All waiting:** some open item that serves it has an open blocker, and every other one has open sub-items. So an epic does not hide that all its parts are blocked.
  - And **no goal:** an open item that serves no open goal. Without an open goal there is nothing to report.
- A blocker that is closed does not count. One that is not stored, or not in the portfolio now, may be open: if the finding depends on it, the answer is unknown.
- **B: only direct links.** Every one of hundreds of issues would need its own link, or be reported. **C: the board's status or a `blocked` label.** The copy has neither (#531 D4).
- **Adopter seam:** linking a program covers all its work, and then "no goal" is silent for it. To see gaps inside a program, link its projects or items.

### D5. When a gap is certain
- **A (recommended): computed in the backend on each `GET /work-graph/goals`, from the stored entities.** Only entities of the present portfolio count: a project or program in the
  document, an issue that the last complete read of its repository listed (the refresh keeps those IDs in memory), and every task. So a deleted issue does not count as open work.
- Evidence from a repository that is not `complete` is not certain. A goal with one certain open item has no "no open work" gap, and one with a certain open item that is free has
  no "all waiting" gap. Otherwise, while the document or any repository is not `complete`, the gap is `unknown` with the sources and reasons: a sub-item can be in any
  repository. An item is listed under "no goal" only when its repository and those of the items above it are complete.
- A graph read that fails or stops early fails the whole answer. Cost: each opening of the view reads every item, under 0.1 s by the probe, more with long tasks (#533: 129 ms for 1,000).
- **B: compute in the UI server from the live reads.** Current to the second, but it has 100 issues of a repository and no links. **C: store findings by a rule.** They would need
  a writer, a clean-up and a repair, for an answer that takes a tenth of a second.
- **Adopter seam:** a token that cannot read one repository keeps every absent gap `unknown`. The notice names it. After a start, all is `unknown` until the first pass ends.

### D6. Who may see and change goals
- **A (recommended): the read or write role on all programs, in the table of `signin/access.go`.** A goal spans programs, and "no open work" is a statement about all of them.
  In the task form a person needs to be able to read goals to change the field. Someone who may not read them sees that the task serves a hidden goal, and a save keeps it.
- **B: show each person the goals of their programs.** It needs a rule for goals that nothing serves yet, and findings that say "in what you may see". Both operators see everything now.
  Roles are not in the graph, so B later changes no stored goal. **Adopter seam:** a missing entry in the table means admin, so a forgotten route is closed, not open.

### D7. The page
- **A (recommended): `?view=goals`, a third view.** A nested list of goals, each with its state, the number of open items and its gap; then "Open work without a goal" by project, closed
  lists with a count; `?goal=<id>` opens a panel beside it, with the form, what serves it, and its history. Programs and projects are linked there, an issue in its own panel, a task in its
  form. The browser reads `GET /api/work/goals` and writes to `/work-graph/`, which #531 routes in the proxies. The baton filter does not apply and is not shown.
- **B: a block above the board.** Always in sight, but it pushes the work down on every visit. **C: group the table by goal.** An item with two goals would be there twice, and a goal
  without work would have no rows, which is the gap to show.
- **Adopter seam:** a listed issue opens in the same panel as from the board, also when the table does not hold it.

## Risks / Trade-offs

- **Declared cost:** a new goal and its first link are two saves. In between, the page says that the goal has no work, which is true.
- The finding and the live table can disagree for up to ten minutes. The view shows the time of the oldest complete read.

## Migration Plan

None. After a revert, goals and links stay stored and the page no longer shows them. A reconcile replaces only the names of its own group, so a task saved by the older code keeps
its goals.

## Open Questions

- **D1 needs an owner ruling,** asked in chat on 2027-01-02 and not answered yet, because #488 says the opposite. **Recommended: A.** With B, the document gets goals with IDs, D2 loses the
  form, routes and history, programs and projects get their links from the document, and D3 to D7 stay for issues and tasks. That is a new digest.
