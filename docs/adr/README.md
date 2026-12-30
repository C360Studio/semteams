# Architecture Decision Records

This index is for maintainers working on architecture or product-shell changes.
The records are listed roughly in build order; the bold ones are the
load-bearing reads for understanding the current architecture.

ADRs answer **why**: they record durable architecture choices and
cross-repository contracts. They do not own wanted-work status,
implementation checklists, or current behavioral mechanics. GitHub issues
own work and owner rulings; OpenSpec living specs own current behavior;
OpenSpec changes own a claimed PR's target state and task truth. See
[`../../openspec/README.md`](../../openspec/README.md).

| ADR | What it decides |
|---|---|
| [023](023-provider-adapters-and-tool-choice.md) | LLM provider adapters and tool-choice handling |
| [**029**](029-product-shell-wiring.md) | How `cmd/semteams/main.go` wires framework primitives; upstream-only agentic implementation premise superseded by 061. |
| [030](030-approval-flow-ui-and-identity.md) | Approval-flow UI + the `X-User-Id` identity seam |
| [031](031-research-flow-and-semspec-handoff.md) | Research-flow ownership + dev-via-spec internal mode. Largely superseded by 042; dev-via-spec arc retired in MVP-7. |
| [032](032-r36-sandbox-design.md) | R3.6 builder sandbox design, precursor to 043 |
| [033](033-harness-anchored-verification-and-coordinator-authority.md) | Harness-anchored verification + coordinator-as-decision-authority |
| [034](034-qa-runner-pattern-adoption.md) | QA-runner pattern, verification-runner pivot |
| [035](035-dev-via-spec-arc.md) | Dev-via-spec arc. Superseded by 042 and retained for archeology. |
| [036](036-test-harness-lifecycle.md) | Test-harness lifecycle |
| [037](037-chain-failure-handling.md) | Chain failure handling + chain-pause semantics |
| [038](038-chain-entity-and-milestone-rendering.md) | Chain entity + milestone rendering |
| [039](039-needs-clarification-recovery.md) | `needs_clarification` recovery routing |
| [040](040-source-curator-role.md) | Source-curator role split |
| [041](041-mvp-role-compression-and-graph-as-substrate.md) | MVP role compression + graph-as-substrate, direct precursor to 042 |
| [**042**](042-coordinator-instantiated-flows-via-templates.md) | Substrate-plus-overlays: one product-shell flow, category-keyed rule packs + persona bundles |
| [**043**](043-devcontainer-as-sandbox-spec.md) | Devcontainer-as-sandbox spec: per-tenant attestation + attestation-aware artifact routing |
| [**044**](044-dev-via-test-pack.md) | Dev-via-test pack: plan-fidelity gate + chain-end integration gate, both bounded reject/retry/approve |
| [053](053-adoption-plan.md) | Adoption plan for proof/readiness work |
| [054](054-test-harness-team-proof-environments-before-code.md) | Test-harness team for proof environments before code |
| [055](055-formal-claim-analysis-for-verification-gates.md) | Formal claim analysis for verification gates |
| [056](056-openspec-spec-driven-development-umbrella.md) | OpenSpec-compatible, environment-gated spec-driven development umbrella. Its packs are parked by 058 pending predicate migration; its §North-star roadmap is superseded by 060. |
| [057](057-openspec-graph-spec-model-and-create-change.md) | Graph-backed OpenSpec model and `create_change` pack. Parked by 058. |
| [**058**](058-beta159-realignment-and-demo-lane-focus.md) | **Realign to semstreams v1.0.0-beta.159 + canonical predicates; demo scope = front door + research/autoresearch; dev-side packs parked in place.** Live/parked boundary retained; future dev restoration approach superseded by 061. |
| [**059**](059-semstreams-beta160-graph-foundation-adoption.md) | **Adopt semstreams v1.0.0-beta.160's typed graph-mutation, strict-port, service-composition, trajectory, and fresh-storage contracts while retaining ADR-058's live/parked boundary.** Historical beta.160 baseline; frozen 8b99efe qualification lives in the migration evidence. |
| [**060**](060-program-manager-direction-and-research-design.md) | **Program-manager direction: observation-first authority ladder, containment before unattended ticks, GitHub-or-governed-contract edges, SOP releases as the practice trigger, `program-report` as the first research depth profile, ensemble synthesis over bounded walkers for non-verifiable domains.** Supersedes 056 §North-star only. Program-manager direction retained; permanent maker separation superseded by 061. |
| [**061**](061-agent-runtime-ownership-and-observable-work.md) | **Target ownership: SemEngine substrate and generic durability, SemTeams agent runtime and observable work, SemDev absorbed as a separately qualified pack.** Preserves the read-only pulse target and current live/parked fence; no extraction or activation claimed; SemEngine cutover recorded in 065. |
| [**062**](062-agent-contract-extraction-boundary.md) | **Accepted extraction design boundary:** retain one frozen concrete agent-contract authority; a bounded implementation may move first while preserving shared types. Records engine integration holds and provenance/qualification requirements; no runtime copying. |
| [**063**](063-development-pack-absorption-boundary.md) | **Development-pack admission design:** source-backed SemDev transfer, repository-authoritative OpenSpec, runtime-owned evidence and qualified approvals/verification on one shared runtime. No pack activation or implementation authorized. |
| [**064**](064-rule-pack-coordination-and-source-observation.md) | **Rule-pack coordination and source observation:** outbound polling with optional webhook hints, typed and bounded manager handoffs, source/authority boundaries, and a narrow GitHub issue proof. No new bus or runtime behavior authorized. |
| [**065**](065-semengine-substrate-cutover.md) | **SemEngine substrate cutover:** SemEngine (`v0.1.0-alpha.16` at the cutover, `v0.1.0-beta.1` since #493) is the only substrate, SemStreams retired with no shim, SemTeams owns the absorbed agent runtime, one clean storage break with no SemStreams-era state reader; records preserved and changed contracts. |

## Conventions

Architecture decision records follow the standard format: Status, Context,
Decision, Consequences, Alternatives, and Related. Addenda land in place with a
dated heading when they refine scope without overturning the decision.
