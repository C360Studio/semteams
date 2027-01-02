# Tasks: route every backend path the browser calls (#534)

No task touches a gate file.

## 1. Approval

- [x] 1.1 Approve `proposal.md`, `design.md` (D1-D3) and the spec delta at the digest `task spec:queue` prints.

## 2. Routes and the check

- [x] 2.1 Failing test first: `ui/src/tests/caddyRoutes.test.ts` (D2-A, D3-A), one case per Caddyfile, plus a case that `/graphql` is rewritten to `/graph-gateway/graphql` in each. Acceptance: on today's files it fails for `ui/Caddyfile` naming the four paths, fails for `ui/Caddyfile.dev` naming `/message-logger/entries`, and passes for `ui/Caddyfile.e2e`.
- [x] 2.2 Add the routes to `ui/Caddyfile` before `:60` and to `ui/Caddyfile.dev` before `:94`, each message-log route with a comment that says who may read it (D1-A). `ui/Caddyfile` sends GraphQL to `BACKEND_HOST`, the only variable its compose file sets. Acceptance: 2.1 passes; removing any one route, and adding a call to an unrouted path in a browser file, each make it fail (`cp` and `shasum -a 256` around each change).
- [x] 2.3 Run both files on a real Caddy with stand-in servers. Acceptance: the four paths reach the backend with the cookie, `/graphql` as `/graph-gateway/graphql`; `/graph`, `/work` and `/message-logger/kv/AGENT_LOOPS` reach the UI server. Put the output on the pull request.

## 3. Documents

- [x] 3.1 `docs/getting-started.md`, *Roles*: what the message log holds, that it needs the read role on all programs, and that with sign-in off anyone who can open the page can read it.

## 4. Review round 1

- [x] 4.1 The check asks each Caddyfile for the address as the caller sends it: a path as written, and a base constant with what each template adds to it. Acceptance: paired cases for a bare path against a child-only route and for an extended path against a base-only route; on the real files, `/graph/triples/*`, `/trajectory-gateway/trajectories` and `/health/*` in place of the right route each fail and name the caller, the path and the Caddyfile.

## 5. Verify, review, archive

- [ ] 5.1 `task validate` passes on a clean tree.
- [ ] 5.2 A `svelte-reviewer` lane cross-agent review records `Verdict: APPROVE`.
- [ ] 5.3 `openspec archive route-browser-paths-in-caddy` with the spec sync, in one documents-only commit.
