# SemTeams Program Manager

**Status:** Owner-approved product direction, 2026-08-26; amended 2026-09-03 per the owner ruling on
[#264](https://github.com/C360Studio/semteams/issues/264), 2026-10-03 for agent-runtime ownership and SemDev
absorption ([ADR-061](../adr/061-agent-runtime-ownership-and-observable-work.md)), and 2026-10-17 for the Program Pulse
walking skeleton ([#267](https://github.com/C360Studio/semteams/issues/267),
[ADR-060 addendum](../adr/060-program-manager-direction-and-research-design.md)). For the behavior available today, see
the [README](../../README.md) and [demo claim boundary](../demo-mvp-claims.md).

## Product promise

SemTeams is an always-on program manager for a configurable portfolio of programs and projects. It observes work,
explains what changed, identifies where attention is needed, and helps the operator carry approved actions through.

Research, planning, and design are not separate product identities. They are capabilities the program manager applies
in support of a program or project.

The initial customer is an operator responsible for several related projects who needs a trustworthy view across them
without manually reconstructing status from repositories, issues, pull requests, releases, and documentation.

## Human participation

The product should make human participation less exhausting. A returning operator should see the intended outcome,
what changed, what is established or uncertain, what needs judgment and what happens next. The default view provides
that account; the underlying sources, revisions, tool results and verification remain inspectable.

The runtime and pack contracts must support stable work identity across attempts, versioned artifacts, decisions tied
to the revision reviewed, evidence provenance, and commands whose acceptance and actual outcome are distinguishable.
These are target contracts, not claims that the current UI or backend implements them. Detailed screens and APIs
remain unsettled.

For development, the representative acceptance story is to return to an interrupted issue-to-PR task, understand its
state, inspect and revise the spec, and direct the next step without rebuilding context from chat. Future artifact
editing must operate on the authoritative repository artifact, validate it and show which downstream approvals or
evidence need reconsideration. Human checkpoints should correspond to uncertainty and consequence.

The development pack preserves issue → OpenSpec → implementation → verification → PR. Harness-owned outcome facts
and independent clean-room verification travel with SemDev's workflow. Absorption is separately qualified and does
not expand the read-only pulse MVP. HumanLayer, Pi, and Delta (Zed's collaborative agent workspace, evaluated in
[#349](https://github.com/C360Studio/semteams/issues/349) and [#350](https://github.com/C360Studio/semteams/issues/350))
provide ideas to assess against this purpose; feature parity and an alternative freeform coding workflow are not goals.

## Operating model

SemTeams uses four distinct levels:

| Level | Meaning |
|---|---|
| Program | A portfolio with shared outcomes, dependencies, and an operator-defined boundary. |
| Project | A bounded effort or product within a program. A project can span multiple repositories. |
| Repository | An evidence and delivery surface associated with one or more projects. It is not the project itself. |
| Work item | An issue, pull request, release, decision, risk, or other unit of observable work. |

The operator owns this mapping. SemTeams may recommend changes to it later, but it must not silently infer program or
project membership from repository activity.

## Target team topology

The long-term SemTeams organization is a governed team of managers: one program manager coordinates a project manager
for each configured project.

- The **program manager** owns portfolio outcomes, cross-project dependencies, priorities, risks, and the operator's
  program-level report.
- Each **project manager** owns project context, status, investigation, plans, recommendations, and the preparation of
  project actions for approval.
- **Research, planning, design, and review specialists** are shared capabilities invoked by the program or project
  managers when the work requires them.
- The **human operator** retains authority over consequential actions and can drill from the program view into any
  project manager's evidence and recommendations.

These are logical responsibilities, not a requirement that every manager immediately be a separate long-lived process.
The MVP uses one program-manager journey to construct project views from the configured portfolio. Later, project
managers may gain durable context, cadence, and delegated work; the program manager then coordinates their reports
instead of reprocessing every repository directly. A project manager is assigned to a project, not automatically to
each repository.

[ADR-064](../adr/064-rule-pack-coordination-and-source-observation.md) defines the target coordination boundary for
those future managers: source adapters produce scoped observations, category rule packs decide bounded follow-up, and
typed requests carry explicit program/project authority. Outbound GitHub polling is the first planned proof for
deployments without inbound webhooks. SemSource indexing is recommended when code or documentation evidence is needed,
but it is optional for forge observation. These are design commitments; the current Program Pulse profile does not
run durable Project Managers or an inter-manager inbox.

## The program-management loop

SemTeams grows through one coherent loop:

1. **Observe** activity across the configured portfolio.
2. **Explain** relevant changes, dependencies, risks, and unanswered questions.
3. **Recommend** where human attention or project action is warranted.
4. **Plan** sequencing, milestones, issues, and coordination steps.
5. **Design** product or technical proposals when a recommendation needs deeper treatment.
6. **Act** under explicit authority by filing issues, reviewing pull requests, and monitoring outcomes.
7. **Learn** from outcomes locally and push eligible lessons to SemMem; the transport is not yet promised (SemEngine
   carries no federation identity, SemEngine `AGENTS.md:72` at `fc5b464e`). SemTeams is a lesson source as well as an observer of the SOP process.

Every report separates observed facts from recommendations. A factual claim carries recoverable evidence: repository,
object identity, state, timestamp, link, and relevant issue/PR/release relationships. Recommendations state the
reasoning that connects the evidence to the proposed attention or action.

## Capability packs

The user experiences one program manager; capabilities remain bounded category packs on a shared agent runtime.
SemEngine supplies the substrate and SemTeams owns the agent runtime under `internal/agentic/`, as ADR-061 assigned
and ADR-065 records. SemEngine's generic durability contracts (SemEngine #24) are not yet shipped.

| Capability | Purpose | Product posture |
|---|---|---|
| `program-report` (`/pulse`) | Evidence-backed program pulse and project drill-down over configured portfolio repositories. | Shipped as an operator profile of `research` (`/pulse` + opt-in scheduled cron `10-scheduled-program-pulse.json` + replay-safe incremental `github_read`, [#267](https://github.com/C360Studio/semteams/issues/267), [#268](https://github.com/C360Studio/semteams/issues/268)) alongside deterministic structural state on `/work` ([#309](https://github.com/C360Studio/semteams/issues/309)). |
| `research` (`/research`) | Configurable-depth evidence gathering (`github_read`, `web_search`, `bash`), synthesis, and review. | Shipped foundation; powers both `/pulse` and `/research`. |
| `project-plan` | Propose sequencing, milestones, risks, and issue-shaped work. | Valid post-MVP capability. |
| `design-review` | Develop or assess product and technical designs in project context. | Valid post-MVP capability. |
| `project-action` | Draft or file approved project work and monitor disposition. | Later authority stage. |
| `pr-review` | Independent review using issue, evidence, and program impact. | Later authority stage. |
| Development pack (name unsettled) | Absorb SemDev's issue/OpenSpec-to-verified-PR workflow on the shared runtime. | Separately qualified future activation; outside the read-only pulse MVP. |

General research, deep research, and Program Pulse are profiles of the `research` capability unless experience proves they
have meaningfully different terminal contracts. Packs may reuse tools, evidence contracts, and persona fragments. The
first MVP must not depend on opaque pack-to-pack composition: each user-visible journey has an explicit entry point,
terminal result, and authority boundary.

Evidence-verified research is the program manager's core competence, and Program Pulse (`/pulse`) is built directly as a
profile of the `research` capability, not beside it: the planner decomposes the operator's portfolio (`1..4` epics),
gatherers read GitHub through the product-owned `github_read` adapter (and external web sources when needed), synthesis
emits a research artifact whose every factual claim carries an evidence record, and review enforces mechanical
derivation (every cited object appears in a tool result in the run's own trajectory) plus plan conformance. Deterministic
structural portfolio inspection lives on `/work`; semantic cross-project status, risk synthesis, and recommendations run
through `/pulse` on demand or via the opt-in `scheduled_program_pulse` cron rule (`configs/rules/research/10-scheduled-program-pulse.json`,
toggled live via Pattern-B `RULE_CONFIG` KV) backed by run-scoped, replay-safe incremental cursors ([#268](https://github.com/C360Studio/semteams/issues/268)).
Custom work-classification buckets remain deferred to `horizon:post-mvp`.

`autoresearch` (`/optimize`) remains a shipped demonstration pack alongside `research`. It is not part of the initial
program-manager MVP story unless a concrete program-management journey requires metric optimization.

## MVP boundary

The MVP proves the program-manager view before introducing durable delegated project managers or autonomous project
action.

It must:

- load an operator-authored program, project, and repository configuration;
- observe activity from configured GitHub repositories through a deterministic product-owned adapter;
- maintain cursors and stable identities so repeated runs do not duplicate old activity;
- produce scheduled and on-demand program pulses;
- classify work as completed, in progress, waiting, or at risk;
- recommend projects that warrant attention and explain why;
- drill from a program finding into the supporting project and work-item evidence;
- keep facts, inferences, and recommendations visibly distinct; and
- preserve the existing human-requested research journey.

The first implementation slice is the smallest useful version of that promise:

> Produce an evidence-backed daily program pulse across configured projects and repositories.

Deeper targeted research over open-web or SemSource channels may enrich a pulse when the observed evidence is
insufficient; it is not a prerequisite for the first end-to-end proof. What is a prerequisite is the shared evidence
contract and the containment budget: the first proof must not ship a fetch-and-summarize pipeline with its own evidence
shape or an unbounded loop.

The MVP does not:

- create or modify issues;
- approve, merge, or implement pull requests;
- replace GitHub as the work system of record;
- treat docs drift as the primary product;
- make architecture or product decisions without the operator; or
- curate cross-product knowledge inside SemTeams.

Docs drift is one future project-insight finding. Its general form is SOP-version drift: a project whose manifest pins
an org SOP bundle version behind the current SOP release, where at least one change since the pin applies to that
project. The trigger is a versioned SOP release, never an individual lesson, and the recommendation is one adoption
issue per project per version. Trending-topic reports are a standing research use case. Neither needs its own product
identity.

## Authority ladder

Authority expands only after the preceding stage is trustworthy:

1. Observe the program.
2. Recommend where attention is needed.
3. Explain the affected project and evidence.
4. Propose an action.
5. Perform a human-approved action.
6. Monitor the action's outcome.
7. Retain project-local lessons and export eligible lessons to SemMem.

The MVP stops at stage 3. Issue filing and pull-request review arrive through explicit, auditable approval policy; they
are not implied by always-on operation.

## Sem ecosystem boundaries

- **SemStreams** is retired as a dependency; frozen `8b99efe9` is the provenance of the absorbed agent runtime and the
  prior migration baseline.
- **SemEngine** owns the shared graph, transport, mutation, rule, lifecycle/projection and generic durability
  contracts and is SemTeams's only substrate (ADR-065). Generic attempt/effect/replay mechanics remain planned work, not a shipped guarantee for SemTeams.
- **SemTeams** owns portfolio configuration, program observation, synthesis, recommendations and operator-facing
  journeys, and the agent runtime and pack integration ADR-061 assigned to it.
- **SemDev** currently implements the maker-side issue-to-reviewed-PR workflow. It will be absorbed as a development
  pack with its harness-owned outcomes, sandbox execution and clean-room verification preserved.
- **SemSource** supplies code, documentation, and change evidence through its supported service interfaces.
- **SemMem** ingests lessons pushed from Sem ecosystem instances, curates them into ecosystem practices, and owns
  the org SOP repository's content policy. It files SOP items as structured issues; it does not author PRs. Practices
  reach consumers as versioned SOP releases, which are the trigger, and over MCP for runtime retrieval, which is never
  the trigger.
- **GitHub** remains the human-visible work bus and authority for repository work state.

Managers and curators propose or file issues under explicit authority. The development workflow owns implementation
and PR authoring; the program manager may independently review the result for the operator. Moving that workflow
inside SemTeams does not grant every pack write authority or duplicate its quality gates. GitHub and OpenSpec
artifacts remain visible work records.

Edges to separate services such as SemSource and SemMem remain visible GitHub artifacts or governed contracts with
provenance and idempotency, never a shared graph or an ad-hoc private API. SemDev follows that boundary while it is
still a separate service; future internal pack execution uses the common runtime. Lessons flow in to SemMem by push;
institutional knowledge flows back out only as SOP releases.

## Release posture

The current compatibility baseline is SemEngine `v0.1.0-alpha.16` (#404); frozen SemStreams
`8b99efe9c66a4faa4fa509f9f62cc6bad8392128` is the prior baseline and the source of the absorbed agent runtime. Dependency dates do not override
consumer-contract, recovery, state or product qualification gates; the former rolling-beta posture no longer defines
this migration.

GitHub issues own sequencing and release membership. This document defines the destination and boundaries; it is not a
second backlog.
