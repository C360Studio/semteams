# Design: work items, projects and programs as graph entities (#531)

## Context

- **Writers today:** only sign-in writes a `work.` entity. `signin/person.go:128-154` reads, then creates or reconciles at the
  revision it read. `main.go:186-205` runs it after `StartAll`, and a failure stops the boot.
- **GitHub reads today:** `/work` reads live in the UI server, at most 100 issues (`ui/src/lib/server/work/githubSource.ts:30`).
  `github_read` reads one page, newest first, and follows no next page (`tools/githubread/client.go:221-266`).
- **Relations on GitHub:** GraphQL's `Issue` has `parent`, `blockedBy` and `fullDatabaseId`, the number that REST calls `id`.
- **Portfolio:** `portfolio.LoadFile` runs at boot when `SEMTEAMS_PORTFOLIO_PATH` is set (`product_tools.go:834-846`); an invalid
  document stops the boot. IDs are any non-empty text. One repository may be in several projects.
- **Replace by source:** a reconcile replaces only the statements of its own source for the named predicates, and an empty set
  clears them (SemEngine `processor/graph-ingest/entity_writes.go:403-418`). It is refused when the entity changed since the
  read. `Create` needs a registered message type (`canonical_mutations.go:135-152`). No write looks up whether the entity that a
  statement points at is stored (`canonical_mutations.go:508-538`).
- **Aliases:** SemEngine's responder (`processor/graph-index/query.go:39`) is not registered in `internal/runtimecatalog/components.go:78-97`.
- **Graph reads scan:** `GET /graph/triples` reads every entity on each call, with a 10 s limit (SemEngine
  `service/graph_triples_http.go:38-40`, `:207`). Runs polls it every 2.5 s with six calls and one more per run
  (`ui/src/lib/stores/runStatus.svelte.ts:25`, `:210-240`).

**Probe, 2027-01-02** (`go test -overlay`, real NATS, nothing committed), entities of this design's shape: one scan took 190 ms with 1,640
and 579 ms with 5,000; 12 at once 405 ms and 1.2 s. Two people's links and the refresh's own statements on one item did not replace each
other. **The C360 portfolio read with D1's query, same day:** 1,635 issues, 18 requests, 18 points, 13 s, at most 31 KB a page, no parent
or blocker. Public issues gave five blockers on one issue, and a parent in another repository (`4rtofl/Gasho.GPUI#1300`).
`docker/docker#19031` and `moby/moby#19031` gave one ID.

**Framework alignment** (`cmd/semteams/tools/README.md`): SemEngine has no GitHub input, and ADR-064 leaves the source adapter to
SemTeams. This uses the existing mutation client and payload registry, and adds three payload types and no tool, bucket or stream.
Code is cited at SemTeams `f0dc6500` and SemEngine `v0.1.0-beta.1`.

## Decisions

### D1. Who reads GitHub, and when

- **A (recommended): a loop in the backend.** It starts after `StartAll`, makes a pass at once and then ten minutes after each pass ends.
  A pass writes programs, then projects, then each repository's issues, 100 to a GraphQL page, each with its parent and blockers in the
  same answer. It reads everything each time, so it repairs itself and keeps no cursor between passes. Cost: 18 requests a pass for C360,
  about 110 an hour of a token's 5,000 points. GraphQL answers nobody without a token. GitHub being down never stops the boot.
- **B: the REST issue list.** About 34 requests a pass, because it also lists pull requests, and the relations need a second read that
  can disagree with the first. **Or only what changed since the last pass:** a missed change stays missed until restart.
- **C: the UI server writes what `/work` reads.** Nothing is stored until someone opens the page, and the write leaves the backend.
- **Adopter seam:** set the portfolio path and a token. Do nothing and no issue is stored; `GET /work-graph/observation` says why.
  A GitHub server too old for these fields refuses the query, and its repositories are `failed` with its message.

### D2. One thing, one entity

- **A (recommended): an item's ID comes from GitHub's own ID of the issue,** not the number people see:
  `<org>.<platform>.github.work.item.<host>-<id>`, for example `github-com-7449809489`. The host keeps two GitHub servers apart.
  `work.source.key` is the current `owner/repo#number` in lower case, the text of `run.issue.ref`, and `work.source.url` the current
  address; neither is the identity. After a rename is corrected in the portfolio, the same items get the new key and address and keep
  their links. Another issue at the old address is another entity.
- **B: an ID computed from `owner/repo#number`.** A run's reference would give the ID at once, but a renamed repository gets second
  entities without their links, and a new issue at the old address inherits links that are not its own.
- **C: look the key up as an alias first,** as #490 suggested. That component is not running, and its index lags the write.
- **Programs and projects** have no ID but the operator's: `<org>.<platform>.portfolio.work.<type>.<name>-<hash>`, a readable part of at
  most 80 characters and 16 hex digits of the SHA-256 of `program:<id>` or `project:<id>`.
- **A repository listed under its old name:** GitHub answers with the new name. The read then ends as
  `failed` with both names and changes nothing, so two entries for one repository cannot overwrite each other's projects.
- **Adopter seam:** to find an item, ask `GET /graph/triples` for `work.source.key` with the key as object; the subject is the ID. An item
  that is no longer observed keeps its last key, so the answer can hold two. Never build an item's ID from a reference.

### D3. What a failed read and a vanished item do

- **A (recommended): never remove an entity.** The refresh only creates and updates. The portfolio document and each repository have a state in
  memory: `pending` before its first pass since the start, `complete`, `partial` (some pages or items were stored) or `failed`, with a
  reason and the last complete time. A reader says "none" only on `complete`. Cost: deleted issues and dropped repositories stay.
- **B: remove after a complete pass that lacks the item.** It deletes people's links. **Adopter seam:** a total over a project's items checks that the repository is still in the portfolio.

### D4. What is mirrored

- **A (recommended, as the owner decided on 2027-01-02,
  [PR #537](https://github.com/C360Studio/semteams/pull/537#issuecomment-8309493889)): title, authority, kind, key, address,
  `work.item.state`, `part-of` to each project, and `parent` and `blocked-by` as GitHub reports them (D8).** One builder
  refuses an entity without its required fields, and a refused issue makes its repository `partial`. Unchanged entities are not written; a
  statement's time is when SemTeams first saw that value.
- **B: also status, priority and assignee.** The first two are on project boards, and an assignee needs people matched to GitHub
  accounts, which is #533. The next refresh fills them in whenever they are added.
- **Adopter seam:** a missing `work.item.status` on an observed item means not copied, never "no status".

### D5. Links people make

- **A (recommended): the person's own statement on the first item,** with source `operator:<person id>` and the time. `POST` and `DELETE
  /work-graph/links` take `from`, `relation` and `to`; both ends are IDs of stored entities. Allowed: item `part-of` project, item
  `parent` item, item `blocked-by` item, never to itself. Only items get a contract for links; links to goals and documents come with
  their writers. Adding or removing one keeps the person's others. Repeating a request changes nothing, so it is safe after an unclear
  failure. A write that meets another one reads again and retries. Linking takes the write role on all programs. Only the maker can remove a
  link, so one made by someone who left stays.
- **B: also a form on the Work page.** #488 would rebuild it for goals. **C: an entity for each link.** Every reader takes two steps.
- **Adopter seam:** GitHub and people may state one link, so count distinct targets. Parents can form a circle: a walk remembers where it was.

### D6. The address of a program or project

- **A (recommended): none.** `work.source.url` is required when the source has a web address. **B: the file's path** shows the server's
  folders, which `/work` hides on purpose (`config.ts:30-32`). **C: a new field in the portfolio document** is work for every operator.
- **Adopter seam:** do not assume an address on a `portfolio` entity.

### D7. Agents and costs

- **A (recommended): store no cost, and declare none in the contracts,** so the mutation client refuses one. **B: add the filter to the
  graph read tools now,** with nothing to filter; it belongs to the first writer of a cost.
- **Adopter seam:** whoever adds a cost to a contract adds the filter first. Do nothing and no cost can be stored.

### D8. Parents and blockers from GitHub

- **A (recommended): the observation's own statement, with the target's entity ID,** computed as in D2 from the target's address and
  GitHub ID, stored or not. So the order of reading does not matter, and a target read later needs no second write. A target outside the
  portfolio stays an ID that no entity has. **B: only targets that are stored.** A blocker elsewhere would vanish and the item look free.
  **C: an entity for each outside target.** Nothing would refresh it, and it would pass for an observed item.
- **Taken off on GitHub:** the next answer that holds the issue replaces the observation's relations. People's statements have another
  source, so neither replaces nor removes the other, also when both state one link.
- **Partial reads:** a page with any GraphQL error is not used, and issues on unread pages keep everything. When GitHub gives fewer blockers
  than its own count, the item keeps its observed blockers, gains the new ones, and the repository is `partial` and names it.
- **Adopter seam:** an ID that no entity has means outside the portfolio or not read yet, never "no blocker". GitHub may hide a target
  that the token cannot read; if it gives no sign of that, SemTeams cannot know. Give the token those repositories.

## Risks / Trade-offs

- **Declared cost:** every stored issue slows each graph read. By the probe's numbers one open Runs page keeps up with its poll to roughly
  10,000 entities; past that it needs an indexed read from SemEngine.
- **Undo:** revert. No stored data changes form, and nothing reads the entities that stay. There are no open questions.
