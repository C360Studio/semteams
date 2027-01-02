# Tasks: work items, projects and programs as graph entities (#531)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

Docker stacks and `task validate` wait while another session on this host runs one. No real-model run is part of this change.

## 1. Approval

- [x] 1.1 `proposal.md`, `design.md` (D1 to D8) and the three spec deltas are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit.

## 2. Backend

Each task writes its failing tests first, and `task mutate:check` reports `detection` for each condition it names.

- [x] 2.1 `cmd/semteams/workgraph`: item IDs from the host and GitHub's `id`, portfolio IDs from their keys, the builder of an observed entity, the payload types `work.item.v1`, `work.project.v1` and `work.program.v1`, a contract for the observed values of each type, and a links contract on items only (D2-A, D4-A, D7-A). Premise: `signin/person.go:28-119`, `product_tools.go:165-181`, `main.go:1078-1080`; predicates may repeat across contracts but not inside one. Acceptance: one issue with two addresses gives one ID, two issues with one address give two, and so do two hosts; look-alike and non-ASCII project IDs give distinct valid IDs; the item and links contracts allow the relations of D5 and D8 and no goal or document relation; a missing required field is refused; the client refuses a `work.cost.` predicate; `task schema:generate` leaves no drift. Mutants: the host in the ID, the hash, the lower-casing of the key, one required field.
- [x] 2.2 `tools/githubread`: read all issues of a repository through GraphQL, 100 to a page, each with its ID, parent and blockers (D1-A, D8-A). It replaces the REST read parked at `55d7c24e`, and the `client.go` changes that only that read needed go back. Premise: the query measured in `design.md`; the endpoint for a server of one's own ends in `/api/graphql` (`ui/src/lib/server/work/githubSource.ts:92-96`). Acceptance: an answer with data and errors is an error; a repeated cursor and an answer over the cap end the read with an error; `fullDatabaseId` is read exactly as a 64-bit number, and an issue without one is an error for that issue; the repository's current name is handed over, also when it has no issues; pages read before a failure are handed over; a blocker list shorter than its count is marked; `github_read` behaves as before. Mutants: the error check, the cap, the cursor check, the short-list mark.
- [x] 2.3 The pass: portfolio, then repositories, create or reconcile at the revision read, with a retry after a conflict, and the state of each repository (D1-A, D3-A). Premise: `entity_writes.go:403-418` of SemEngine keeps other sources' statements. Acceptance, on real NATS with a stand-in GitHub: every scenario of the first three Requirements except the stop; the two rename scenarios use statements seeded with an `operator:` source and a restart; the scenarios of parents and blockers, with made-up relations, because no portfolio issue has one; a rebuild on an empty graph gives the same IDs; a second pass over unchanged data leaves every revision as it was. Mutants: `complete` after a failed page, the rename check, the time of the last complete pass, the target ID from the target's own address and ID, the kept blockers of a short list, the removal of a relation that is gone.
- [x] 2.4 Start and stop: after `StartAll` and the people, and ended before `StopAll` (D1-A). Premise: `main.go:186-205`, `:1130-1172`. The token is read where `registerGitHubRead` reads it (`product_tools.go:858-861`). Acceptance: a boot with GitHub unreachable succeeds; a stop during a blocked read ends within the shutdown limit, loop first and services after; a failed boot starts no loop. Mutant: the wait for the loop.
- [x] 2.5 Links and the three routes, as middleware after sign-in, with their roles (D5-A). Premise: `middleware.go:22-27`, `chainpause/middleware.go:16-38`, `signin/access.go:22-41`. Acceptance, on real NATS: every scenario of the fourth Requirement except the proxy, and the sign-in scenario *Linking work*; a link sent while a pass updates the same item loses neither; a link made through the route survives a corrected rename and a restart. Mutants: each end's type, the existence check, the caller's source on removal, the original time on a repeat, the person's other targets on an add and on a removal.
- [x] 2.6 The descriptions of `work.source.url` and `work.source.key` in `vocab/work.go:128-150` (the key finds an entity and is not its identity, D2-A), and the check in `work_programs_test.go` (`checkSource`), follow D6-A. Acceptance: a GitHub item without an address still fails the check.

## 3. Proxy and documents

- [x] 3.1 After #534 has merged, merge `main` and add `/work-graph/*` to the three Caddyfiles. Acceptance: the test that #534 adds still passes, a test fails when one of the three routes is removed, and a run on a real Caddy shows the path and the cookie reach the backend.
- [x] 3.2 `docs/getting-started.md`: the two settings, what is copied and when, the state, how to look up an ID with the existing graph read, and how to make and remove a link with sign-in off and on. `configs/portfolio/README.md`: that the backend reads the document too, and what a renamed repository does.

## 4. Gates, review and archive

- [x] 4.1 Run the `work-board` and `research-mvp` journeys on a fresh mock-LLM stack, which has a portfolio and no token. Acceptance: both pass, and the state names the missing token.
- [x] 4.2 Run one pass against the real C360 repositories, reading only. Acceptance: the number of stored items equals GitHub's count of issues for each repository, and the pull request records the counts, the time and the requests used. One pass over a public repository with real parents and blockers stores the relations that GitHub shows for it.
- [x] 4.3 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [x] 4.4 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
- [x] 4.5 In one documents-only commit, archive this change with every task ticked. Acceptance: `task spec:check` and `task test:spec` pass.

## 5. Fixes from review round 1

The three findings of the [record at `560e06e6`](https://github.com/C360Studio/semteams/pull/537#issuecomment-8311511189), fixed in `c7e6eec0` and [approved there](https://github.com/C360Studio/semteams/pull/537#issuecomment-8312079563). The design and the spec deltas did not change.

- [x] 5.1 Two GitHub hosts whose names differ only in a hyphen and a dot give two item IDs, for an item and for its parent and blockers; a host name with an underscore is refused (`workgraph/entity.go`, D2-A). Acceptance: after a change of server over one graph, the second item has none of the first one's links.
- [x] 5.2 An answer that lacks the issue list, the page flag or a relation field is not used, and a blocker list shorter than its count keeps the observed parent as well as the observed blockers (`githubread/all_issues.go`, `workgraph/store.go`, D8-A). Acceptance: the last complete time stays, and the next whole answer removes what is gone.
- [x] 5.3 `DELETE /work-graph/links` refuses a link whose end is not a stored work entity, as `POST` does (`workgraph/links.go`, D5-A). Acceptance: a missing end and a container are refused in both directions with both methods, and removing a stored link twice succeeds.
- [x] 5.4 Compare each stored relation with GitHub's for two public repositories, as the note on 4.2 asks. Acceptance: the same 652 parents and 16 blockers by target, recorded in the pull request.
