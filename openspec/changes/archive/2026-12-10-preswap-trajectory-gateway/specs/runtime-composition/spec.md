## MODIFIED Requirements

### Requirement: Absorbed agent-runtime and gateway port blueprint

SemTeams SHALL keep a machine-verified provenance manifest and adaptation blueprint at the frozen SemStreams pin
(`8b99efe9c66a4faa4fa509f9f62cc6bad8392128`) for every package absorbed under `internal/` during the SemEngine port,
verify the upstream MIT notice, classify external SemStreams imports fail-closed, and specify `ExecutorRegistry`
injection, substrate seams, and the graph-gateway / trajectory-route split before Milestone 2 swaps `go.mod`.

#### Scenario: Machine-verified frozen provenance and MIT notice manifest

- **GIVEN** the Go module cache entry for `github.com/c360studio/semstreams@v1.0.0-beta.162.0.20260930150212-8b99efe9c66a` without a `go.mod` `replace` directive
- **WHEN** `scripts/generate-semengine-port-manifest.go` inspects the 21 absorbed package/slice units and upstream `LICENSE` and `TestSemEnginePortManifest` verifies the committed manifest artifacts
- **THEN** the generator verifies the module version and `h1:` sum, confirms `LICENSE` carries the C360 MIT copyright and permission notice, and emits deterministic JSON and Markdown recording every source file's byte size, SHA-256 digest, `internal/` destination path, and adaptation class (including `internal/agentic/looptoken/token_test.go` as a required new test target alongside `internal/looptoken/token.go`)
- **AND** the generator fails closed with a non-zero exit code if a `go.mod` `replace` directive is active, the MIT notice is missing, an unaccounted donor file or subdirectory is present, or any absorbed `.go` file imports excluded donor subpackages (`agentic/identity`, `agentic/research`, `pkg/fusion`) or an unclassified `github.com/c360studio/semstreams/...` package
- **AND** `TestSemEnginePortManifest` fails on any byte-for-byte drift between live generator output and committed `docs/migrations/semengine-port-manifest/{manifest.json,README.md}` or any mismatch against independent Go module-cache byte-size and SHA-256 checks

#### Scenario: Explicit ExecutorRegistry injection and substrate seam blueprint

- **GIVEN** SemEngine's removal of `component.Dependencies.ToolRegistry` (`semengine#29`), publication of `pkg/lifecyclecleanup.RollbackFailedStart` (`semengine#77`), Tier-0 exclusion of `graph/llm` (`semengine#32`, `#484`), internal `semengine.graph.mutation` protocol (`semengine#69`, `#137`), ADR-113 lifecycle contract, and `E1`–`E4` rule-action extension seam (`semengine#25`–`#28`)
- **WHEN** the Milestone 2 adaptation blueprint is specified
- **THEN** `internal/runtimecatalog` injects `*tools.ExecutorRegistry` explicitly into `agentic-tools`, `agentic-loop`, and `agentic-dispatch` factory closures (while keeping nil-registry schema/OpenAPI registration offline-safe)
- **AND** failed-start rollback maps to `semengine/pkg/lifecyclecleanup.RollbackFailedStart` with ADR-113 component-owned run contexts cancelled by `Stop(ctx)`, `agentic-loop` summarization maps from `graph/llm` to `internal/agentic/modelwire` + `semengine/model.NewHTTPClient`, graph-mutation callers map to `"semengine.graph.mutation"` with ADR-110 `Source` and `Timestamp` provenance, and `publish_agent` maps to `internal/agentic/rulefamily` without inventing a competing generic execution journal ahead of `semengine#24`

#### Scenario: Graph queries on SemEngine's gateway and trajectory on a SemTeams route

- **GIVEN** SemEngine `gateway/graph-gateway` at the pinned tag serving `entity`, `entitiesByPrefix`, `entitiesByPredicate` and `pathSearch` and refusing `trajectory` (owner ruling on `semengine#567`)
- **WHEN** the `#406` contract is specified
- **THEN** product UI graph queries go to the component named `"graph-gateway"` on `POST /graph-gateway/graphql` and send only operations, arguments and selections that SemEngine's `schema.graphql` declares (`pathSearch` with `direction`, `entities { id depth }` and `paths { from predicate to }`), and UI graph errors are classified by `errors[].extensions.class` and `.code`
- **AND** every product trajectory caller uses the SemTeams `trajectory-gateway` component in `internal/gateway/trajectory`, sourced from the frozen `gateway/graph-gateway` donor unit for its page validation only, and no product caller uses `globalSearch`
- **AND** until `#404` replaces the frozen gateway import, `graph-gateway` keeps the three query output ports the frozen gateway requires (`graph_queries`, `graph_index_queries`, `agentic_queries`) and its config keys, and may still serve its legacy operations to direct callers
- **AND** after `#404`, `graph-gateway` is configured with only `graph_queries` (`graph.query.*`) and none of `graphql_path`, `mcp_path`, `enable_playground` or `query_timeout`, and serves no `trajectory`

## ADDED Requirements

### Requirement: Product-served trajectory route

SemTeams SHALL serve observed loop trajectory pages from its own `trajectory-gateway` component, and product
callers SHALL use it rather than any graph gateway trajectory operation. `GET /<instance>/trajectories/{loopId}` with optional `limit` and `cursor` SHALL send one
`agentic.query.trajectory` request with those values and answer the responder's `TrajectoryPage` only after strict
validation. A failure SHALL keep the responder's error class and message and never answer a page.

#### Scenario: A page is returned verbatim

- **GIVEN** a responder answering a valid `TrajectoryPage` for a loop
- **WHEN** the UI requests that loop's trajectory with a limit and a cursor
- **THEN** the request carries the same `loopId`, `limit` and `cursor`
- **AND** the route answers HTTP 200 with the responder's page bytes

#### Scenario: An unknown loop keeps the responder's message

- **GIVEN** a responder answering a classified `invalid` error whose message contains `trajectory not found`
- **WHEN** the trajectory is requested
- **THEN** the route answers HTTP 400 with that message and class `invalid`
- **AND** the UI shows an empty timeline

#### Scenario: An invalid request or page is refused

- **GIVEN** an empty `loopId` or a non-integer `limit`, or a responder page with an unknown field, a trailing value, or invalid metadata
- **WHEN** the trajectory is requested
- **THEN** an invalid request answers HTTP 400 without a NATS request
- **AND** an invalid page answers HTTP 502 with no page, and a transient responder failure answers HTTP 503
