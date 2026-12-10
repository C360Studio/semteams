# Design: SemTeams trajectory route and SemEngine graph query shapes on the frozen pin (#406)

## Context

SemEngine `gateway/graph-gateway` at `v0.1.0-alpha.16` (schema unchanged since `alpha.11`, ledger `:191`):
`schema.graphql:6-12` declares `entity`, `entitiesByPrefix`, `entitiesByPredicate`, and
`pathSearch(startEntity, direction: String!, maxDepth: Int!, maxNodes, predicates): PathSearchResult` with
`PathEntity { id depth }` and `paths: [[Edge { from predicate to }]]`; `trajectory`, `globalSearch`, introspection,
`/mcp` and the playground are refused (`MIGRATION.md`, "Operations not served"); config keeps `ports` and
`query_timeout_ms` only. Owner ruling (semengine#567, 2026-11-10): SemTeams serves `trajectory`.

Frozen pin `8b99efe9`:

| Fact | Where |
| --- | --- |
| Service manager mounts every component exposing `RegisterHTTPHandlers` at `"/" + <instance name>` | `service/service_manager.go:1549-1556` |
| `agentic.query.trajectory` answered by `agentic-loop` with `TrajectoryQueryRequest{loopId, limit, cursor}` | `processor/agentic-loop/config.go:383`, `agentic/trajectory_query.go:7-11` |
| Unknown loop: classified `invalid`, message `trajectory not found: ...`; storage down: `transient` | `processor/agentic-loop/component.go:3551-3563` |
| Frozen gateway's strict page check (unknown fields, trailer, metadata, required keys) | `gateway/graph-gateway/component.go:2092-2120` |
| `pathSearch` direction defaults to `outgoing`; response `entities { id type score }`, `paths`, `truncated`, no `depth`, no triples | `processor/graph-query/pathrag.go:18-38,122-125` |
| Gateway requires exactly three query output ports, checked before creation | `gateway/graph-gateway/component.go:172-175,371-382,403-430` |
| An empty `mcp_path` defaults to `/mcp`, which is always mounted | `gateway/graph-gateway/component.go:127-129,995` |
| Gateway forwards backend JSON verbatim (no selection filtering) | `ui/src/lib/services/agentApi.ts:31-38` |

SemTeams: `graph-gateway` registered from the frozen package (`internal/runtimecatalog/components.go:12,42`) and
configured with `graph_queries`, `graph_index_queries`, `agentic_queries`, `graphql_path`, `mcp_path`,
`enable_playground`, `query_timeout` (`configs/flow-bootstrap.json:726-771`). UI: trajectory over `POST /graphql`
(`agentApi.ts:13,161-215`, not-found marker `:125`, page limit `:110`); `pathSearch` selects `triples` and `edges`
(`graphApi.ts:169-206`) for `DataView.svelte:144` expansion; errors surface `errors[0].message` (`graphApi.ts:83-86`)
and timeouts are detected by the word `timeout` (`DataView.svelte:107`); dead `globalSearch` (`graphApi.ts:283-353`).
Caddy rewrites `/graphql` to `/graph-gateway/graphql` (`ui/Caddyfile.dev:49-53`, `ui/Caddyfile.e2e:59-63`).
`ui/e2e/agentic/approval-boundary.spec.ts:43` posts a trajectory GraphQL query directly. The manifest donor unit for
`gateway/graph-gateway` targets `internal/gateway/graphgateway` (`scripts/generate-semengine-port-manifest.go:273-280`).

## Goals / Non-Goals

Goals: the UI reaches `trajectory` without the graph gateway and sends only query shapes SemEngine's schema accepts,
all green on the frozen pin, so #404 edits only gateway config keys and imports. Non-goals: the swap, new GraphQL
operations, changes to the trajectory responder, `entitiesByPredicate` in the UI.

## Decisions

**D1 — Trajectory route shape.** (a, recommended) `GET /trajectory-gateway/trajectories/{loopId}?limit=&cursor=`
returning the validated `TrajectoryPage` JSON. No GraphQL parser; the UI drops its envelope unwrapping. Forecloses
nothing: a GraphQL face can be added later. (b) `POST /trajectory-gateway/graphql` accepting only `trajectory`: the UI
changes one URL, but SemTeams owns a GraphQL subset parser and a second schema to keep honest. Adopter seam: the UI is
the one caller; `approval-boundary.spec.ts:43` moves to the GET.

**D2 — Error mapping.** (a, recommended) Pass the responder's class through: `invalid` → 400, `transient` / timeout →
503, invalid page → 502; body `{"error": <message>, "class": <class>}`. The UI keeps its `trajectory not found`
substring check (`agentApi.ts:125,204`) and shows an empty timeline. (b) Map `trajectory not found` to 404: the
component would read message text to invent a classification the responder does not make, and a bad cursor (also
`invalid`) would stay 400 anyway. Adopter seam: none outside the UI.

**D3 — Component home and wiring.** (a, recommended) Package `internal/gateway/trajectory`, factory and instance
`trajectory-gateway`, explicit registration in `internal/runtimecatalog` (Pattern C), one `nats-request` output port
`agentic_queries` with subject `agentic.query.trajectory` from config (fallback constant), configured in both flow
files (the E2E clone stays structural). The strict page check is adapted from the frozen donor, MIT notice kept; the
manifest donor destination moves here. (b) Serve the route from a `cmd/semteams` HTTP handler: no config, no schema,
but outside the component lifecycle and the swap's catalog. Framework-alignment class: agent runtime (ADR-061,
trajectories); no new stream, bucket or payload type.

**D4 — Graph gateway config timing.** (a, recommended) Move every product trajectory caller to the D1 route now and
leave `graph-gateway` config unchanged. The frozen gateway refuses to start without its three query ports (Context),
and dropping `mcp_path` would not remove `/mcp` (the default restores it), so no key removal buys anything before the
swap. #404 removes `graph_index_queries`, `agentic_queries`, `graphql_path`, `mcp_path`, `enable_playground` and
`query_timeout` together when it imports SemEngine's gateway. Until then the frozen gateway may still answer its legacy
operations; no product caller uses its `trajectory`. (b) Drop the two ports now: both flows fail at boot. (c) Wrap or
fork the frozen gateway to accept one port: a mechanism that exists only to delete config one PR early.

**D5 — `pathSearch` shape.** (a, recommended) Send `direction: "outgoing"` (the frozen default, so results do not
change) and `predicates` only when set; select `entities { id depth }`, `paths { from predicate to }`, `truncated`.
`depth` is absent on the frozen pin and read as optional until #404. Selection does not fetch details today
(`DataView.svelte:132-134`, `graphStore.svelte.ts:185-187`), so the existing expansion flow (`DataView.svelte:144`)
builds relationships from path steps and fetches each neighbour not already in the store through the existing
`graphApi.getEntity` (`graphApi.ts:212`), at most `maxNodes` calls. `upsertEntities` replaces entries
(`graphStore.svelte.ts:123-126`), so expansion never upserts an id-only entity over one already loaded, including
the start entity. (b) Keep `triples` / `edges`: refused at the swap. (c) Fetch details on selection: a second loading
lifecycle in the store and detail panel for no user-visible gain.

**D6 — Graph error classification.** (a, recommended) `GraphApiError` carries `errors[0].extensions.class` and
`.code` (frozen gateway sends both, `semstreams gateway/graph-gateway/component.go:1498-1502`); `DataView` detects
timeouts by class/code, keeping HTTP 504. (b) Keep message matching: breaks at alpha.16, which replaces resolver text
with `request to <subject> failed`.

## Test

Go: `httptest` + `internal/natstest` responder; the oracle is the page bytes the fake responder sent. Cases: page
verbatim; query params forwarded; empty `loopId` and non-integer `limit` → 400 with no NATS request; `invalid` → 400
keeping the message; `transient` → 503; unknown field, trailer, bad metadata → 502. `task mutate:check` on the
strict-decode and class mapping. UI: Vitest for `agentApi` (URL; the HTTP 400 error body decoded before the
marker check gives an empty page), `graphApi.pathSearch` variables and selection, expansion then selection of a
neighbour (details shown) with an already-loaded start entity kept, error class and HTTP 504 paths; Playwright green.

## Risks / Trade-offs

- A second HTTP prefix to proxy: both Caddyfiles gain `handle /trajectory-gateway/*`; a missed proxy shows as an
  empty-timeline error, caught by `task-story-trace` and `chain-drill-in` journeys.
- Graph explorer loses entity `type` and `score` from path results (not shown today) and on the frozen pin has no
  `depth` until #404. Expansion makes up to `maxNodes` (20) `entity` requests where it made one.
- Until #404 the frozen gateway still serves `trajectory`, `globalSearch` and `/mcp` to any direct caller; the product
  sends none of them.

## Migration Plan

One PR on `main`, green on the frozen pin. #404 swaps the gateway import and removes the two obsolete ports and the
refused keys (D4).

## Open Questions

- D1-D6 above, each with its recommended option; one approval at the digest `task spec:queue` prints rules them.
