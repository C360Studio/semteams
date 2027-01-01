# ADR-065: SemEngine substrate cutover

**Status:** Proposed (2026-12-12) for [issue #409](https://github.com/C360Studio/semteams/issues/409); accepted on the
owner's ruling comment on that issue and the merge of this record's pull request. It records a cutover that has
already landed on `main`; it adds no runtime behavior.

**Completes:** [ADR-061](061-agent-runtime-ownership-and-observable-work.md) §4, which required SemEngine cutover to
carry its own qualification and to settle persisted-state compatibility, in-flight executions, recovery and rollback
before cutover. **Closes the history of:** [ADR-059](059-semstreams-beta160-graph-foundation-adoption.md) and the
frozen SemStreams pin `8b99efe9c66a4faa4fa509f9f62cc6bad8392128`, which stay as provenance. Mirrors
`C360Studio/semsource#235`.

## Context

The port landed straight on `main` (owner decision of 2026-12-04 on #412), in three merged steps:

- **Swap (#404, PR #454, `0a734349`).** `go.mod` requires `github.com/c360studio/semengine v0.1.0-alpha.16`
  ([go.mod:34](../../go.mod)) and no longer requires SemStreams. The agent runtime was copied from the frozen pin
  with provenance, then adapted ([semengine-swap design](../../openspec/changes/archive/2026-12-11-semengine-swap/design.md), D4).
- **Rollback proof (#287, PR #456, `e8d65dd0`).** The absorbed components attempt to release a failed `Start` through
  SemEngine's `lifecyclecleanup.RollbackFailedStart` (SemEngine `pkg/lifecyclecleanup/lifecyclecleanup.go:36` at
  `v0.1.0-alpha.16`; for example [loop/component.go:612](../../internal/agentic/loop/component.go)).
- **Qualification (#408, PR #462, `6d0c7a11`).** The workload was graded at SemTeams head
  `00ab60c94fcfe43ac7b92c05efdc9bc654115284` against the pre-port floor, on SemEngine commit `fc5b464e9a921702b0ab50a9589830023b2132f5`
  ([qualification record](../migrations/semengine-qualification/README.md) §1).

ADR-061 §4 forbids two substrates in one binary. Nothing yet records, in one place, what the cutover decided about
state left by SemStreams deployments, or which contracts changed.

## Decision

### 1. SemEngine is the only substrate

SemTeams's substrate is SemEngine `v0.1.0-alpha.16`, commit `fc5b464e9a921702b0ab50a9589830023b2132f5`, the commit
Milestone 3 qualified.
(Re-pinned to `v0.1.0-beta.1`, commit `ff6fcb44041d69a8eab8e61c7a14fe397949b987`, by #493 on 2026-12-30, on fresh storage again;
#494 qualifies the workload on it. The rest of this record describes the cutover as it was at alpha.16.)
`github.com/c360studio/semstreams` is retired: no dual import, no compatibility shim, no adapter that reads SemStreams
types. `TestNoSemStreamsImports` fails on any Go import of the module or a `go.mod` directive that brings it back
([semstreams_guard_test.go:141](../../test/contract/semstreams_guard_test.go)). The frozen pin remains the recorded
source of the copied MIT-licensed code: the manifest test hashes the frozen donor files at that pin, not the adapted
copies ([semengine_port_manifest_test.go:284-335](../../test/contract/semengine_port_manifest_test.go); swap design, D5). This
record fixes the cutover pin; it sets no policy for later SemEngine pins.

### 2. SemTeams owns the absorbed agent runtime and the trajectory route

As ADR-061 §1 assigned, SemTeams now owns, under `internal/`: the agent model and payloads (`internal/agentic`),
`agentrun`, `persona`, the loop, dispatch, model and tools components (`internal/agentic/{loop,dispatch,model,tools}`),
the model wire types (`internal/agentic/modelwire`), and the `publish_agent` rule action, registered with SemEngine's
rule processor ([rulefamily/register.go:49-57](../../internal/agentic/rulefamily/register.go)). The frozen
SemStreams `graph-gateway` is split in two. Graph reads go to SemEngine's `gateway/graph-gateway`, registered as
`graph-gateway` and configured with only its `graph_queries` port; the UI reaches it on `POST /graph-gateway/graphql`.
Trajectory reads go to SemTeams's `trajectory-gateway` (`internal/gateway/trajectory`, #406), which SemEngine's gateway
refuses ([components.go:12,82-83](../../internal/runtimecatalog/components.go);
[flow-bootstrap.json:711-757](../../configs/flow-bootstrap.json); `runtime-composition` spec, scenario "Graph queries on
SemEngine's gateway and trajectory on a SemTeams route"). SemEngine owns transport, graph, graph queries, mutation, rule
evaluation, lifecycle and generic durability.

### 3. One clean storage break

Moving to SemEngine needs fresh NATS JetStream, KV and Object Store volumes (`docker compose down -v`). SemTeams ships
no reader, converter or migration for state written by a SemStreams deployment, and none for in-flight executions:
runs in progress at cutover are discarded with their volume. The break is real, not cautious: SemEngine names its
configuration bucket `semengine_config_<org>_<stem>` (SemEngine `config/bucket_name.go:15-20`), reads `SEMENGINE_`
environment overrides (`config/doc.go:52-56`), and refuses rule configuration SemStreams accepted, such as
`entity_watch_buckets` ([port ledger](../migrations/semengine-port-ledger.md), "First-read list", row 3).
Restart on a store SemEngine itself wrote is qualified (qualification record §3); a SemStreams-era store is not.
**Rollback is fix-forward.** The swap design's fallback, reverting its squash commit `0a734349` on fresh storage (swap
design, Migration Plan), held only while that commit was `main`'s head. Later commits build on SemEngine and the
absorbed runtime (for example
[composed_restart_integration_test.go:11-15](../../cmd/semteams/composed_restart_integration_test.go)), so reverting
`0a734349` alone conflicts in `openspec/specs/runtime-composition/spec.md` (`git merge-tree --trivial-merge 0a734349
HEAD 0a734349^`) and would not build. The owner ruled on #412 (2026-12-04) to port on `main` and fix forward; a defect
found on SemEngine is fixed on SemEngine. The only full fallback is deploying the pre-swap revision `053e8361`, which
requires frozen SemStreams `8b99efe9`, on fresh storage again: SemEngine-era state does not carry back. The first
SemEngine-backed release (#411) carries the break as a breaking note.

### 4. Preserved and changed contracts

Preserved, with the qualification record as evidence: the live `research` pack and its `1..4` containment budget,
`/pulse` and the scheduled Pulse profile, `autoresearch`, the `ops` run-terminal observer, and `/work` (§4.3);
canonical 6-part IDs and 3-segment predicates (`test/contract/predicate_contract_test.go`). Parked development packs
stay unwired until SemDev absorption is separately qualified ([ADR-063](063-development-pack-absorption-boundary.md)).

Changed:

- **Stored rules apply before any component starts**, and the rule manager stops first
  ([main.go:336-348](../../cmd/semteams/main.go), [`shutdown`, main.go:1087](../../cmd/semteams/main.go); swap design,
  D1). The `rule-config` health service is gone (swap design, D1 cost).
- **`StartAll`'s context bounds startup only** under SemEngine ADR-113 (SemEngine `service/service_manager.go:340-341` and
  `docs/adr/113-start-context-bounds-start.md` at `v0.1.0-alpha.16`).
  SemTeams still hands it the run context, which no signal or deadline ends ([main.go:131](../../cmd/semteams/main.go),
  [:1039-1042](../../cmd/semteams/main.go), [:1067](../../cmd/semteams/main.go)), so a boot cannot yet be cut short.
  That improvement is #467. The guarantee is SemEngine's; SemTeams's absorbed components still derive continuing work
  from the start context (for example [loop/component.go:602](../../internal/agentic/loop/component.go)), so #467 must
  change that before it adds a deadline.
  *Update, 2026-12-31 (#467):* `StartAll` now gets the stop signal's context, so SIGINT or SIGTERM ends a boot in
  progress and the process exits 1. The four absorbed components and the agent-run milestone subscriber do their setup
  under the start context and run continuing work under their own, which only `Stop` or a failed start's rollback ends.
  No deadline was added: a start that hangs unattended stays hung until it is stopped.
- **A failed `Start` attempts to release what it acquired** through `lifecyclecleanup`; when that cleanup fails, the
  errors are joined and the handles are kept for a later `Stop` (#287, proven by PR #456).
- **A failed `publish_agent` is not retried**; the owner waived that gap pending
  [SemEngine #24](https://github.com/C360Studio/semengine/issues/24) ([swap proposal](../../openspec/changes/archive/2026-12-11-semengine-swap/proposal.md),
  approved 2026-12-11; swap design, D3).
- **Lost delivery ownership reports `degraded`** (swap design, D2).

The `run.issue.ref` link is unwired on both runtimes (qualification record §4.3, #464); the cutover neither caused
nor fixed it. Since 2027-01-01 (#464) SemTeams writes it, on SemEngine only.

## Consequences

- One substrate, one module graph; a reintroduced SemStreams import fails `task test`.
- Every existing deployment starts over on empty storage. There are no external users, so the cost is local dev and
  E2E volumes, which `stack:up` already recreates.
- Docs that still teach SemStreams as the runtime are swept by #410; this record does not edit them.
- Bounded boot (#467, since done; see the update in §4) and SemEngine #24's durability contracts were open work at the
  cutover, not cutover conditions.

## Alternatives considered

- **Migrate SemStreams-era state.** It needs a reader of retired types and buckets, the shim ADR-061 §4 rejects, and
  fresh-state evidence would not prove it (ADR-061 §4). No user holds such state.
- **Keep a SemStreams compatibility layer for a release.** Two substrates in one binary; ruled out by ADR-061 §4 and
  impossible to build in one module graph ([port ledger](../migrations/semengine-port-ledger.md), "Slicing").
- **Record the cutover before the swap merged.** Offered in #409's body; moot once #404 and #408 merged.

## Related

- Issues #404, #287, #408, #409, #410, #411, #464, #467; [SemEngine #24](https://github.com/C360Studio/semengine/issues/24)
- [Port ledger](../migrations/semengine-port-ledger.md), [port manifest](../migrations/semengine-port-manifest/README.md),
  [qualification record](../migrations/semengine-qualification/README.md)
