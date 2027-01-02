# Design: route every backend path the browser calls

## Context

Read at `f0dc6500`; the proxy behavior was run on a real `caddy:2-alpine` with stand-in backend and UI servers.

| Path | Called from | Backend role (`cmd/semteams/signin/access.go`) | `Caddyfile` | `Caddyfile.dev` | `Caddyfile.e2e` |
|---|---|---|---|---|---|
| `/graph/triples` | `ui/src/lib/services/runStatusApi.ts:21` | read | no | yes | yes |
| `/trajectory-gateway/trajectories/{id}` | `agentApi.ts:12` | read | no | yes | yes |
| `/graphql` | `graphApi.ts:6` | read, as `/graph-gateway/graphql` | no | yes, rewritten | yes, rewritten |
| `/message-logger/entries` | `messageLoggerApi.ts:42` | read | no | no | yes, as `/message-logger/*` |

- A path that no `handle` block names goes to the UI server, so the page gets a 404 page instead of data.
- SemEngine serves six message-log routes at the pinned `v0.1.0-beta.1` (`service/message_logger_http.go:42-47`):
  `entries`, `stats`, `subjects`, `trace/{traceID}`, `kv/{bucket}` and `kv/{bucket}/watch`. The browser calls `entries`
  only. The other five are not in `routeRoles`, so they need the admin role (`access.go:20-21`, `:56`), and
  `signin/access_test.go:51,59-61` covers both sides.
- The backend's middleware checks the session and role on every route (`access.go:63`). Caddy passes the cookie on
  unchanged, so a new route keeps the check. With sign-in off every caller is the built-in admin.
- `ui/docker-compose.yml` sets `BACKEND_HOST` for its Caddy and no `GRAPHQL_HOST`. `Caddyfile.dev` needs the second
  variable because `task dev:connect` lets GraphQL live on another host.
- Three browser addresses have no backend route at all: `/ai/generate-flow`, `/ai/stream-generate-flow`
  (`aiApi.ts:86,152`, imported by nothing) and `/flows/{id}/runtime/messages` (`messagesApi.ts:36`, used only by
  `RuntimePanel`, which nothing imports).

## Goals / Non-Goals

Goals: the four paths work behind `Caddyfile` and `Caddyfile.dev`; a later missing route fails a test in `Required`.
Non-goals: as in the proposal.

## Decisions

### D1. Which message-log addresses the proxy opens

- **A (recommended): `/message-logger/entries` only.** Cost: a page that later calls another one needs a route, and the
  test says so. It forecloses nothing.
- **B: `/message-logger/*`**, as the E2E file has. No later edit. It also opens `kv/{bucket}`, which returns any stored
  bucket, to everyone who reaches the page when sign-in is off, and nothing in the page needs it.

### D2. How a missing route is caught

- **A (recommended): a Vitest test that reads the files.** It takes the `handle` blocks that proxy to the backend from
  each Caddyfile, and the address literals from the browser code, and fails on an address that no block covers. Runs in
  the UI job and `task validate` with no Docker. Cost: it reads text, so it does not prove what Caddy does with a block;
  the sign-in log check already starts Caddy with each file, and task 2.3 runs the four paths once for this change.
- **B: start Caddy in Docker and ask for every address.** Closest to the truth. It still needs A's scan of the browser
  code to know the addresses, and adds a container run per file to the Go job.
- **C: one shared route file that the three import.** Drift between the files cannot happen, but a path missing from all
  three still can, so the scan is needed anyway. Every mount of a single Caddyfile changes, and so does the log check.

### D3. What counts as a backend address in the browser code

- **A (recommended): unknown fails.** Every string starting with `/` counts in a file that mentions `fetch` or
  `EventSource`; in other files only one with two or more segments, which leaves out chat commands such as `/research`.
  `/admin`, `/api` and `/work` belong to the UI server. Everything else must be routed or stand in a short list with its
  reason (`/cancel`, a chat command, and the three dead addresses above). Files that run on the server, generated types
  and tests are not read.
- **B: a list of backend prefixes in the test.** Simpler, and it misses exactly the case the issue asks for: a new
  address that nobody added to the list.

Limit of A, to be written in the test: an address built at run time, or a one-segment address in a file that does not
mention `fetch` or `EventSource`, is not seen. No current caller does either, apart from `componentTypeApi.ts:7`, which
nothing imports and whose path is routed.

Adopter seam: a developer who adds a call to a new backend path and does nothing else gets a red UI test that names the
file, the address and each Caddyfile that lacks it.

## Risks / Trade-offs

- `/graph` is a page of the UI and `/graph/triples` a backend path. The route is the exact path, as in `Caddyfile.dev`, so
  the page still comes from the UI server; task 2.3 asks for both.
- The message log can hold private text. Who reads it is the backend's decision, unchanged here, and the docs say it.

## Migration Plan

None. An operator who copied `ui/Caddyfile` copies the new blocks. Undoing it is a revert.

## Open Questions

None.
