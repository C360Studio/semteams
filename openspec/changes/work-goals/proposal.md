# Keep goals in SemTeams, link work to them, and show the gaps on Work

Approved-by:

Track: `design`. It adds a capability (`work-goals`) and changes Requirements in three others. Closes #488 (PR #540), part of #492.
It merges after #531 (PR #537), #532 (PR #538) and #533 (PR #539). It changes no gate file (protocol § 2 *Gate files*), and `tasks.md` names none.

**This departs from the issue in one point.** #488 (2026-12-29) says that goals are declared in the portfolio file and not edited on the
page. That was before tasks could be made and edited in SemTeams. The first decision below asks you to change it.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **You create and edit goals on the Work page, not in the portfolio file.** Both operators can then do it without access to the server or
  a restart, and SemTeams records who changed what. The other option keeps them in the file beside programs and projects: no new form, but
  each change is a file edit and a restart, and links from tasks would still have to be made on the page (D1).
- **A goal has a title, a description, at most one goal above it, and a state: Open, Reached or Dropped.** There is no delete, no
  percentage, no score, no date and no owner. A date or owner can be added later without changing stored goals (D2).
- **Every change of a goal is recorded,** with the person, the time, and the old and new values, as you ruled for tasks (D2).
- **A program, a project, a GitHub issue or a task can serve any number of goals.** Anyone with the write role on all programs can add or
  remove such a link, whoever made it, and the record of both stays. For a task, goals are one more field of its form. Nothing is
  written to GitHub (D3).
- **Work under something that serves a goal serves it too:** the issues and tasks of a project, the projects of a program, the sub-items
  of an item, and the work of a goal below. So you link a project once, not each of its issues (D4).
- **The page reports three gaps, and only for open goals:** a goal with no open work, a goal whose remaining work is all blocked, and
  open work that serves no open goal, listed by project. They are computed by rules, never by a model (D4).
- **A gap is shown as certain only when every repository of the portfolio was read completely.** Otherwise the page says that it cannot
  tell, and names the repository and the reason. One repository that keeps failing keeps that note on the page until you fix it (D5).
- **Gaps can be up to about ten minutes behind GitHub,** because they use the stored copy, which also holds the issues that the table
  leaves out. The page says how old the oldest read is. Changes in SemTeams count at once (D5).
- **Goals need a role on all programs:** read to see them, write to change them. A goal can span programs, so somebody with a role on one
  program only does not see goals yet (D6).
- **Goals are a third view on Work, beside Board and Table.** An opened item shows the goals it serves. Without any goal, the board and
  table are as before (D7).
- **Agents can read goals,** as they can read tasks. They do not create goals, make links or suggest them (D2).

## Why

Goals exist only as prose. An operator cannot see that a goal has stalled, or that people are busy with work that serves none. The
records of #531 and #533 make both a lookup over links.

## What changes

- `cmd/semteams/vocab/work.go`: four names, for the state, description and changes of a goal, and for changes of links.
- `cmd/semteams/workgraph/`: goals, their links, the findings and the routes, beside the code of #531 and #533.
- `cmd/semteams/signin/access.go`: the roles of the new routes.
- `ui/`: a read route, the Goals view with a panel and form, and goals on an item.
- `docs/getting-started.md`, `docs/demo-mvp-claims.md`.
- Review: a cross-agent review in the `go-reviewer` and `svelte-reviewer` lanes.

## Non-goals

- Progress, scoring, targets, goal dates and owners, and a suggestion of which goal an item should serve.
- Goals in the status report (#487), notices about a gap (#489), and goals read from another tool.
- Creating programs or projects on the page, and any write to GitHub.
