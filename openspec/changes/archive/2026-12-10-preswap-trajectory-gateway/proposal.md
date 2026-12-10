# Serve trajectory from SemTeams and use SemEngine's graph query shapes on the frozen pin

Approved-by:
Judged-by: codex (gpt-6-astra, high) sha256:55cd2e7ce84c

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
- The product stops calling the graph endpoint's timeline query now. Today's graph endpoint keeps its settings and
  three query connections, which it needs to start, until the engine swap removes the obsolete ones with its other
  settings; until then it can still answer old queries nobody in the product sends.
- Graph explorer path searches name their direction (outgoing, today's default, so results do not change) and draw
  relationships from path steps; expanding an entity loads its new neighbours' details and keeps details already
  loaded, so selecting a neighbour after expanding shows its details as today.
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
- Graph gateway config is unchanged: the frozen gateway requires its three query ports; #404 removes the two
  obsolete ports together with the keys SemEngine refuses.
- Spec: the blueprint scenario is rewritten to the split and a trajectory-route Requirement is added.

## Non-goals

- The engine swap, `graphql_path` / `query_timeout` removal and `query_timeout_ms` (#404).
- Any new GraphQL operation or trajectory field, the trajectory responder, and `entitiesByPredicate` in the UI.

## Impact

- `internal/gateway/trajectory` (new), `internal/runtimecatalog`, both flow configs, `schemas/`, OpenAPI, the port
  manifest generator and output, and `ui/` services, components, Caddyfiles and tests.
- Users see no change on the frozen pin; path-search relationships come from path steps.

Closes #406; addresses #412.
