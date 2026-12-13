## Context

ADR-065 (`docs/adr/065-semengine-substrate-cutover.md`, PR #468) records the shipped cutover: SemEngine `v0.1.0-alpha.16`
(`fc5b464e`) is the only substrate (§1, :32-41); the frozen `graph-gateway` is split, graph reads on SemEngine's
gateway and trajectories on SemTeams's `trajectory-gateway` (§2, :49-55); rollback is fix-forward, the only full
fallback is pre-swap `053e8361` on fresh storage (§3, :66-75); `StartAll`'s context bounds startup only and SemTeams
does not yet bound boot, #467 (§4, :88-94); the `rule-config` health service is gone and stored rules apply before any
component starts (§4, :85-87). ADR-065 :110 leaves the doc sweep to #410. Inventory at `fb526d9f` (grep for
`semstreams|8b99efe9` outside `archive/` and `docs/migrations/`):

- **Already current** (#404, #409): `AGENTS.md:12-14` and its composition-root row; `openspec/config.yaml:7-11`;
  `openspec/project.md:25-37`; `README.md:58-62`; `docs/ROADMAP.md:110-113`; `docs/product/program-manager.md:218-219`.
- **Stale as current state:** `README.md:4,13-18,25-37,52-54` (SemStreams as the module dependency; "no custom Go
  components", false since `internal/agentic/` exists); `docs/ROADMAP.md:27-30,121`; `docs/product/program-manager.md:93-94,103-104`
  (lesson push "over SemStreams federation"; SemEngine admits no federation identity field, SemEngine `AGENTS.md:72`);
  `docs/product/vocabulary-map.md:9,22,76,237,262`; `configs/README.md:60-68`; `docs/README.md:3-8`,
  `docs/architecture.md:6-12,48`, `docs/getting-started.md:49-51` (upstream SemStreams as the agent loop's home);
  `README.md:145` (GraphQL as the trajectory surface); `docs/ROADMAP.md:100-102` (federation promise);
  `docs/product/program-manager.md:192-200` (ownership table); the required tool survey
  `cmd/semteams/tools/README.md:34-45` (sends agents to `semstreams@<current>`); framework-doc pointers
  `README.md:190-191`, `docs/README.md:29-30,60`, `docs/getting-started.md:5-7,365-366`, `configs/README.md:68`; the
  boot claim `docs/architecture.md:504-505`; the UI-parity example `docs/getting-started.md:284-285` calls the deleted
  `/teams-loop/trajectories/<loop_id>` (now `/trajectory-gateway/trajectories/<loop_id>`, `ui/src/lib/types/agent.ts:235-239`).
  Historical tracking docs stay as written: `docs/governed-skg-readiness.md`, `docs/governed-skg-upstream-feedback-draft.md`,
  `docs/ui-integration-notes.md`, `docs/proposals/*`, and `semstreams#n` references (`docs/architecture.md:228,413`).
- **Stale in agent instruction files:** `.agents/contracts/go-developer.md:31` (`go list -m ... semstreams`) and `:61`,
  `.agents/contracts/go-reviewer.md:45-46` (rule-config service inside `StartAll`, retired per ADR-065 §4);
  `.agents/skills/new-payload/SKILL.md:59,80` (SemStreams `init()` registration, contrary to the `AGENTS.md` row
  "importing a package registers nothing"; registration is `internal/runtimecatalog/payloads.go:13` on SemEngine
  `payloadregistry`); `.agents/contracts/architect.md:38,48-49,65` and `.agents/README.md:120` name frozen SemStreams
  as the only pinned read source; `AGENTS.md:113` and `.agents/rules-index.md:14` cite `cmd/semstreams/` imports,
  enforced today by `TestNoSemStreamsImports` (`test/contract/semstreams_guard_test.go:141`).
- **Specs teaching the retired runtime:** `agentic-sdd/spec.md:142` ("SemStreams graph facts") and `:159-168` (Run
  Health Surface: "beta.160 GraphQL" returns trajectories; shipped: `GET /trajectory-gateway/trajectories/{loopId}`,
  `ui/src/lib/services/agentApi.ts:13,27-28`, pages carry bounded previews and a `StorageReference`,
  `internal/agentic/trajectory_fact.go:164-171`); `runtime-composition/spec.md:8-47` (a 9-factory catalog; the
  shipped one registers 10 with `trajectory-gateway`, `internal/runtimecatalog/components.go:49-83`; boot vocabulary
  is `internal/agentic/vocab`, `cmd/semteams/main.go:82-83`); `research-containment/spec.md:4-27` ("frozen executor",
  "frozen runtime"; the executor is SemTeams's `publish_agent`, `internal/agentic/rulefamily/register.go:49-57`) and
  `:39-40` ("on the frozen runtime").
- **NATS pin:** SemEngine's one pin is `nats:2.15.0-alpine@sha256:ac8f88a6…` (SemEngine
  `internal/harness/natsfixture/nats-image:6`); SemTeams matches in `internal/natstest/nats-image:5` and
  `ui/docker-compose.agentic-e2e.yml:28`, but `ui/docker-compose.dev.yml:25` runs `2.14.4` and `taskfiles/dev.yml:16`
  runs `2.12`. `task dev:nats:start` restarts an existing `semstreams-nats` container unchanged
  (`taskfiles/dev.yml:13-14`), so a new image reaches it only after `nats:clean` (`:29-37`); compose `down -v` does not
  touch that container.
- **Retained `semstreams` names that are SemTeams-owned contracts, not SemEngine's:** `SEMSTREAMS_*` flags
  (`cmd/semteams/flags.go:32-69`, `main.go:812`), `/etc/semstreams` (`docker/Dockerfile:100-104`), and the absorbed
  agent runtime's metric namespace `semstreams` (84 definitions under `internal/agentic/{loop,dispatch,model,tools,agentrun}`).
  SemEngine's own metrics use `semengine` (SemEngine `metric/core.go:32`) and its env overrides `SEMENGINE_` (ADR-065 §3).
- **Observability profile:** five Grafana dashboards query 29 `semstreams_*` series, mostly retired graph-processor
  names (`indexmanager_*`, `cache_*`, `datamanager_*`); `configs/prometheus/prometheus.yml:12,19` label the job
  `semstreams`. Both run only under compose profile `observability` (`docker/compose/services.yml:147,190`).
- **History:** `docs/migrations/semstreams-8b99efe/README.md:1-6`, ADR-059 and ADR-062 read as current baselines.
  Issue references such as `semstreams#1007` in rules and contracts are history and stay.

## Goals / Non-Goals

Goals: no operator- or agent-facing document teaches SemStreams as the runtime; every behaviour sentence touched cites
ADR-065 or a `file:line` at `fc5b464e`; retained names are labelled as SemTeams's own. Non-goals: renaming any flag,
path or metric; editing historical record bodies; any Go, rule, persona or UI behaviour change; gate files. The spec
deltas correct three capabilities' text to shipped behaviour (D7) and add no Requirement.

## Decisions

**D1 — One sweep PR, instruction files included (recommended)** vs. a separate instruction-file PR. One PR costs a
code/UI review (instruction files are code for review, protocol § 4) by the cross-agent reviewer; it lands the sweep
in one record before #411. Splitting doubles reviews and leaves agents reading stale contracts in between. Adopter
seam: agents read the new contract text at the next session; doing nothing leaves `go-reviewer` auditing a retired
rule-config ordering.

**D2 — Keep `SEMSTREAMS_*`, `/etc/semstreams` and the agent `semstreams_` metric namespace; document them as
SemTeams-owned and file one rename issue (recommended)** vs. renaming here. Renaming touches the boot path (flags,
`main.go:812`, two compose files, `ui/Taskfile.yml:1992`, `cmd/semteams/identity_test.go:59`, 84 metric definitions),
which puts this change on a code lane needing integration and E2E evidence and delays #411. Keeping forecloses
nothing; the issue recommends placement before #411 so `v0.4.0` carries one break. Adopter seam: an operator's env
file keeps working; doing nothing leaves docs implying the names are SemEngine's.

**D3 — Leave the observability dashboards and Prometheus job unedited; file the audit as one issue (recommended)** vs.
re-mapping panels now vs. deleting them. Re-mapping needs a live SemEngine scrape to confirm each series (unverified
here); deleting removes opt-in tooling without an owner call. Adopter seam: `observability`-profile users see empty
panels today either way; the issue names the series.

**D4 — Dated pointer lines on history (recommended)** vs. none. One line under the status of ADR-059 and ADR-062 and
atop `docs/migrations/semstreams-8b99efe/README.md` naming ADR-065; bodies untouched. Without them a reader landing
on those files from search takes them as current.

**D5 — State the SemMem lesson-push transport as not promised (recommended)** vs. citing SemStreams federation. No
SemEngine `file:line` promises federation (SemEngine `AGENTS.md:72` forbids its identity fields), so AGENTS.md §4
leaves "not promised" as the only truthful wording.

**D6 — Use the qualified digest from `internal/natstest/nats-image` for both dev launch paths (recommended)** vs.
leaving `2.14.4`/`2.12`. Two image lines. For an existing standalone `semstreams-nats`, docs give the one-time clean and
recreate with the existing dev tasks (`nats:clean`, then `nats:start`), warn that cleaning discards local data, and
show how to verify the running image (`docker inspect`). No automatic deletion or migration code; the clean-storage
break stays scoped to cutover (ADR-065 §3). Doing nothing leaves local dev on brokers SemEngine never qualified.

**D7 — Correct the three live specs to shipped behaviour (recommended)** vs. leaving them for a later change. The
deltas rewrite `agentic-sdd` (graph facts; trajectory surface, keeping the evidence-body limitation),
`runtime-composition` (10-factory catalog; detail moved from the requirement body into scenarios to fit OpenSpec's
500-character requirement limit; the scenarios keep payload type identities, factory concrete types, registration
metadata, wire round-trip decoding and the NATS log entry keys, held by `TestPayloadsMatchRetainedOwners`
(`internal/runtimecatalog/catalog_test.go:171-193`) and `TestNATSLogHandlerSourcePrecedenceAndPayload`
(`cmd/semteams/logging_test.go:177-246`)) and `research-containment` (SemTeams executor and loop,
keeping the response-side guard caveat). No test changes: `TestComponentsMatchComposedCatalog` and `TestComponentsMatchShippedBootstraps`
(`catalog_test.go:93,126`) already assert the shipped catalog. Leaving them keeps the specs false.

## Risks / Trade-offs

- `AGENTS.md` is at 23,985 bytes: the `:113` row rewrite must be byte-neutral or offset by a trim
  (`TestAgentSetupParity`, `task ateam:doctor`); `rules-index.md:14` changes in step.
- Agent contracts carry ATeam base text verbatim; edits go only in SemTeams sections so `ateam init` diffs stay clean.

## Migration Plan

Docs-and-instruction PR; no state migration. Rollback reverts the squash commit.

## Open Questions

None beyond D1–D7, each needing an owner (or judge) ruling at proposal approval; recommended options as marked.
