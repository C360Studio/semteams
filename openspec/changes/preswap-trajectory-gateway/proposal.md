# Serve trajectory from SemTeams and use SemEngine's graph query shapes on the frozen pin

Approved-by:

Track: design. This change adds a spec Requirement to `runtime-composition`, adds a component to the composition
root's catalog and both flow configs (boot path), and touches no gate file (`.agents/review-policy.json`,
`.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`) and no agent instruction file.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- The run timeline in the UI loads its pages from a small SemTeams endpoint of its own, a plain read by loop ID with
  page size and continuation, instead of a GraphQL query, so it keeps working when SemEngine's graph endpoint starts
  refusing timeline queries at the engine swap.
- A timeline that does not exist yet still shows as empty, as today: the endpoint passes the loop service's own error
  kind and message through, and the UI keeps reading the "trajectory not found" wording.
- The endpoint is its own component, configured in both flow files like every other component, with its query
  subject set in configuration.
- The graph endpoint stops carrying timeline and index queries now, on today's engine, so the engine swap later
  changes only gateway settings and imports.
- Graph explorer path searches name their direction (outgoing, today's default, so results do not change) and draw
  neighbours from path steps; a neighbour's details load when it is selected.
- Graph errors are told apart by their error kind and code, not by words in the message, so a timeout is still shown
  as a timeout when SemEngine replaces internal error text.

## Why

SemEngine's re-admitted `gateway/graph-gateway` (`v0.1.0-alpha.16`, schema unchanged since `alpha.11`) serves
`entity`, `entitiesByPrefix`, `entitiesByPredicate` and `pathSearch`, validates every request against its schema,
and refuses `trajectory` with HTTP 400 (`gateway/graph-gateway/MIGRATION.md`); the owner ruled on semengine#567
that SemTeams serves `trajectory` itself. The spec still describes one SemTeams-owned trimmed gateway serving both
(`openspec/specs/runtime-composition/spec.md:199-204`); manifest D4 proposes the split but is not normative until
this change is approved. Doing the split now, on the frozen pin, keeps the swap (#404) to config keys and imports.

## What changes

- New `internal/gateway/trajectory` component (`trajectory-gateway`): `GET /trajectory-gateway/trajectories/{loopId}`
  answers from `agentic.query.trajectory` with a strictly validated `TrajectoryPage`.
- UI: `agentApi.ts` and both Caddyfiles use that route; `pathSearch` sends `direction` and selects
  `entities { id depth }` / `paths { from predicate to }`; graph errors classify by `extensions.class` / `.code`;
  dead `globalSearch`, `server/ai/toolExecutors.ts` and `server/graphql/client.ts` callers go.
- Gateway config drops `mcp_path`, `enable_playground`, `graph_index_queries` and `agentic_queries`.
- Spec: the blueprint scenario is rewritten to the split; one Requirement is added for the trajectory route.
  The port manifest's donor destination moves to `internal/gateway/trajectory`.

## Non-goals

- The engine swap, `graphql_path` / `query_timeout` removal and `query_timeout_ms` (#404).
- Any new GraphQL operation, trajectory field, or change to the agentic-loop trajectory responder.
- `entitiesByPredicate` adoption in the UI.

## Impact

- `internal/gateway/trajectory` (new), `internal/runtimecatalog`, `configs/flow-bootstrap.json`,
  `configs/e2e-flow-bootstrap.json`, `schemas/`, `specs/openapi.v3.yaml`, `scripts/generate-semengine-port-manifest.go`,
  `docs/migrations/semengine-port-manifest/`, `ui/` services, components, Caddyfiles, unit and E2E tests.
- Users see no change on the frozen pin except path-search results rendered from depth and path steps.

Closes #406; addresses #412.
