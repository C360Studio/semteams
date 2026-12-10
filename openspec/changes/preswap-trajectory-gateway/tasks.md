# Tasks: pre-swap trajectory route and SemEngine graph query shapes (#406)

## 1. Approval

- [ ] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1-D6) and the spec delta at the digest `task spec:queue` prints.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Trajectory component (D1, D2, D3)

- [ ] 2.1 `internal/gateway/trajectory`: `trajectory-gateway` component with `RegisterHTTPHandlers` serving `GET {prefix}/trajectories/{loopId}`, one `agentic_queries` `nats-request` output (subject `agentic.query.trajectory` from config, fallback constant), `natsclient.RequestClassified`, strict page check adapted from `semstreams gateway/graph-gateway/component.go:2092-2120` with the MIT notice, error mapping per D2. Premise: mount at `service/service_manager.go:1549-1556`. Acceptance: Go tests per `design.md` § Test citing the new Requirement; `task mutate:check` on the strict decode and the class mapping reports `detection`.
- [ ] 2.2 Register it in `internal/runtimecatalog/components.go:30-43`; add the `trajectory-gateway` instance to `configs/flow-bootstrap.json` and `configs/e2e-flow-bootstrap.json`. Acceptance: `task schema:generate` clean; `TestConfigDispatch` green.
- [ ] 2.3 Move the manifest donor destination to `internal/gateway/trajectory` and reword the `#406` import-classification notes (`scripts/generate-semengine-port-manifest.go:273-323`); regenerate `docs/migrations/semengine-port-manifest/`, and rewrite manifest D4 to the approved split (ports removed at #404), replacing its "proposed, not normative" banner with a pointer to this change. Acceptance: `TestSemEnginePortManifest` green.

## 3. Graph gateway and UI (D4, D5, D6)

- [ ] 3.1 Comment on #404 that it removes `graph_index_queries`, `agentic_queries`, `mcp_path`, `enable_playground` (with `graphql_path`, `query_timeout`) from `graph-gateway` in both flow files when it imports SemEngine's gateway (D4); `graph-gateway` config is unchanged here because the frozen gateway requires three query ports (`semstreams gateway/graph-gateway/component.go:172-175`). Acceptance: the comment link in a PR comment; `git diff origin/main -- configs/` shows no `graph-gateway` change.
- [ ] 3.2 `agentApi.ts:13,161-215` and `approval-boundary.spec.ts:43` use the D1 route; both Caddyfiles (`ui/Caddyfile.dev:49-53`, `ui/Caddyfile.e2e:59-63`) proxy `/trajectory-gateway/*`. Acceptance: Vitest for URL, paging, and an HTTP 400 error body decoded before the marker check giving an empty page.
- [ ] 3.3 `graphApi.pathSearch` (`graphApi.ts:169-206`) per D5; the existing expansion flow (`DataView.svelte:144`) fetches neighbours not already in the store through the existing `graphApi.getEntity` (`graphApi.ts:212`), keeps already-loaded entity properties (`upsertEntities` replaces, `graphStore.svelte.ts:123-126`), and builds relationships from path steps. Verify `entitiesByPrefix` and `entity` selections against SemEngine `schema.graphql:7-8`. Acceptance: Vitest for variables, selection, and expansion then selection of a neighbour with an already-loaded start entity kept.
- [ ] 3.4 `GraphApiError` carries `extensions.class` / `.code` (`graphApi.ts:83-86`); `DataView.svelte:107` detects timeouts by them. Acceptance: Vitest with a `request to <subject> failed` message and class `timeout`, and an HTTP 504 response.
- [ ] 3.5 Delete `graphApi.globalSearch` (`graphApi.ts:283-353`, sends `max_communities`), `ui/src/lib/server/ai/toolExecutors.ts`, `ui/src/lib/server/graphql/client.ts` and their tests, after `git log -S` and a caller grep. Acceptance: `task ui:check`, `task ui:lint`.

## 4. Verification and archive

- [ ] 4.1 `npm run generate-types:check`, `task ui:test`, `task ui:test:e2e` (background, monitored) and `task validate` green on a clean tree at the review head. Acceptance: results quoted in the `Review request` comment.
- [ ] 4.2 Archive the change (`openspec archive preswap-trajectory-gateway`) after `Verdict: APPROVE`, in one documents-only commit that moves test citations to `openspec/specs/runtime-composition/spec.md`.
