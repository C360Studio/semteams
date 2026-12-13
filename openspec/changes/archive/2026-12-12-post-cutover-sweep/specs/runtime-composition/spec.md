## MODIFIED Requirements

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
