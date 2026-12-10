# SemEngine Port Source-to-Destination Manifest and Adaptation Blueprint

This directory contains the machine-verified SHA-256 provenance manifest (`manifest.json`) and Milestone 2 engineering blueprint (`#402`, Epic `#412`) for absorbing the agent runtime and trimmed GraphQL gateway from frozen SemStreams `v1.0.0-beta.162.0.20260930150212-8b99efe9c66a` (`8b99efe9c66a4faa4fa509f9f62cc6bad8392128`) into SemTeams under [ADR-061](../../adr/061-agent-runtime-ownership-and-observable-work.md) and [ADR-062](../../adr/062-agent-contract-extraction-boundary.md).

> **Current runtime truth vs. Milestone 2 target:** On `main`, SemTeams runs against frozen SemStreams `v1.0.0-beta.162.0.20260930150212-8b99efe9c66a`, with `research` and `autoresearch` live and dev category packs (`create-change`, `proof-readiness`, `dev-from-task`, `dev-via-test`) parked per [ADR-058](../../adr/058-beta159-realignment-and-demo-lane-focus.md). Nothing here copies runtime code or changes `go.mod`, bootstrap configs, schemas, OpenAPI, or UI behavior on `main`. Under the owner rulings of 2026-12-04 (recorded on `#412`) and 2026-12-10 (`#446`) the port targets SemEngine `v0.1.0-alpha.16` (`fc5b464e9a921702b0ab50a9589830023b2132f5`) and lands on `main`, one green PR at a time (`#404`–`#407`, `#287`), not on an exclusive branch; `semengine#24` is waived as a ready-to-pin gate and stays open upstream. The units below are the blueprint those PRs follow. The checkpoints are `#437` (alpha.11, where the units below were measured) and `#446` (alpha.16); see [`../semengine-port-ledger.md`](../semengine-port-ledger.md) for the verified symbol, config and boot adaptations, and its "Alpha.16 checkpoint" section for what changed since. At alpha.16 every absorbed processor's `Health()` must emit a `component.HealthState` (`running`, `degraded`, `stopped`), not the `string` and lost-ownership words the frozen code uses (`#404`).

## Regenerating and verifying the manifest

`scripts/generate-semengine-port-manifest.go` is a `//go:build ignore`, Go-stdlib-only provenance verifier and AST analyzer. It queries `go list -m -json github.com/c360studio/semstreams` (rejecting any `go.mod` `replace` directive or version/`h1:` drift), verifies the upstream MIT `LICENSE`, walks all 21 absorbed units deterministically, asserts zero AST imports of excluded donor packages (`agentic/identity`, `agentic/research`, `pkg/fusion`), and classifies every external `github.com/c360studio/semstreams/...` import fail-closed.

```sh
# Emit the generated Markdown summary block and refresh manifest.json
go run ./scripts/generate-semengine-port-manifest.go -write-json docs/migrations/semengine-port-manifest/manifest.json

# Emit deterministic JSON to stdout
go run ./scripts/generate-semengine-port-manifest.go -format=json

# Independent shell verification of any verbatim-copy file (e.g., upstream MIT LICENSE)
MODDIR=$(go list -m -f '{{.Dir}}' github.com/c360studio/semstreams)
shasum -a 256 "$MODDIR/LICENSE"

# Run contract + mutation-sensitivity verification
go test ./test/contract/... -run TestSemEnginePortManifest
```

<!-- BEGIN GENERATED MANIFEST SUMMARY -->

### Provenance summary

- Frozen donor module: `github.com/c360studio/semstreams v1.0.0-beta.162.0.20260930150212-8b99efe9c66a` (`8b99efe9c66a4faa4fa509f9f62cc6bad8392128`, `h1:WAlGLMjE/3EnYyeoqounCfYnVyIB3igMlG+FLP1Iq+o=`)
- Upstream MIT `LICENSE`: `LICENSE` -> `internal/agentic/LICENSE` (`1061` bytes, SHA-256 `f04755968ca6dc99d31430e02ff6db65032586f7ddd5f955e86e2df31310a478`, `Copyright (c) 2025 C360`, verified: `true`)
- Absorbed units: **21** units, **549** manifest files (**182** prod `.go`, **347** `_test.go`, **20** non-Go docs/fixtures/license; **6422308** bytes total)
- Internal cross-unit import edges rewritten to `github.com/c360studio/semteams/internal/...`: **577**
- Required new Milestone 2 files tracked alongside absorbed units: **3** (`internal/agentic/graphmutation/client.go`, `internal/agentic/looptoken/token_test.go`, `internal/agentic/rulefamily/register.go`)

### 21 absorbed units (`8b99efe9c66a` -> `internal/...`)

| Unit | Frozen SemStreams source | SemTeams `internal/` destination | Prod `.go` | `_test.go` | Non-Go | Bytes | Adaptation class | Issue |
| --- | --- | --- | ---: | ---: | ---: | ---: | --- | --- |
| `agentic` | `agentic` | `internal/agentic` | 23 | 32 | 1 | 540227 | `structural-adaptation` | `#404` |
| `agentic/agentrun` | `agentic/agentrun` | `internal/agentic/agentrun` | 3 | 10 | 0 | 185636 | `structural-adaptation` | `#404` |
| `service/milestone_slice` | `service/milestone_*.go` | `internal/agentic/milestone` | 1 | 2 | 0 | 23115 | `structural-adaptation` | `#404` |
| `vocabulary/agentic` | `vocabulary/agentic` | `internal/agentic/vocab` | 4 | 1 | 0 | 114999 | `verbatim-plus-import-rewrite` | `#404` |
| `internal/looptoken` | `internal/looptoken` | `internal/agentic/looptoken` | 1 | 0 | 0 | 1980 | `verbatim-copy` | `#404` |
| `persona` | `persona` | `internal/persona` | 4 | 4 | 0 | 47775 | `structural-adaptation` | `#404` |
| `internal/deliverylane` | `internal/deliverylane` | `internal/agentic/deliverylane` | 1 | 2 | 0 | 33616 | `verbatim-plus-import-rewrite` | `#404` |
| `internal/agentterminal` | `internal/agentterminal` | `internal/agentic/agentterminal` | 1 | 1 | 0 | 14398 | `verbatim-plus-import-rewrite` | `#404` |
| `model/wire` | `model/wire` | `internal/agentic/modelwire` | 7 | 6 | 7 | 70942 | `verbatim-copy` | `#404` |
| `model/wire/responses` | `model/wire/responses` | `internal/agentic/modelwire/responses` | 9 | 3 | 5 | 98708 | `verbatim-plus-import-rewrite` | `#404` |
| `processor/agentic-loop` | `processor/agentic-loop` | `internal/agentic/loop` | 31 | 124 | 1 | 2456476 | `structural-adaptation` | `#404` |
| `processor/agentic-loop/internal/loopbucket` | `processor/agentic-loop/internal/loopbucket` | `internal/agentic/loop/internal/loopbucket` | 1 | 1 | 0 | 7104 | `verbatim-copy` | `#404` |
| `processor/agentic-loop/internal/looprequest` | `processor/agentic-loop/internal/looprequest` | `internal/agentic/loop/internal/looprequest` | 1 | 2 | 0 | 13680 | `verbatim-copy` | `#404` |
| `processor/agentic-loop/lessonmatch` | `processor/agentic-loop/lessonmatch` | `internal/agentic/loop/lessonmatch` | 1 | 2 | 0 | 23950 | `verbatim-copy` | `#404` |
| `processor/agentic-loop/prompt` | `processor/agentic-loop/prompt` | `internal/agentic/loop/prompt` | 3 | 2 | 0 | 22251 | `verbatim-copy` | `#404` |
| `processor/agentic-dispatch` | `processor/agentic-dispatch` | `internal/agentic/dispatch` | 19 | 43 | 1 | 792128 | `structural-adaptation` | `#404` |
| `processor/agentic-model` | `processor/agentic-model` | `internal/agentic/model` | 23 | 36 | 1 | 582127 | `structural-adaptation` | `#404` |
| `processor/agentic-tools` | `processor/agentic-tools` | `internal/agentic/tools` | 20 | 47 | 1 | 703148 | `structural-adaptation` | `#404` |
| `processor/agentic-tools/executors` | `processor/agentic-tools/executors` | `internal/agentic/tools/executors` | 24 | 17 | 0 | 382474 | `structural-adaptation` | `#404` |
| `processor/agentic-tools/runner` | `processor/agentic-tools/runner` | `internal/agentic/tools/runner` | 1 | 1 | 0 | 14216 | `verbatim-copy` | `#404` |
| `gateway/graph-gateway` | `gateway/graph-gateway` | `internal/gateway/trajectory` | 4 | 11 | 2 | 292297 | `replace-with-trimmed-implementation` | `#406` |

### Excluded donor subpackages under `agentic/` (zero-import verified)

| Excluded donor subpath | Donor prod `.go` | Donor `_test.go` | Disposition |
| --- | ---: | ---: | --- |
| `agentic/identity` | 6 | 3 | Excluded — 0 AST imports in SemTeams or the 21 absorbed units at 8b99efe9c66a; DID/credential experiment outside ADR-061 runtime scope |
| `agentic/research` | 11 | 2 | Excluded — 0 AST imports in SemTeams or the 21 absorbed units at 8b99efe9c66a (sole importer of unported pkg/fusion; used only by uncomposed research-graph-* processors) |

### Required new Milestone 2 files

| Destination file | Issue | Obligation |
| --- | --- | --- |
| `internal/agentic/graphmutation/client.go` | `#404` | Narrow NATS graph.mutation.> helper over InterfaceType semengine.graph.mutation and semengine/graph.{CreateEntityRequest,AppendTriplesRequest,EntityMutationResponse} stamping ADR-110 Source and Timestamp |
| `internal/agentic/looptoken/token_test.go` | `#404` | Direct unit test required because upstream internal/looptoken/token.go ships with 0 *_test.go files at 8b99efe9c66a |
| `internal/agentic/rulefamily/register.go` | `#405` | Registers publish_agent action family onto semengine/processor/rule through rule.RegisterWith (rule.Extensions.Handlers, processor/rule/register.go:45) without introducing a local generic execution journal while semengine#24 is open |

### External `semstreams/...` imports across absorbed units (34 paths, fail-closed)

| SemStreams import subpath | Absorbed prod `.go` | Absorbed `_test.go` | Category | Milestone 2 target / replacement | Issue |
| --- | ---: | ---: | --- | --- | --- |
| `component` | 36 | 87 | `semengine_main` | `github.com/c360studio/semengine/component` | `#404, #406` |
| `composition` | 1 | 1 | `semengine_main` | `github.com/c360studio/semengine/composition` | `#404` |
| `config` | 1 | 2 | `semengine_main` | `github.com/c360studio/semengine/config` | `#404` |
| `gateway` | 1 | 0 | `drop_in_trimmed_gateway` | `not imported by internal/gateway/trajectory` | `#406` |
| `graph` | 15 | 31 | `semengine_main` | `github.com/c360studio/semengine/graph` | `#404, #406` |
| `graph/inference` | 2 | 1 | `drop_in_trimmed_gateway` | `not imported by internal/gateway/trajectory` | `#406` |
| `graph/llm` | 2 | 2 | `semteams_local_adapter` | `github.com/c360studio/semteams/internal/agentic/modelwire + github.com/c360studio/semengine/model` | `#404` |
| `graph/query` | 1 | 1 | `semengine_main` | `github.com/c360studio/semengine/graph/query` | `#406` |
| `graph/readiness` | 2 | 2 | `drop_in_trimmed_gateway` | `not imported by internal/gateway/trajectory` | `#406` |
| `health` | 1 | 1 | `semengine_main` | `github.com/c360studio/semengine/health` | `#404` |
| `internal/graphmutation` | 5 | 2 | `semteams_local_adapter` | `github.com/c360studio/semteams/internal/agentic/graphmutation` | `#404` |
| `internal/lifecyclecleanup` | 6 | 0 | `semengine_promoted_pkg` | `github.com/c360studio/semengine/pkg/lifecyclecleanup` | `#404, #287` |
| `internal/semantictest` | 0 | 1 | `test_only_rewire` | `inline 6-part EntityID / 3-part Predicate helper in loop/graph_writer_test.go` | `#404` |
| `message` | 40 | 92 | `semengine_main` | `github.com/c360studio/semengine/message` | `#404, #406` |
| `metric` | 5 | 31 | `semengine_main` | `github.com/c360studio/semengine/metric` | `#404` |
| `model` | 8 | 30 | `semengine_main` | `github.com/c360studio/semengine/model` | `#404` |
| `natsclient` | 38 | 121 | `semengine_main` | `github.com/c360studio/semengine/natsclient (+ internal/natstest in *_test.go)` | `#404, #406` |
| `payloadbuiltins` | 0 | 42 | `test_only_rewire` | `github.com/c360studio/semteams/internal/runtimecatalog.RegisterPayloads` | `#404` |
| `payloadregistry` | 2 | 15 | `semengine_main` | `github.com/c360studio/semengine/payloadregistry` | `#404` |
| `pkg/errs` | 48 | 46 | `semengine_main` | `github.com/c360studio/semengine/pkg/errs` | `#404, #406` |
| `pkg/graphview` | 2 | 6 | `semengine_main` | `github.com/c360studio/semengine/pkg/graphview` | `#404` |
| `pkg/lifecycle` | 2 | 6 | `semengine_main` | `github.com/c360studio/semengine/pkg/lifecycle` | `#404, #405` |
| `pkg/projection` | 4 | 6 | `semengine_main` | `github.com/c360studio/semengine/pkg/projection` | `#404` |
| `pkg/projection/contract` | 3 | 0 | `semengine_main` | `github.com/c360studio/semengine/pkg/projection/contract` | `#404` |
| `pkg/types` | 6 | 7 | `semengine_main` | `github.com/c360studio/semengine/pkg/types` | `#404` |
| `processor/gated-dag` | 0 | 1 | `test_only_rewire` | `inline string constant in internal/agentic/entity_ids_semantics_test.go` | `#404` |
| `processor/graph-ingest` | 0 | 4 | `semengine_main` | `github.com/c360studio/semengine/processor/graph-ingest` | `#404` |
| `processor/rule` | 1 | 2 | `semengine_rule_core` | `github.com/c360studio/semengine/processor/rule` | `#404, #405` |
| `service` | 3 | 0 | `semengine_main` | `github.com/c360studio/semengine/service` | `#404, #406` |
| `storage` | 1 | 1 | `semengine_main` | `github.com/c360studio/semengine/storage` | `#404` |
| `storage/storeregistry` | 1 | 4 | `semengine_main` | `github.com/c360studio/semengine/storage/storeregistry` | `#404` |
| `types` | 7 | 20 | `semengine_main` | `github.com/c360studio/semengine/types` | `#404` |
| `vocabulary` | 6 | 4 | `semengine_main` | `github.com/c360studio/semengine/vocabulary` | `#404` |
| `vocabulary/builtins` | 0 | 3 | `test_only_rewire` | `github.com/c360studio/semteams/internal/agentic/vocab.Register()` | `#404` |

<!-- END GENERATED MANIFEST SUMMARY -->

## Milestone 2 engineering blueprint (`D1`–`D4`)

### D1 — `internal/` package layout and MIT license preservation

All 21 absorbed units land under `internal/` so `github.com/c360studio/semteams` exports zero accidental public Go runtime packages (SemDev absorbs its own copy per [ADR-061 §2](../../adr/061-agent-runtime-ownership-and-observable-work.md)).

- **MIT copyright preservation (`#404`):** Copy frozen SemStreams `LICENSE` (`SHA-256 f04755968ca6dc99d31430e02ff6db65032586f7ddd5f955e86e2df31310a478`) verbatim to `internal/agentic/LICENSE`, preserving `"Copyright (c) 2025 C360"` and the MIT permission notice alongside SemTeams's root `LICENSE`.
- **Excluded donor subpackages:** `agentic/identity` and `agentic/research` stay out of SemTeams (`0` imports in SemTeams or the 21 absorbed units; `agentic/research` is the sole importer of unported `pkg/fusion`).
- **Import-path rewrite table (`577` internal cross-unit edges):**
  - `github.com/c360studio/semstreams/agentic` -> `github.com/c360studio/semteams/internal/agentic`
  - `github.com/c360studio/semstreams/agentic/agentrun` -> `github.com/c360studio/semteams/internal/agentic/agentrun`
  - `service/milestone_*.go` (`NewMilestoneService`) -> `github.com/c360studio/semteams/internal/agentic/milestone` (`milestone.NewService`)
  - `github.com/c360studio/semstreams/vocabulary/agentic` -> `github.com/c360studio/semteams/internal/agentic/vocab`
  - `github.com/c360studio/semstreams/internal/looptoken` -> `github.com/c360studio/semteams/internal/agentic/looptoken` (+ new `token_test.go`)
  - `github.com/c360studio/semstreams/persona` -> `github.com/c360studio/semteams/internal/persona`
  - `github.com/c360studio/semstreams/internal/deliverylane` -> `github.com/c360studio/semteams/internal/agentic/deliverylane`
  - `github.com/c360studio/semstreams/internal/agentterminal` -> `github.com/c360studio/semteams/internal/agentic/agentterminal`
  - `github.com/c360studio/semstreams/model/wire` -> `github.com/c360studio/semteams/internal/agentic/modelwire`
  - `github.com/c360studio/semstreams/model/wire/responses` -> `github.com/c360studio/semteams/internal/agentic/modelwire/responses`
  - `github.com/c360studio/semstreams/processor/agentic-loop` (+ `internal/loopbucket`, `internal/looprequest`, `lessonmatch`, `prompt`) -> `github.com/c360studio/semteams/internal/agentic/loop` (+ matching subpackages)
  - `github.com/c360studio/semstreams/processor/agentic-dispatch` -> `github.com/c360studio/semteams/internal/agentic/dispatch`
  - `github.com/c360studio/semstreams/processor/agentic-model` -> `github.com/c360studio/semteams/internal/agentic/model`
  - `github.com/c360studio/semstreams/processor/agentic-tools` (+ `executors`, `runner`) -> `github.com/c360studio/semteams/internal/agentic/tools` (+ `executors`, `runner`)
  - `github.com/c360studio/semstreams/gateway/graph-gateway` -> `github.com/c360studio/semengine/gateway/graph-gateway` (`#404`); its strict trajectory page check was adapted into `github.com/c360studio/semteams/internal/gateway/trajectory` (`#406`, D4)

### D2 — Explicit `ExecutorRegistry` dependency injection (`semengine#29`, `#404`, `#407`)

`semengine/component.Dependencies` drops `ToolRegistry` (`C360Studio/semengine#29`). SemTeams replaces ambient `Dependencies.ToolRegistry` lookup with explicit catalog closure injection:

| Call site | Frozen SemStreams `8b99efe9` seam | Milestone 2 SemTeams contract |
| --- | --- | --- |
| `internal/agentic` | Implicit `interface{ ListTools() []agentic.ToolDefinition }` duplicated in `loop` and `dispatch` | Export `type ToolRegistryReader interface { ListTools() []ToolDefinition }` in `internal/agentic` (`*tools.ExecutorRegistry` satisfies it directly) |
| `internal/agentic/tools` | Reads `deps.ToolRegistry` inside `NewComponent` (`processor/agentic-tools/component.go:51,168`) | `RegisterWithExecutorRegistry(reg *component.Registry, shared *ExecutorRegistry) error` (`Register(reg)` delegates with `nil` for schema-only callers) |
| `internal/agentic/loop` | Type-asserts `deps.ToolRegistry` (`processor/agentic-loop/component.go:393`) | `RegisterWithToolRegistry(reg *component.Registry, shared agentic.ToolRegistryReader) error` (`Register(reg)` delegates with `nil`) |
| `internal/agentic/dispatch` | Type-asserts `deps.ToolRegistry` (`processor/agentic-dispatch/component.go:45,60`) | `RegisterWithToolRegistry(reg *component.Registry, shared agentic.ToolRegistryReader) error` (`Register(reg)` delegates with `nil`) |
| `internal/runtimecatalog` | `RegisterComponents(reg *component.Registry) error` | `RegisterComponents(reg *component.Registry, tools *agentictools.ExecutorRegistry) error` plus `RegisterSchemaComponents(reg *component.Registry) error` (passes `nil` for `cmd/openapi-generator` and offline schema tests) |
| `cmd/semteams/main.go` | Registers catalog first, then builds `toolRegistry` in `setupToolsAndPreprocessor` and mutates `svcDeps.ToolRegistry` (`main.go:190,207-214`) | Construct `toolRegistry := agentictools.NewExecutorRegistry()` before `runtimecatalog.RegisterComponents(componentRegistry, toolRegistry)`, then populate executors in `setupToolsAndPreprocessor` before `serviceManager.ConfigureFromServices` (`executors.RegisterBuiltins` captures `componentRegistry` by pointer lazily for `list_components`/composition tools, so both registries are populated before component factories execute); delete `svcDeps.ToolRegistry` |

### D3 — Substrate and transitive helper adaptations (`#404`, `#405`, `#287`)

1. **Failed-start rollback (`semengine#77` / `#287`) & ADR-113 lifecycle:**
   - Rewrite all 6 `internal/lifecyclecleanup` imports (`agentrun.go`, `dispatch/component.go`, `loop/component.go`, `loop/trajectory_reconciler.go`, `model/component.go`, `tools/component.go`) to `github.com/c360studio/semengine/pkg/lifecyclecleanup`. Note `semengine/pkg/lifecyclecleanup.RollbackFailedStart` returns an error when `rollback == nil`; always pass a non-nil rollback closure.
   - Per SemEngine ADR-113 (`docs/adr/113-start-context-bounds-start.md:59-77`, accepted), the context given to `Start` bounds `Start` only: a component creates its own run context inside `Start` and ends it in `Stop(ctx)`, and the component manager holds no per-component cancel (same file, lines 79-91). Every absorbed processor and `internal/agentic/milestone.Service` follows that contract. `semengine#361` (a host that handed `StartAll` a context that cannot end) is closed (2026-11-23); handing `StartAll` an uncancellable context stays legal but leaves a boot uncuttable, see the ledger's ADR-113 section.
   - In `internal/agentic/milestone/milestone_health_test.go` (from `service/milestone_health_test.go:42`), replace the intra-package `manager.handleSystemHealth` call with public `Service.Health()` and `/health` HTTP handler assertions.
2. **Replacing `graph/llm` in `internal/agentic/loop` (`semengine#32`, `#484`):**
   - `semengine` excludes `graph/llm` at Tier 0. Rebind `LLMSummarizer` in `internal/agentic/loop/{component.go,summarizer.go}` onto `internal/agentic/modelwire.NewClient` + `semengine/model.NewHTTPClient` (the exact zero-`go-openai` pattern already proven in `processor/agentic-dispatch/intent_classifier.go:106-135`).
3. **Graph mutation client seam & port contract (`semengine#69`, `#137`, ADR-110, checked at `v0.1.0-alpha.11`):**
   - `semengine/internal/graphmutation` is module-private (`ClassifyPort`, `internal/graphmutation/port.go:22-35`; `InterfaceType` is `internal/graphmutation/protocol.go:14`) and classifies any port on `SubjectFamily = "graph.mutation.>"` as a graph-mutation port, refusing component validation unless `InterfaceType == "semengine.graph.mutation"` (`InterfaceVersion == "v1"`, `Required == true`).
   - Add `internal/agentic/graphmutation/client.go` (~90 LOC) exposing `MutationPortDef(name, description string)` (`Interface: "semengine.graph.mutation"`) and single-attempt `CreateEntity` / `AppendTriples` over `natsclient.RequestClassified` + `semengine/graph.{CreateEntityRequest,AppendTriplesRequest,EntityMutationResponse}` (`KVRevision` JSON `kv_revision`), enforcing non-empty ADR-110 `Source` and non-zero `Timestamp` on every `message.Triple`.
   - In `#407`, update `"semstreams.graph.mutation"` to `"semengine.graph.mutation"` on `graph-ingest` (`inputs`) and `rule-processor` (`outputs`) in `configs/flow-bootstrap.json` and `configs/e2e-flow-bootstrap.json`, and replace `graph-query`'s `"query_timeout": 30000000000` + `"max_depth": 5` with `"query_timeout_ms": 30000` (`processor/graph-query/config.go:20-30`: strict decode, `query_timeout_ms` only; the `inputs[0]` contract is compared by `reflect.DeepEqual` at `:83`).
4. **`publish_agent` rule action family (`semengine#25`–`#29`, closed; `#405`) and durability (`semengine#24`, open and waived):**
   - SemEngine `processor/rule` shipped at `v0.1.0-alpha.9` and carries no `publish_agent`, deny/approve verdict or `VerdictAuditor` (`processor/rule/MIGRATION.md:103`). `internal/agentic/rulefamily` registers `publish_agent` as a product `rule.ActionHandler` (`processor/rule/action.go:196`: `Check(Action)` at load with no I/O, `Run(ctx, Action, *ExecutionContext, Outputs)` at fire) through `rule.RegisterWith(registry, rule.Extensions{Handlers: ...})` (`processor/rule/register.go:45`). A rule naming an unregistered type is refused at load (`processor/rule/load.go:439`), so the unknown-type fail-closed behavior is the engine's.
   - A handler changes the world only through `Outputs`: `Publish(ctx, subject, data)` and `AddTriple(ctx, subject, predicate, object)` (`processor/rule/outputs.go:22`). `AddTriple` appends to an existing six-part entity with source `rule_engine` and only with triple writes on (`enable_graph_integration`); an absent entity fails `entity_not_found`. Whether every frozen `publish_agent` stamp (`stampRunAnchors`, `stampRelatedLoops`) fits that seam is not verified here; `#405` proves it.
   - `rule.Extensions.LifecycleManager` must exist before `RegisterWith` (`processor/rule/register.go:29,45`; `processor/rule/MIGRATION.md:104`). Today `wireAgentRunSubstrate` builds the lifecycle manager after `setupRegistriesAndManager` has registered the catalog (`cmd/semteams/main.go:153,181,837`), so the catalog registration and the substrate build swap order.
   - `internal/agentic/loop` keeps the frozen recovery semantics. `semengine#24` (`ADR-111`) is open and waived; SemTeams builds no competing journal, effect ledger or workflow engine (`AGENTS.md` section 1).
5. **Absorbed `_test.go` helper rewires (`#404`, `#406`):**
   - `payloadbuiltins` (42 test files) -> `internal/runtimecatalog.RegisterPayloads`
   - `vocabulary/builtins` (3 test files) -> `internal/agentic/vocab.Register()`
   - `natsclient.NewTestClient` / `TestClient` -> `internal/natstest` (landed in `#400`, validated by `semengine#568`)
   - `processor/gated-dag` (`entity_ids_semantics_test.go`) -> inline string constant
   - `internal/semantictest` (`loop/graph_writer_test.go`) -> inline 6-part `EntityID` / 3-part `Predicate` helper
6. **`semengine/vocabulary` symbol trims (`semengine#90`, `#234`) & `C360Studio/semvocab` Phase 5 boundary (`#404`, `#427`):**
   - `semengine/vocabulary/standards.go` keeps `ProvNamespace` (`"http://www.w3.org/ns/prov#"`), `ProvWasAttributedTo`, `ProvHadMember`, and `ProvGeneratedAtTime`, and drops `ProvWasDerivedFrom` (`semengine#90`). In `internal/agentic/vocab/{register.go:109,agentic_test.go:207,670}`, define `const provWasDerivedFrom = vocabulary.ProvNamespace + "wasDerivedFrom"` (W3C `prov:wasDerivedFrom`).
   - `semengine/vocabulary` drops `PredicateRole`, `WithRole`, `RoleIdentity`, and `PredicateMetadata.Role` (retaining `InverseOf` and `Weight`). In `internal/agentic/tools/executors/{graph_query.go:581,graph_query_signal_test.go:255,280}`, drop `meta.Role` / `WithRole`.
   - `github.com/c360studio/semvocab` is **not** added to `go.mod` in Milestone 2 (`0` `bfo`/`cco`/`fusion` imports in SemTeams or the 21 absorbed units); `internal/agentic/vocab` is absorbed 1:1 from `8b99efe9c66a` for the substrate cutover, while post-cutover vocabulary convergence across `semteams` and `semsource` (`semsource#257`) — replacing unverified `https://w3id.org/agent-ontology/*` IRIs with W3C `PROV-O` / `SKOS` / `DCTERMS` + `semvocab`'s BFO 2020 + CCO v2.2 catalogs and declared C360-local packs (`c360-agentic`, `c360-semteams`) per `C360Studio/semvocab#33`, `semengine#350`, and `semvocab#24` — is staged as **Post-Cutover Phase 5 (`#427`)** immediately after Milestone 4 (`#409`–`#411`).

### D4 — `/graphql` and `TrajectoryPage` routes (`#406`; `semengine#567` closed and landed)

> **Status: approved.** This split is ruled by the OpenSpec change `preswap-trajectory-gateway` (archived at `openspec/changes/archive/2026-12-10-preswap-trajectory-gateway/`, design D1-D6), approved at `sha256:55cd2e7ce84c`. `openspec/specs/runtime-composition/spec.md` (Requirement "Product-served trajectory route" and the port-blueprint scenario) governs where this section and any older text disagree.

`semengine#567` was closed on 2026-11-11 and `gateway/graph-gateway` is in the `v0.1.0-alpha.11` tree, so SemTeams consumes SemEngine's gateway for graph queries and serves `trajectory`, the one operation it refuses, from its own component. Checked at tag `v0.1.0-alpha.11` and re-checked at `v0.1.0-alpha.16` (`#446`): `schema.graphql` is unchanged; the gateway now replaces a resolver failure's internal text (no code, or code `internal`) with `request to <subject> failed`, so callers classify by `errors[].extensions.class` and `.code`, which the frozen gateway already sends.

- **Graph queries (SemEngine's gateway):** `entity`, `entitiesByPrefix`, `entitiesByPredicate` and `pathSearch` over `POST /graph-gateway/graphql` (`gateway/graph-gateway/schema.graphql:6-12`). Requests are checked against that schema; an undeclared field or argument is HTTP 400 (`gateway/graph-gateway/MIGRATION.md:9-14`). It refuses `trajectory`, `globalSearch`, introspection, `/mcp` and the playground (`MIGRATION.md`, "Operations not served"). `#406` narrows the UI to these shapes on the frozen pin: `pathSearch` sends `direction: "outgoing"` (the frozen default) and `predicates` only when set, and selects `entities { id depth }`, `paths { from predicate to }` and `truncated`; `depth` is absent on the frozen pin until `#404`. `entitiesByPrefix` answers a page (`{ entities { id triples } total next_cursor }`); `entity` is unchanged (`entity { id triples } kvRevision`, `kvRevision` a JSON number). `globalSearch` has no product caller.
- **Trajectory (SemTeams route, now):** the `trajectory-gateway` component in `internal/gateway/trajectory`, registered explicitly in `internal/runtimecatalog` and configured in both flow files, serves `GET /trajectory-gateway/trajectories/{loopId}?limit=&cursor=`. It sends one `agentic.query.trajectory` request (`TrajectoryQueryRequest{loopId, limit, cursor}`) on its `agentic_queries` `nats-request` output and answers the responder's `TrajectoryPage` bytes verbatim only after the strict page check adapted from the frozen donor (`gateway/graph-gateway/component.go:2092-2120`, MIT notice kept). Failures keep the responder's class and message as `{"error", "class"}`: `invalid` is 400 (an unknown loop's `trajectory not found` message stays the UI's empty-timeline marker), `transient` or a timeout is 503, an invalid page is 502. The service manager mounts it at `"/" + <instance name>` (`service/service_manager.go:1549-1556`); both Caddyfiles proxy `/trajectory-gateway/*`. The frozen `gateway/graph-gateway` donor unit in `manifest.json` is the source for the page check only.
- **Frozen gateway config until `#404`:** the frozen gateway requires exactly three query output ports (`gateway/graph-gateway/component.go:172-175,371-382`) and an empty `mcp_path` defaults back to `/mcp` (`:127-129`), so `graph-gateway` keeps `graph_queries`, `graph_index_queries`, `agentic_queries`, `graphql_path`, `mcp_path`, `enable_playground` and `query_timeout` in both flow files, and may still answer its legacy operations to direct callers; no product caller uses its `trajectory`. `#404` removes `graph_index_queries`, `agentic_queries`, `graphql_path`, `mcp_path`, `enable_playground` and `query_timeout` together when it imports SemEngine's gateway, which keeps `ports` (one `graph_queries` output on `graph.query.*`) and `query_timeout_ms` only (`MIGRATION.md`, "Configuration changes").

| Root query | SemTeams callers | Served by | `#406` action |
| --- | --- | --- | --- |
| `trajectory(loopId, limit, cursor): TrajectoryPage` | `ui/src/lib/services/agentApi.ts`, `ui/e2e/agentic/approval-boundary.spec.ts` | SemTeams `trajectory-gateway` (`GET /trajectory-gateway/trajectories/{loopId}`) over `agentic.query.trajectory` | Move every product caller to the route; keep the `"trajectory not found"` substring check |
| `entitiesByPrefix(prefix, limit, cursor)` | `ui/src/lib/components/DataView.svelte`, `graphApi.ts`, `ui/e2e/agentic/admin-flows-inventory.spec.ts` | `graph-gateway` (frozen now, SemEngine after `#404`) | Verify the page selection against `schema.graphql:8,17` |
| `pathSearch(startEntity, direction, maxDepth, maxNodes, predicates)` | `DataView.svelte`, `graphApi.ts` | `graph-gateway` | Send `direction`, select `entities { id depth }` and `paths { from predicate to }`; expansion fetches neighbours through `entity` |
| `entity(id)` | `graphApi.ts` | `graph-gateway` | Unchanged selection; `kvRevision` handling verified |
| `globalSearch` / `searchGraph` | none live | not served | Delete `graphApi.globalSearch`, `toolExecutors.ts` and `server/graphql/client.ts` with their tests |
