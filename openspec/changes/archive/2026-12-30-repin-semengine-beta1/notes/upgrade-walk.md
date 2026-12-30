# SemEngine beta.1 upgrade page, item by item (#493, task 4.3)

Source: `docs/upgrade-to-beta.1.md` at SemEngine `v0.1.0-beta.1`. One line per table row, in the page's order. "Fresh NATS
(owner ruling)" is [the ruling on D1](https://github.com/C360Studio/semteams/pull/510#issuecomment-8227224512): state
left by an earlier version is not supported.

## Changes that fail without a clear error

| Item | Result | Change or reason |
| --- | --- | --- |
| A `model_registry` that relies on `defaults.model` for a capability with no entry in `capabilities` (alpha.19) | Does not apply | Every capability the wired rules name (`coordinator`, `research`, `reviewing`, `general`) is bound in both configs. Intent classification is unbound and asks `GetDefault` itself (`internal/agentic/dispatch/intent_classifier.go:182`); only its timeout changes, to its own 15 s default. |
| A NATS user limited to listed subjects (alpha.21) | Does not apply | The shipped NATS configurations define no users or permissions (`ui/nats-server.conf`). |
| Dashboards, alerts and scripts that read one of seven metrics (alpha.21) | Does not apply | Nothing here reads the old names. Our dashboards still query older `semstreams_*` names (#475). |
| The same, for three rule metrics (alpha.22) | Does not apply | Nothing here reads these metrics (`git grep`). |
| A `security` block with a misspelled key (alpha.21) | Does not apply | Neither config has a `security` block. |
| A Go caller that passes `workqueue` in `StreamAutoCreateConfig.Retention` (alpha.21) | Does not apply | No code sets `StreamAutoCreateConfig`; consumers use `AutoCreate: false`. |
| Stored rules moved to a mistyped pack ID (alpha.21) | Does not apply | Fresh NATS (owner ruling). |
| `searchGraph` or `mergedSearch` with an embedding service that takes over 4 s (alpha.22) | Does not apply | No embedding component is configured and nothing calls either query. |
| Every graph-ingest (alpha.22) | Applies | No change needed. No readiness alert or probe of graph-ingest exists here (compose probes `/health`). |
| A configuration bucket with a key such as `nats.x` or `model_registry.x` (alpha.22) | Does not apply | Fresh NATS (owner ruling). |
| A program that reads `nats.urls` from the configuration bucket (alpha.23) | Does not apply | `createNATSClient` reads the file configuration (`cmd/semteams/main.go`). |
| A NATS URL that ever held a password or token (alpha.23) | Does not apply | Fresh NATS (owner ruling). |
| A rule whose template fills a `publish` subject that is now refused (alpha.23, alpha.24) | Does not apply | No rule has a `publish` action; the rules publish with `publish_agent` to fixed `agent.task.*` subjects. |
| An `archival_streams` entry for `MAX_DELIVERY_EVENTS` (alpha.23) | Does not apply | No `archival_streams` in either config. |
| A `streams` entry without `subjects`, for a new stream of your own (alpha.24) | Does not apply | `USER`, `AGENT` and `TOOL` all list subjects. |
| A stream whose `duplicates` was misspelled or `0s` (alpha.24) | Does not apply | No stream sets `duplicates`. |
| A rule pack that can write the graph, in a program or a test without graph-ingest. With `enable_graph_integration` on, most packs that only publish count too (beta.1) | Applies | No change needed. The product starts graph-ingest and the rule processor together; no integration test logged the wait running out. |

## Order of the rollout

Steps 1 and 2 are done here (build with test tags, `composition.Validate`). Steps 3 to 7 and going back concern a
deployment that ran before: does not apply, fresh NATS (owner ruling).

## v0.1.0-alpha.17

| Item | Result | Change or reason |
| --- | --- | --- |
| A program that builds its own service registry instead of calling `service.RegisterAll` | Does not apply | `main.go` calls `service.RegisterAll`, which registers the observer. It stays on (D4). |
| A program with no NATS client, or without the `MAX_DELIVERY_EVENTS` stream | Does not apply | The product has a NATS client, and `EnsureStreams` creates the stream. |
| A NATS user limited to listed subjects | Does not apply | No NATS users or permissions are configured. |

## v0.1.0-alpha.17.1

| Item | Result | Change or reason |
| --- | --- | --- |
| Go code with a struct literal without field names of `service.Dependencies` or `service.ManagerConfig`; from alpha.21 also `config.Config`, from alpha.24 graph-gateway's `Config` | Does not apply | All such literals name their fields; the build passes. |
| Anyone who ran an earlier version with a credential in a NATS URL | Does not apply | Fresh NATS (owner ruling). |

## v0.1.0-alpha.18

| Item | Result | Change or reason |
| --- | --- | --- |
| A product that registers a predicate or an entity type twice with different details, or one that SemEngine registers too | Does not apply | No registration is refused in any test. SemEngine's `vocabulary/MIGRATION.md` lists SemTeams as unaffected. |
| Callers of the graph-index and graph-ingest request verbs | Applies | No change needed. The callers (lessons, todos, entity reads) pass their integration tests against beta.1. |
| A configuration with two graph-lexical instances | Does not apply | No graph-lexical in either config. |
| A graph-ingest or objectstore JetStream input with `ack_policy` `all` or `none` | Does not apply | Neither component has a JetStream input with an `ack_policy` in our configs. |
| A check that compares the warnings at start with a list | Does not apply | No committed list of warnings changed; the composition contract test passes. |

## v0.1.0-alpha.19

| Item | Result | Change or reason |
| --- | --- | --- |
| Go code that uses a removed symbol (next table) | Applies | See the next table. |
| Callers of `model.Watch` | Does not apply | No caller. |
| A JetStream port with `deliver_policy: by_start_time` | Does not apply | No port sets it. |
| Go code that sets `DeliverPolicy` or `AckPolicy` in `natsclient.StreamConsumerConfig` | Does not apply | Values in code are `explicit`, `new` and `last`, all known names. |
| A component `config` with a key in another letter case, such as `Bucket_Name` | Does not apply | Both configs load and pass `composition.Validate`. |

| Item | Result | Change or reason |
| --- | --- | --- |
| `natsclient.(*Client).CreateStream` | Does not apply | No caller. The `CreateStream` matches are our test fixture (`internal/natstest`) and nats.go. |
| graph-ingest's `(*Component).CreateEntity` | Applies | Three integration tests now create the entity with `internal/agentic/graphmutation.Client.Create`. |
| `ListCapabilities` on `model.Registry` and `model.RegistryReader`; `model.HealthAwareRegistry`, `model.ComposeHealth` | Does not apply | No caller. |
| `graph/readiness`: `Watcher`, `NewWatcher`, `BucketSource` | Does not apply | No caller. |
| `graph.Provider`, `message.BinaryStorable`, `message.BinaryContent`, `types.Keyable` | Does not apply | No caller. |

## v0.1.0-alpha.21

| Item | Result | Change or reason |
| --- | --- | --- |
| A configuration with a key SemEngine does not declare, `_comment` and `$schema` included, at the top level or inside `platform`, `nats`, `streams`, `archival_streams`, `components`, `security` or `model_registry` | Applies | `tier` deleted, `model_registry` notes moved under `product` in both configs (D2). No version raise: fresh NATS (owner ruling). |
| A stream or port with `retention: work_queue`, or another unknown `retention` or `storage` | Does not apply | Neither is set to an unknown value. |
| Go code that passes `work_queue` in `natsclient.StreamAutoCreateConfig` | Does not apply | No code sets it. |
| A program that builds a `rule.ConfigManager` | Applies | `rulePackID` is passed in `cmd/semteams/main.go`. Moving stored rules: fresh NATS (owner ruling). `rule_restart_integration_test.go` writes the new key. |
| Callers of `component.SafeUnmarshal` or `component.Validatable` | Does not apply | No caller. |
| Callers of `natsclient.WaitForBucket` | Does not apply | No caller. |
| Callers of `natsclient.ValidateHeartbeatDeliveryPolicy` | Applies | All callers use `explicit`. The loop's inputs that settle without this check now refuse other values themselves (D5). |

### Metrics

| Item | Result | Change or reason |
| --- | --- | --- |
| `semengine_datamanager_entities_updated_total` | Does not apply | Nothing here reads these metrics (`git grep`). |
| `dispatch_queue_wait_seconds` | Does not apply | No reference in this repository. |
| `dispatch_processing_duration_seconds` | Does not apply | No reference in this repository. |
| `dispatch_queue_depth` | Does not apply | No reference in this repository. |
| `dispatch_inflight` | Does not apply | No reference in this repository. |
| `dispatch_submitted_total` | Does not apply | No reference in this repository. |
| `dispatch_completed_total` | Does not apply | No reference in this repository. |

## v0.1.0-alpha.22

| Item | Result | Change or reason |
| --- | --- | --- |
| A JetStream port that sets `retention`, `storage`, `replicas`, `retention_days` or `max_size_gb` to another value than the stream's declaration (its `streams` entry, or SemEngine's own), or where the declaration leaves it out | Does not apply | No port sets these fields. |
| A stream with a `max_age` that is not a duration, or above `106751d` | Does not apply | `max_age` is `1h` or `24h`. |
| A stored `services.<name>` with a key in another letter case, such as `Enabled` | Does not apply | Fresh NATS (owner ruling). |

## v0.1.0-alpha.23

| Item | Result | Change or reason |
| --- | --- | --- |
| A rule that publishes to a subject that starts with `$`, is in `graph.mutation.>`, or has an empty part | Does not apply | No rule has a `publish` action, and `publish_agent` subjects are `agent.task.*`. |
| A component with an output port on a subject that starts with `$` | Does not apply | No output port starts with `$`. |
| A JetStream output port that can publish a subject its stream does not store, or an input port with a subject that matches nothing the stream stores | Does not apply | `composition.Validate` reports no error on either config. |
| An `archival_streams` entry for `MAX_DELIVERY_EVENTS` | Does not apply | No `archival_streams` in either config. |
| A stream with a negative `replicas`, or `duplicates` that is not a duration | Does not apply | No stream sets either field. |
| Clients of the message logger's key-value routes | Does not apply | Nothing here reads those routes. The generated OpenAPI file and UI types gain their 403. |

## v0.1.0-alpha.24

| Item | Result | Change or reason |
| --- | --- | --- |
| A configuration with `security.tls.server` enabled, also when only for metrics or the websocket output | Does not apply | No TLS configuration. |
| The same, with health probes on the main port | Does not apply | No TLS configuration. |
| The same, with files that cannot be applied, such as a key of another certificate | Does not apply | No TLS configuration. |
| Clients of graph-gateway | Does not apply | The UI sends three small queries (`ui/src/lib/services/graphApi.ts`), far below the limits. |
| Clients that compare the text of a graph-gateway answer | Does not apply | The UI reads fields by name. |
| A product that commits the generated component schemas | Applies | `schemas/graph-gateway.v1.json` regenerated. |
| A rule that publishes to `rule-deadline.>` | Does not apply | No rule publishes there. |
| Streams with malformed, repeated or overlapping subjects, within one stream or between two, SemEngine's own included | Does not apply | Subjects are distinct; `composition.Validate` reports no error. |
| A `streams` entry without `subjects` that relied on resetting an existing stream to its own name | Does not apply | All entries list subjects. |

## v0.1.0-beta.1

| Item | Result | Change or reason |
| --- | --- | --- |
| Every program that imports SemEngine | Applies | `go 1.27.5` in `go.mod`, which CI reads, and in the three Dockerfiles. |
| Clients of graph-gateway that send a number for a `String` argument, or `null` for a required one | Does not apply | The UI sends strings for `String` arguments and no `null`. |
| Code and tests that match the text of a JSON error | Does not apply | No test matches Go's JSON error text; the unit and integration tests pass. |
