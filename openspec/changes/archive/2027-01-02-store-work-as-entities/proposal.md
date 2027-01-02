# Store GitHub issues, projects and programs as entities, with links people make

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:3f93023c76a8

Track: `design`. It adds a capability (`work-entities`), changes a Requirement in `work-vocabulary` and in `sign-in`, and touches
the boot path. Closes #531 (PR #537), part of #492. It changes no gate file (protocol § 2 *Gate files*), and `tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **SemTeams copies every issue of your portfolio's repositories into its graph,** open and closed, and refreshes the copy every
  ten minutes. A new issue can be linked once the next refresh has read it. Pull requests are not copied. More stored issues make
  the Runs page read more slowly: measured as fine for your 1,635, and expected to fall behind near 10,000 (D1).
- **This needs a GitHub token on the server.** Without one, programs and projects are stored and issues are not, and the
  status answer says why. GitHub's limit for reads without a token is too low for this (D1).
- **A renamed repository keeps its issues and their links.** Until you put the new name in the portfolio document, the refresh stops
  for that repository and says so. Then the same entries get the new name. Changing the ID of a program or project in that document
  makes a new entry (D2).
- **Nothing is ever removed from the copy.** An issue deleted on GitHub, or a repository you take out of the portfolio, stays as
  it was last seen (D3).
- **The copy holds the title, the address, open or closed, the projects, and the parent and blockers set on GitHub.** Assignee comes
  with #533; board status and priority come later. The Work page still reads those from GitHub, as today (D4).
- **A parent or blocker outside your portfolio is kept as a bare ID,** without a title, so "blocked" is never lost. Taken off on
  GitHub, it goes from the copy too, unless a person also made that link. None of your 1,635 issues has either today (D8).
- **People with the write role on all programs can add three links to an issue:** it also belongs to another project, it is part of
  a larger issue, or another issue blocks it, across repositories too. The link keeps the person and the time. Only that person can
  take it back. Links to goals and documents come with the steps that store those (D5).
- **There is no screen for links yet.** They are made through an address on the backend, also open through the proxy, with IDs looked
  up first. Until #532, links are lost if the graph is lost; the copied issues come back by themselves with the same IDs (D5).
- **Programs and projects have no web address,** because they come from a file on the server. The rule from #490 that every
  copied entry has one is relaxed for them (D6).
- **Agents can read the copied titles and addresses,** as they can already read whole issues. The graph page shows
  them too, when there are few runs. No cost is stored (D7).

## Why

Goals, documents and costs need an entry to link to, and there is none: the Work page reads GitHub live, and only a run names an
issue. #490 declared the names, and since `f0dc6500` sign-in writes people. Nothing writes an item, a project or a program.

## What changes

- `cmd/semteams/workgraph/`, new: the refresh, the links and their routes.
- `cmd/semteams/tools/githubread/`: one more read, of all issues of a repository with their parent and blockers, page by page.
- `cmd/semteams/main.go`: starts the refresh after the services and stops it before them.
- `cmd/semteams/signin/access.go`: the roles of the new routes. The three Caddyfiles: one route, after #534 has merged.
- `cmd/semteams/vocab/work.go`: the description of the address field. `docs/getting-started.md`: a short section.
- Review: a cross-agent review in the `go-reviewer` and `svelte-reviewer` lanes, the second for the Caddyfiles in `ui/`.

## Non-goals

- Creating or editing tasks (#533), goals (#488), documents, backup (#532), and any write to GitHub.
- Moving the Work page onto the stored copy.
- Webhooks, other forges, and starting agents from a change in an issue (ADR-064 keeps those for later).
- SemEngine's alias lookup. It is not running in SemTeams, and this change does not need it.
