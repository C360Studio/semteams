# Design: work items, projects and programs as graph entities (#531)

## Context

SemTeams read at `f0dc6500`; SemEngine at the pin `v0.1.0-beta.1`.
- **Writers today:** only sign-in writes a `work.` entity. `signin/person.go:128-154` reads, then creates or reconciles at the
  revision it read. `main.go:186-205` runs it after `StartAll`, and a failure stops the boot.
- **GitHub reads today:** `/work` reads live in the UI server, at most 100 issues (`ui/src/lib/server/work/githubSource.ts:30`).
  `github_read` reads one page, newest first, and follows no next page (`tools/githubread/client.go:221-266`).
- **Portfolio:** `portfolio.LoadFile` runs at boot when `SEMTEAMS_PORTFOLIO_PATH` is set (`product_tools.go:834-846`); an invalid
  document stops the boot. IDs are any non-empty text. One repository may be in several projects.
- **Replace by source:** a reconcile replaces only the statements of its own source for the named predicates, and an empty set
  clears them (SemEngine `processor/graph-ingest/entity_writes.go:403-418`). It is refused when the entity changed since the
  read. `Create` needs a registered message type (`canonical_mutations.go:135-152`).
- **Aliases:** the responder is in SemEngine's `processor/graph-index/query.go:39`. `internal/runtimecatalog/components.go:78-97`
  does not register that component, and neither bootstrap enables it.
- **Graph reads scan:** `GET /graph/triples` reads every entity on each call, with a 10 s limit (SemEngine
  `service/graph_triples_http.go:32-43`, `:190-250`). Runs polls it every 2.5 s with six calls and one more per run
  (`ui/src/lib/stores/runStatus.svelte.ts:25`, `:210-240`).
- **Product routes** are served from middleware, the only hook SemEngine gives (`chainpause/middleware.go:16-38`).

**Probe, 2027-01-02** (`go test -overlay`, real NATS, nothing committed), with entities of this design's shape:

| Entities | One scan | 12 scans at once |
|---|---|---|
| 360 | 42 ms | 91 ms |
| 1,640 | 190 ms | 405 ms |
| 5,000 | 579 ms | 1.2 s |

The C360 portfolio has 1,634 issues. Creating 1,640 entities took 0.6 s and reading each once 0.6 s. Two people's links and the
refresh's own statements on one item did not replace each other. The nine GitHub pages of 100 that I read were 646 to 793 KB.

**Framework alignment** (`cmd/semteams/tools/README.md`): SemEngine has no GitHub input, and ADR-064 leaves the source adapter to
SemTeams. This uses the existing mutation client and payload registry, and adds three payload types and no tool, bucket or stream.

## Goals / Non-Goals

Goals: one entity for one thing, links that survive a refresh, and a reader that can tell "none" from "not read".

## Decisions

### D1. Who reads GitHub, and when

- **A (recommended): a loop in the backend.** It starts after `StartAll`, makes a pass at once and then ten minutes after each pass
  ends. A pass writes programs, then projects, then each repository's issues, following GitHub's next-page link on the same host only.
  It reads everything each time, so it repairs itself and keeps no cursor. Cost: about 34 requests a pass for C360, 200 an hour of a
  token's 5,000. It needs a token, because 60 an hour without one would also starve `/work` and `github_read`. GitHub being down never
  stops the boot.
- **B: read only what changed since the last pass.** About three requests a pass, but a missed change stays missed until restart. It can
  replace A later without touching stored data.
- **C: the UI server writes what `/work` reads.** No second read, but nothing is stored until someone opens the page, and the write path
  would leave the backend.
- **Adopter seam:** set the portfolio path and a token. Do nothing and no issue is stored; `GET /work-graph/observation` says why.

### D2. One thing, one entity

- **A (recommended): the ID is computed from the source key.** `<org>.<platform>.<source>.work.<type>.<name>-<hash>`: source `github` or
  `portfolio`, a readable part of at most 80 characters, and 16 hex digits of the key's SHA-256. Keys are `owner/repo#number` in lower
  case (the text of `run.issue.ref`), `project:<id>` and `program:<id>`. Two sightings compute one ID, and a run's reference gives its
  item's ID with no lookup. Cost: a renamed repository gets new entities. An issue whose address names another repository than the one
  configured fails that repository's read, so an old and a new name never both store it.
- **B: an ID from GitHub's internal issue ID.** It survives a rename, but a reference cannot be turned into an ID without the alias
  index.
- **C: look the key up as an alias first,** as #490 suggested. It needs a component that is not running, and its index lags the write,
  so two quick sightings could still make two entities.
- **Adopter seam:** call the one function that computes IDs. The key is still stored, so an alias index can be added later.

### D3. What a failed read and a vanished item do

- **A (recommended): never remove.** The refresh only creates and updates. The portfolio document and each repository have a state in
  memory: `pending` before its first pass since the start, `complete`, `partial` (some pages or items were stored) or `failed`, with a
  reason and the time of the last complete pass. A reader says "none" only on `complete`. Cost: deleted issues and dropped repositories
  stay, still part of their last project.
- **B: remove after a complete pass that lacks the item.** Tidy, but it deletes people's links, and one wrong "complete" is not undone.
- **Adopter seam:** a total over a project's items checks that the repository is still in the portfolio.

### D4. What is mirrored

- **A (recommended): title, authority, kind, key, address, `work.item.state`, and `work.relation.part-of` to each project.** One builder
  refuses an entity without its required fields, and a refused issue makes its repository `partial`. Unchanged entities are not written;
  a statement's time is when SemTeams first saw that value.
- **B: also status, priority, assignee, parent and blocked-by.** Needs GitHub's GraphQL and people matched to GitHub accounts, and
  nothing reads them from the graph yet. The next refresh fills them in whenever they are added.
- **Adopter seam:** a missing `work.item.status` on an observed item means not copied, never "no status".

### D5. Links people make

- **A (recommended): the person's own statement on the first entity,** with source `operator:<person id>` and the time. `POST` and
  `DELETE /work-graph/links` take `from`, `relation` and `to`, each end as a key or an entity ID. Both ends must be stored. Allowed:
  item `part-of` project, item `parent` or `blocked-by` item, item, project or program `serves` goal, item `about` or `evidenced-by`
  document. An entity cannot link to itself. Goals and documents are accepted once something stores them. `assigned-to` is refused:
  GitHub holds that for an observed item. Repeating a request changes nothing, so it is safe after an unclear failure. A write that
  meets another one reads again and retries.
- **B: also a form on the Work page.** Usable without a command line, but it covers item links only and #488 would rebuild it for goals.
- **C: an entity for each link.** It can carry more, but every reader takes two steps (rejected in #490, D5).
- **Roles:** write on all programs to link, read for the state. Roles on one program are #533's. Only the maker can remove a link, so
  one made by someone who left stays.
- **Adopter seam:** two sources may state one link, so count distinct targets. Parents can form a circle: a walk remembers where it was.

### D6. The address of a program or project

- **A (recommended): none.** `work.source.url` is required when the source has a web address. **B: the file's path** shows the server's
  folders, which `/work` hides on purpose (`config.ts:36-41`). **C: a new field in the portfolio document** is work for every operator.
- **Adopter seam:** do not assume an address on a `portfolio` entity.

### D7. Agents and costs

- **A (recommended): store no cost, and declare none in the contracts,** so the mutation client refuses one. **B: add the filter to the
  graph read tools now,** with nothing to filter; it belongs to the first writer of a cost.

## Risks / Trade-offs

- **Declared cost:** every stored issue slows each graph read, as measured. By those numbers one open Runs page stays ahead of its poll
  to roughly 10,000 entities. Past that, the page needs an indexed read from SemEngine.
- The graph page loads the first 200 entities, so it will show issues when there are few runs.
- The state is in memory, so after a restart it is `pending` until the first pass ends.

## Migration Plan

None: no stored data changes. To undo, revert; stored entities stay and nothing reads them.

## Open Questions

None.
