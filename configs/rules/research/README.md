# Research category rule pack

**ADR-042 §Phase 2 redesign — MVP-2 first category.** Category-keyed
rule pack that drives the `research` task class: a plan → gather →
synthesize → reviewer-research arc, terminating on the reviewer's
`decide(action=approved)` (which wakes the coordinator to compose a
user-facing reply).

This pack runs through the substrate singletons configured by
`configs/flow-bootstrap.json`. It is one of two product-facing category
packs in the live runtime alongside `autoresearch` ([ADR-058](../../../docs/adr/058-beta159-realignment-and-demo-lane-focus.md)),
and powers both open-ended external investigation (`/research`) and
read-only portfolio/project **status report** synthesis (`/status`) by
equipping `researcher-research-gather` with `github_read` alongside
`web_search` and `bash` ([ADR-060](../../../docs/adr/060-program-manager-direction-and-research-design.md),
[#267](https://github.com/C360Studio/semteams/issues/267)).

## Naming convention

Per ADR-042 open question #2, role tokens follow
`<cognitive-role>-<category>-<phase?>`:

| Role token | Phase | Persona dir (MVP-3) |
|---|---|---|
| `researcher-research-plan` | plan | `configs/personas/fragments/researcher-research-plan/` |
| `researcher-research-gather` | gather | `configs/personas/fragments/researcher-research-gather/` |
| `researcher-research-synthesize` | synthesize | `configs/personas/fragments/researcher-research-synthesize/` |
| `reviewer-research` | (single-phase) | `configs/personas/fragments/reviewer-research/` (already exists) |

The `<cognitive-role>-<category>` prefix lets `ls
configs/personas/fragments/ | grep ^researcher-research-` enumerate
the pack's personas in phase order, and lets contract tests assert
three-way consistency (persona dirs ∪ role tokens emitted by rules ∪
role names referenced in coordinator delegations).

## No chain.mode / phasevalidator / chainstall

The pack deliberately omits the gating triples used by the legacy
research-mode-transition pack:

- `chain.mode.classification` — pack identity replaces chain-entity mode
- `chain.phase_transition.proceed.{gather,synthesize,architect}` —
  phase-validator sentinels; pack uses direct role+decision matches
- `chain.spec_mode_gate.proceed`, `chain.qa_mode_gate.proceed` —
  dev-via-spec only; not relevant for research
- `chain.recovery.proceed` — retired recoverycounter sentinel; per-entity
  rule counters do not replace its chain-wide bound
- `evidence.summary_ready` — builder-only gate; not relevant for research

A contract test
(`test/contract/research_rule_pack_test.go::TestResearchRulePack_NoChainMachinery`)
pins this — the pack must boot without any of the retired
`cmd/semteams/{chainmode,phasevalidator,chainstall,recoverycounter}/`
machinery.

## Rules

| File | Trigger | Spawn |
|---|---|---|
| `01-coordinator-research-spawn.json` | coordinator decide(research) | researcher-research-plan |
| `02-plan-to-gather.json` | researcher-research-plan decide(gather, subtopics=[…]) | **N parallel researcher-research-gather** (ADR-046 for_each) |
| `03a-gather-stamp-completion-on-plan.json` | researcher-research-gather decide(synthesize) | (stamp `research.gather.completed-subtopic` on PLAN loop — counter half of the JOIN) |
| `03b-synthesize-when-all-gathers-complete.json` | PLAN loop's stamp counter `length_eq` PLAN's subtopics.length | researcher-research-synthesize (aggregates N gather siblings) |
| `04-synthesize-to-reviewer.json` | researcher-research-synthesize decide(emit) | reviewer-research |
| `05-reviewer-rejected-retry.json` | reviewer-research decide(insufficient) | researcher-research-plan (per-entity rule max_iterations=3) |
| `06-needs-clarification-replan.json` | any pack role decide(needs_clarification) | coordinator (per-entity rule max_iterations=3) |
| `07-reviewer-approved-to-coordinator.json` | reviewer-research decide(approved) | coordinator (wake-up for respond_direct) |
| `08-loop-failed-pause.json` | any pack role outcome=failed | chain.paused.marker triple (operator surface) |
| `10-scheduled-status-report.json` | cron (`0 9 * * *`, `cooldown: 20h`, shipped `enabled: false`; live-toggled via Pattern-B `RULE_CONFIG` KV) | coordinator (`@status` prompt) |

### Loop containment and recovery limits

Each `publish_agent` spawn requests a role-specific iteration ceiling:

| Spawned role | Requested `loop_max_iterations` |
|---|---:|
| researcher-research-plan (initial and retry) | 12 |
| researcher-research-gather | 20 |
| researcher-research-synthesize | 24 |
| reviewer-research | 8 |
| coordinator (clarification, approval wake-ups, and scheduled status report) | 8 |

The loop component clamps each request to its configured ceiling. The
framework's iteration-budget signal reports the effective budget for that
loop; personas use that signal to leave room for their terminal decision.
These ceilings contain individual loops. They do not guarantee evidence
quality, successful completion, or a total run budget.
The agent loop enforces exhaustion when handling a model response:
one further request can be emitted before that guard rejects the response
with `LoopFailedEvent` reason `max_iterations`, even if it looks like
completion. The configured values are not exact provider-call or cost ceilings.

The top-level rule `max_iterations=3` in rules 05 and 06 is separate:
its counter is scoped to a triggering entity. Every newly spawned reviewer
or research loop is a new entity, so it does **not** cap research-wide retries.
This is partial containment for [#272](https://github.com/C360Studio/semteams/issues/272),
not a chain-wide recovery guarantee (upstream tracking: `semstreams#383`,
`semstreams#1005`, `semengine#24`).

Rule 05 sends reviewer `insufficient` directly to PLAN. Rule 06 sends
`needs_clarification` to the coordinator, which chooses `research`,
`ask_user`, or `respond_direct` subject to deployment policy. Only a
`research` re-dispatch starts another PLAN, whose `parent_loop_id` points
to the coordinator and whose framing comes from the coordinator's reason.

### Fan-out shape (rules 02, 03a, 03b)

The planner emits `decide(action="gather", subtopics=[…])`. The `subtopics` list is the planner's epic decomposition, one-to-one, bounded at **1..4 items** ([ADR-060 §7](../../../docs/adr/060-program-manager-direction-and-research-design.md) / [#272](https://github.com/C360Studio/semteams/issues/272)):

- Both `emit_plan` (`epics`) and `decide` (`subtopics`) advertise `minItems: 1, maxItems: 4` in their tool schemas.
- `devviaspec.Plan.Validate()` rejects `emit_plan` payloads with `< 1` or `> 4` epics.
- `cmd/semteams/tools/researchdecide` wraps `decide` via `SkipBuiltins: ["bash", "decide"]` and rejects `subtopics` outside `1..4` (or missing `subtopics` on `action="gather"`) with `ToolErrorInvalidArgs` and `StopLoop: false` **before** any triples are published, keeping the planner loop alive to self-correct within its `loop_max_iterations` budget (`12`).
- Rule 02 gates on `coordinator.decision.subtopics` matching a 1..4 element JSON string-array regex as defense-in-depth (since `decide` stores `coordinator.decision.subtopics` as a single JSON-encoded `[]string` triple) before its `for_each` over `coordinator.decision.subtopics` spawns one `researcher-research-gather` per item in parallel, each carrying `$subtopic` as its scope.

Each gatherer's `decide(action="synthesize")` triggers rule 03a, which uses the beta.83 `subject` override to stamp `research.gather.completed-subtopic` on the PLAN loop entity (Object = the gather's own loop id, so the predicate-set deduplicates naturally).

Rule 03b fires on the PLAN loop entity whenever its triples change, matching when the counter's `length_eq` equals the planner's subtopics list length (resolved dynamically via beta.84's `.length` substitution — `$entity.triple.coordinator.decision.subtopics.length`). It spawns ONE researcher-research-synthesize, passing `gather_loop_ids` (the accumulated counter list) so synthesize can `read_loop_result` on each sibling without graph-query tools.

N=1 (non-decomposable prompts) is a first-class case: the planner emits `subtopics=["<the whole question>"]`, rule 02 spawns one gatherer, rule 03a stamps once, rule 03b's `length_eq` matches at count=1, synthesize aggregates one source. No special path.

**Partial failure caveat (Phase A):** if any of the N gatherers terminates `needs_clarification` or `outcome=failed`, the counter never reaches the subtopics length and rule 03b never fires — the chain wedges visibly via rule 08's `chain.paused.marker` (for failures) or routes through rule 06 (for `needs_clarification`). Phase B may add a partial-success recovery rule; today, operator intervention or coordinator re-plan is the recovery.

Approved is terminal apart from the coordinator wake-up. `respond_direct`
publishes the user-facing reply via the existing
`configs/rules/coordinator/03b-respond-direct.json`, which is loaded
alongside this pack from the bootstrap config.

## Migration posture

When MVP-7 retires the chain.mode machinery,
`configs/rules/research-mode-transition/` and
`configs/rules/research-iterative/` delete in the same PR; this pack
takes over the research arc entirely.
