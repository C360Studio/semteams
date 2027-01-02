# runtime-composition Specification

## Purpose
Keep SemTeams runtime registration, generated interfaces and contract qualification on one explicit product-owned catalog while preserving the frozen framework behavior.
## Requirements
### Requirement: Product-owned registration boundary

SemTeams SHALL register exactly the 10 composed component factories (`graph-ingest`, `graph-query`, `rule-processor`,
`objectstore`, `agentic-loop`, `agentic-model`, `agentic-tools`, `agentic-dispatch`, `graph-gateway`,
`trajectory-gateway`), the five framework payload owner families and its boot predicate vocabularies through
package-owned registration functions. Bootstrap and generated interfaces SHALL use that one catalog; a registration
error SHALL fail startup.

#### Scenario: Supported bootstrap admission

- **GIVEN** either the production or mock bootstrap and the explicit 10-factory SemTeams catalog
- **WHEN** the composition is admitted
- **THEN** every configured factory is registered in the catalog, every catalog factory is exercised by the shipped bootstrap compositions, and its existing composition contract is retained
- **AND** registered availability does not claim that a parked pack is running
- **AND** no dropped framework aggregator or helper package (`componentregistry`, `payloadbuiltins`, `vocabulary/builtins`, `pkg/logging`) is imported, and no uncomposed factory, payload owner without a composed consumer (`processor/gated-dag`, `governance`) or `vocabulary/rulepacks` vocabulary is registered

#### Scenario: Registration fails

- **GIVEN** a conflicting or nil registration
- **WHEN** the product constructs its catalog or payload registry
- **THEN** it returns an error that identifies the failed component or every colliding payload owner
- **AND** startup does not continue with a partial catalog

#### Scenario: Generated interfaces match the product

- **GIVEN** the explicit 10-factory product component catalog
- **WHEN** component schemas, OpenAPI, and frontend OpenAPI types are generated
- **THEN** they describe the exact 10 registered factories used by the product bootstrap with no orphaned uncomposed component schemas
- **AND** regeneration is reproducible

#### Scenario: Public catalog preservation

- **GIVEN** the package-owned registration functions of the 10 composed factories (SemEngine substrate, the absorbed agent runtime under `internal/agentic/`, and `internal/gateway/trajectory`) and the five framework payload owners (`message`, `agentic`, `storage/objectstore`, `pkg/lifecycle`, `graph/inference`)
- **WHEN** the product-owned catalog and payload registry are constructed without `componentregistry` or `payloadbuiltins`
- **THEN** every admitted component retains its metadata, schema, and port declarations
- **AND** all five framework payload owners and existing product payload owners retain registered payload type identities, concrete types returned by their factories, registration metadata and wire round-trip decoding contracts

#### Scenario: Boot vocabulary and logger preservation without unported helpers

- **GIVEN** the SemTeams composition root without `vocabulary/builtins`, `vocabulary/rulepacks`, or `pkg/logging`
- **WHEN** boot vocabulary registration (`internal/agentic/vocab.Register()` + `cmd/semteams/vocab.Register()`, `cmd/semteams/main.go:82-83`) and product-owned `setupLogger` run
- **THEN** every predicate referenced by the shipped bootstrap-wired rules and projection contracts satisfies `vocabulary.RequireDeclaredPredicate` with preserved `PredicateMetadata` (`Description`, `DataType`) while `vocabulary/rulepacks`-only predicates remain unregistered
- **AND** `setupLogger` preserves JSON/text stdout formatting, level filtering, `source > component > service > "system"` subject routing to `logs.<LEVEL>.<source>`, and `log-forwarder` `exclude_sources` prefix filtering, resolving `slog.LogValuer` attributes, keying `AddSource` on parsed debug level and bounding async NATS publish deadlines
- **AND** NATS log entries preserve the keys `timestamp`, `level`, `source`, `message` and optional `fields`

### Requirement: Single-authority extraction admission

An agent-contract extraction design SHALL measure production and test dependency closure, private dependencies and
concrete-type consumers at an exact frozen source revision before selecting its implementation boundary. The design
SHALL retain one authoritative concrete Go type family and identity-bearing shared values, including error sentinels,
across payload registration and consumers, preserve
source algorithms, meaningful tests and licensing, and distinguish engine-owned dependencies from agent-runtime
ownership. Unimplemented SemEngine APIs and generic durability SHALL remain named integration dependencies rather
than being replaced with speculative product-local primitives.

#### Scenario: Nominal type boundary crosses the proposed cut

- **GIVEN** a proposed extracted payload type and an upstream consumer of the original concrete Go type
- **WHEN** the extraction boundary is evaluated
- **THEN** the design SHALL identify the incompatible concrete-type relationship and choose a single-authority transition
- **AND** a separately defined lookalike type or type-alias facade SHALL NOT be represented as completed ownership transfer

#### Scenario: An error sentinel crosses the proposed cut

- **GIVEN** retained code comparing an exported agent-contract sentinel with `errors.Is`
- **WHEN** a design relocates the contract's definitions
- **THEN** it SHALL preserve the sentinel identity at that consumer boundary or migrate the consumer in the same cut
- **AND** a fresh error with the same text SHALL NOT be treated as equivalent authority

#### Scenario: Measured evidence has a limited build context

- **GIVEN** a dependency or consumer measurement with declared platform, tags and test scope
- **WHEN** its result supports extraction admission
- **THEN** the design SHALL retain exact source identities, commands, compiler errors and scope limitations
- **AND** failed or partial contexts SHALL NOT be counted as qualified closure

#### Scenario: Engine mechanism is not yet implemented

- **GIVEN** an agent recovery or rule-action dependency on an unsettled SemEngine contract
- **WHEN** the next implementation slice is proposed
- **THEN** the dependency and required proving checks SHALL remain explicit
- **AND** this design SHALL NOT claim a shipped engine API or authorize a competing generic journal

### Requirement: Configured model retry qualification

SemTeams SHALL qualify the existing model retry boundary through the product's component and payload setup and
public component manager, using each shipped bootstrap's model configuration with an explicitly external fixture
request input, isolated real NATS and a controlled local HTTP fixture. Qualification SHALL preserve shipped files,
retry settings, all other port fields and canonical upstream payload types, correlate requests and responses,
synchronize running state and response consumption before publication, and stop/join owned work before final
provider-call assertions. This requirement qualifies an isolated composed model; it adds no runtime retry or delivery
behavior and does not replace full-bootstrap admission checks.

#### Scenario: External fixture input is declared without changing the shipped contract

- **GIVEN** the model configuration derived from either shipped bootstrap
- **WHEN** the isolated model is composed with a fixture request publisher outside the component graph
- **THEN** qualification SHALL first assert the shipped `agent.request` input is required and non-external, then set only its `External` marker in the test copy
- **AND** it SHALL preserve input subjects, `Required`, stream, retry settings and output fields without adding a fake publisher component

#### Scenario: Production retry budget reaches successful completion

- **GIVEN** the shipped production model configuration with three total attempts and a non-streaming fixture returning HTTP 503, 503, then 200
- **WHEN** the running composed model receives a canonical upstream request through its configured AGENT stream port
- **THEN** qualification SHALL observe three HTTP attempts and decode a canonical upstream `AgentResponse` with matching request identity, expected response subject and successful content
- **AND** the response SHALL report `RetryCount: 2`

#### Scenario: Mock retry budget preserves its single-attempt boundary

- **GIVEN** the shipped mock model configuration with one total attempt and the same initially failing fixture
- **WHEN** the running composed model receives a canonical upstream request through its configured port
- **THEN** qualification SHALL observe one HTTP attempt and a correlated canonical upstream typed error response on the expected response subject
- **AND** the test SHALL NOT silently increase the mock retry budget to reach success

#### Scenario: Qualification detects configuration or registration regression

- **GIVEN** the composed-model qualification tests
- **WHEN** a controlled mutation reduces the production retry budget or removes the configured model factory
- **THEN** the relevant test SHALL fail on the changed behavior or missing composition boundary
- **AND** both mutations SHALL be restored before final qualification evidence is accepted

#### Scenario: Qualification scope stays explicit

- **GIVEN** passing synchronized local HTTP and NATS fixture tests
- **WHEN** their results are recorded
- **THEN** the evidence SHALL identify exact source/dependency inputs, commands, outcomes and test limitations
- **AND** it SHALL NOT claim streaming, live-provider quality, restart recovery, retained-state migration or exactly-once delivery

### Requirement: Composed loop first-request qualification

SemTeams SHALL qualify the task-to-first-model-request boundary using the shipped graph-ingest and agentic-loop
configuration, product registration/payload helpers, public managers and real local NATS. The qualification SHALL
preserve real graph ownership and identify configuration adaptations, observed runtime boundaries and evidence limits.
It SHALL NOT represent a composed first-request result as provider, continuation, recovery or future-engine qualification.

#### Scenario: Fixture publishers enter a real two-component composition

- **GIVEN** shipped graph-ingest and teams-loop parameters, platform, streams, subjects and budgets
- **WHEN** the qualification admits the isolated composition with fixture-owned input publishers
- **THEN** only truthful input External markers SHALL differ, with exact reversal to the original component configuration proved
- **AND** typed mutation and graph queries SHALL be served by the real graph owner rather than fabricated graph state or responders
- **AND** the evidence SHALL distinguish this composition from unchanged full-bootstrap admission

#### Scenario: A new root emits its first model request

- **GIVEN** both components have reached Started state and independently expected fixture values
- **WHEN** a canonical new-root task enters the loop
- **THEN** the qualification SHALL establish typed loop birth and capture the first canonical AgentRequest with matching task/loop/request identity
- **AND** it SHALL assert tool-choice mode/function name and complete response-format values against independent expectations
- **AND** it SHALL use bounded synchronization and cleanup, without inferring broker effect uniqueness or downstream provider behavior

#### Scenario: An independent fresh root omits both knobs

- **GIVEN** an earlier root carrying tool choice or response format on the same running loop component
- **WHEN** a separate new-root task omits both fields
- **THEN** its first request SHALL carry neither field
- **AND** the qualification SHALL NOT interpret this as same-loop nil-reset, continuation or run-inheritance proof
- **AND** live-source versus supplemental fixture classifications SHALL remain explicit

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

### Requirement: Engine-portable loaded rule corpus

Every loaded entity rule SHALL name the configured organisation as the first segment of `entity.pattern`. Every
loaded action SHALL state `max_iterations`; an action under a rule-level bound SHALL repeat that bound. These edits
SHALL be accepted by the frozen engine. Explicit default or existing-bound values SHALL preserve frozen behaviour;
explicit 0 SHALL permit repeated firings beyond three.

#### Scenario: A loaded rule omits the organisation

- **GIVEN** a loaded entity rule whose pattern's first segment is `*` or differs from `platform.org`
- **WHEN** the rule-corpus contract tests run
- **THEN** they fail and name the file and the expected pattern

#### Scenario: A loaded action has no explicit cap

- **GIVEN** a loaded rule action without `max_iterations`
- **WHEN** the rule-corpus contract tests run
- **THEN** they fail and name the file and the action

#### Scenario: A fourth pause/resume round on one run proceeds

- **GIVEN** one run entity that enters and leaves a clarification or tool-approval pause/resume rule five times
- **WHEN** the frozen evaluator runs those rules with their explicit `max_iterations: 0`
- **THEN** every action of those rules fires on all five entries
- **AND** an action with an explicit `max_iterations: 3` still stops after three

#### Scenario: A rule-level bound is stated on its action

- **GIVEN** a loaded rule with a rule-level `max_iterations`
- **WHEN** the rule-corpus contract tests run
- **THEN** its existing action carries the same value as an action `max_iterations`

### Requirement: Boot runs on the effective configuration

After the configuration manager starts, every product boot step SHALL read the effective configuration it holds:
stream creation, the service defaults, tool and pause wiring, and the services and platform given to the service
manager. Only initial load and validation, NATS connection, logger construction, and configuration-manager
construction and arbitration SHALL read the file. Defaults SHALL be applied in memory, never to the bucket.

#### Scenario: A stored configuration wins over the file

- **GIVEN** a configuration bucket whose stored services and components differ from the file at the same version
- **WHEN** the product boots over that bucket
- **THEN** the service manager receives the stored service map plus the service-manager and metrics defaults
- **AND** streams declared by stored components exist after boot
- **AND** tool and pause wiring use the stored component settings and the effective platform
- **AND** boot writes no default service to the bucket

#### Scenario: First boot

- **GIVEN** an empty configuration bucket
- **WHEN** the product boots
- **THEN** it creates the same streams and services as the file declares, with the minted platform ID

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

### Requirement: Stored rules apply before components start

The product SHALL apply the stored rule set to its one rule processor after the service manager builds the components
and before any component starts, and SHALL stop applying stored rules before it stops the services. A boot whose
stored rules cannot be read completely or are refused SHALL fail before any component starts.

#### Scenario: A rule disabled in storage does not fire after a restart

- **GIVEN** a rule enabled in the rule files and stored as disabled in the configuration bucket
- **WHEN** the product restarts and the rule's trigger is written after the rule processor starts
- **THEN** the rule's action does not run
- **AND** the stored disabled state is in effect before the rule processor binds its inputs

#### Scenario: A refused stored rule fails the boot

- **GIVEN** a stored rule the rule processor refuses
- **WHEN** the product boots
- **THEN** boot fails naming the rule, and no component has started

#### Scenario: Shutdown stops the services even when the rule manager's stop fails

- **GIVEN** a booted product, or a boot whose `StartAll` failed, and a rule manager whose `Stop` returns an error
- **WHEN** the product shuts down
- **THEN** it stops the rule manager first and still attempts to stop the services, each under a fresh bounded context, and reports both errors

### Requirement: SemEngine-only module graph

The product module SHALL depend on SemEngine and SHALL NOT import or require `github.com/c360studio/semstreams`.
Code absorbed from the frozen SemStreams pin SHALL keep its verified provenance against that pin.

#### Scenario: A SemStreams import is reintroduced

- **GIVEN** a Go import declaration importing `github.com/c360studio/semstreams` or a subpackage, in any `.go` file including test and build-tagged files, or a `go.mod` dependency directive reintroducing that module
- **WHEN** the contract tests run
- **THEN** the guard fails with the offending file named

#### Scenario: Provenance text naming SemStreams is allowed

- **GIVEN** a provenance constant, comment or fixture string naming `github.com/c360studio/semstreams` and no import or dependency directive of it
- **WHEN** the contract tests run
- **THEN** the guard passes, with no exemption list

#### Scenario: Absorbed provenance after the swap

- **GIVEN** `go.mod` no longer requires SemStreams
- **WHEN** the port manifest test runs
- **THEN** it obtains the frozen pin by version, verifies its `h1:` sum and MIT notice, and checks every recorded digest

### Requirement: Composed stack restart keeps state on the same store

The product SHALL, when stopped and booted as a fresh composition on the same JetStream store, read back the loop and
run facts and the stored rule set the previous boot persisted, SHALL start without a stream or consumer conflict, and
SHALL complete new work successfully after the restart.

#### Scenario: State written before a restart reads back after it

- **GIVEN** a booted product that completed a loop and its run, and a stored rule that differs from its file default
- **WHEN** the product is stopped and a fresh composition boots on the same broker store
- **THEN** the first loop's persisted record and the loop and run facts read back unchanged, and the stored rule, not the file default, is in effect
- **AND** startup succeeds with no stream or consumer conflict

#### Scenario: The restarted product completes new work

- **GIVEN** a product restarted on the same store
- **WHEN** a new loop is submitted
- **THEN** the loop's own state is `complete`; a failed or cancelled loop does not satisfy this scenario

### Requirement: Operator retry continues in a linked run

An operator `retry` SHALL start a new run R, keyed by a UUIDv5 of the failed loop, whose origin is `loop(R)` and whose
`agent.run.parent-entity-id` names the failed run. R SHALL start at planning (research) or the baseline (autoresearch)
with parent loop C, the root coordinator, and SHALL be stamped handed off only after publish. Invalid input or a failed
mint or link SHALL publish nothing. A repeat SHALL never publish into an R that left `dispatched`.

#### Scenario: Retried research planner completes its own run

- **WHEN** a research planner fails, its run is `failed`, and the operator posts `verb: "retry"` for it
- **THEN** a retry run whose origin is its own entry loop and whose parent link names the failed run reaches `completed`
- **AND** the coordinator's answer is delivered on the original request's channel, and the failed run stays `failed`

#### Scenario: Retried research gather restarts from planning

- **WHEN** a research gather fails and the operator retries it
- **THEN** a planner is spawned in the retry run, the fan-out and join run under that planner, and the retry run
  reaches `completed`
- **AND** the coordinator's answer is delivered on the original channel, and the failed run stays `failed`

#### Scenario: Retried autoresearch keeps its state and replies on the retry run

- **WHEN** an autoresearch baseline or a lineage-only step fails and the operator retries it
- **THEN** a baseline is spawned in the retry run, its cap and baseline land on the retry run, and the iterations are
  seeded and dispatched there
- **AND** an approved result, a mid-run clarification or a second failure is delivered on the original channel

#### Scenario: Root coordinator resolved through the parent-run chain

- **WHEN** the failed loop belongs to an earlier retry run
- **THEN** the handler follows `agent.run.parent-entity-id` for at most 32 hops to the root run whose single
  same-authority origin is a coordinator that decided the matching pack, and refuses otherwise

#### Scenario: Invalid input or failed setup spawns nothing

- **WHEN** the failed loop has no single live retryable role, a failed outcome or a single anchor, or minting the retry
  run or writing its parent link fails
- **THEN** the decision returns an error (HTTP 400 for invalid input) and no task is published

#### Scenario: Repeated decision never publishes into a started run

- **WHEN** the operator repeats `retry` for the same failed loop after its retry run has left `dispatched`
- **THEN** the decision is refused with HTTP 409 and no task is published

### Requirement: Operator-facing names carry the SemTeams identity

The product SHALL read its environment overrides under `SEMTEAMS_`, expect its container config at `/etc/semteams`,
and move each metric family formerly registered under `semstreams` to `semteams` with the same subsystem and name.
Before loading configuration it SHALL reject any of the eleven retired runtime keys present in the process
environment, naming each and its replacement, and SHALL ignore other keys, preserve help and version, and accept no
legacy aliases.

#### Scenario: A retired variable is still set

- **GIVEN** a valid configuration file and an environment that sets `SEMSTREAMS_NATS_URLS`
- **WHEN** startup validation runs
- **THEN** it fails before configuration loads, naming `SEMSTREAMS_NATS_URLS` and its replacement `SEMTEAMS_NATS_URLS`

#### Scenario: An unrelated or help-only start is not blocked

- **GIVEN** an environment that sets `SEMSTREAMS_ROOT` and none of the eleven retired runtime keys, or a start with `--help` while a retired key is set
- **WHEN** startup validation runs
- **THEN** it does not fail on account of those keys

#### Scenario: Only SemTeams variables are set

- **GIVEN** an environment that sets `SEMTEAMS_LOG_LEVEL=debug` and no `SEMSTREAMS_` variable
- **WHEN** flags are parsed with no `--log-level` argument
- **THEN** the effective log level is `debug`

#### Scenario: An agent-runtime metric is registered

- **GIVEN** the agent runtime's metrics registered on a Prometheus registry
- **WHEN** the registry is gathered
- **THEN** each family formerly registered under `semstreams` is gathered as `semteams_` with the same subsystem and name

### Requirement: A stop signal bounds startup only

The product SHALL start its services under a context that ends on SIGINT or SIGTERM, and SHALL then stop the rule
manager and the services under separate fresh bounded contexts. Each absorbed agent-runtime component and the milestone
service SHALL do its setup under the context given to `Start`, and SHALL run its continuing work under its own context,
which only a failed start's rollback or `Stop` ends.

#### Scenario: A stop signal arrives while a component is starting

- **GIVEN** a boot in which one component's `Start` waits until its context ends
- **WHEN** the stop signal arrives
- **THEN** startup fails, and its rollback may stop started services before the start call returns
- **AND** the product then stops the rule manager and after it the services, each under a fresh bounded context
- **AND** the process reports the startup error and does not exit with success

#### Scenario: The start context ends after a completed start

- **GIVEN** a started `agentic-loop`, `agentic-dispatch`, `agentic-model`, `agentic-tools` or milestone service
- **WHEN** the context given to its `Start` ends
- **THEN** its consumers' handler contexts stay live and its background work continues
- **AND** `Stop` ends them after asking its consumers to drain

#### Scenario: The start context ends during a start

- **GIVEN** one of those components acquiring its resources
- **WHEN** the context given to its `Start` ends, even as the last acquisition succeeds
- **THEN** `Start` returns that context's own error, a deadline as a deadline, and its rollback releases what it acquired
- **AND** each rollback has one fresh five-second budget shared by its cleanup steps, with no such time guaranteed to an individual delivery
- **AND** a handle the rollback could not release within its budget is kept for a later `Stop`
- **AND** the component does not report itself running
- **AND** a delivery already being handled is not cancelled before the rollback begins

### Requirement: The proxy files route every backend path the browser calls

Each Caddyfile in `ui/` SHALL send every backend path that the browser code calls to the backend, with the caller's cookie.
`ui/Caddyfile` and `ui/Caddyfile.dev` SHALL open no message-log address other than `/message-logger/entries`. A UI test SHALL
fail when browser code names an address that a Caddyfile does not route and that is not known to be something else.

#### Scenario: Runs behind the production-like proxy

- **GIVEN** SemTeams served through `ui/Caddyfile`
- **WHEN** the page asks for graph facts, a loop's timeline, a GraphQL query or the message list
- **THEN** each request reaches the backend with the caller's cookie, GraphQL at `/graph-gateway/graphql`
- **AND** the page at `/graph` still comes from the UI server

#### Scenario: Reading the message log

- **GIVEN** SemTeams served through `ui/Caddyfile` with sign-in on
- **WHEN** a person without the read role on all programs asks for the message list
- **THEN** the backend answers 403
- **AND** a request for any other message-log address never reaches the backend through that proxy

#### Scenario: A new path nobody routed

- **GIVEN** browser code that calls a backend path which one Caddyfile does not route
- **WHEN** the UI tests run
- **THEN** they fail and name the file, the path and that Caddyfile

