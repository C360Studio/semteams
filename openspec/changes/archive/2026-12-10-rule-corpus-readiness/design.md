# Design: rule-corpus readiness on the frozen pin (#405)

## Context

- Target engine: SemEngine `processor/rule` at `v0.1.0-alpha.16` (`fc5b464e9a92`). Its `MIGRATION.md` at that commit
  says `entity_watch_buckets` is gone (`:15`, refused per `:111`), the action cap defaults to 3 and never resets
  (`:38`, `processor/rule/action_id.go:15`), an action that must keep firing sets `"max_iterations": 0` (`:44-50`),
  and the rule-level field is only `$state.max_iterations` (`:53-54`). The ledger's "Alpha.11 checkpoint"
  (`docs/migrations/semengine-port-ledger.md`, rows 2b, 2d, 3, firing-cap note) found the same at `alpha.11` and is
  kept as historical evidence.
- Both bootstraps watch `ENTITY_STATES` through `"entity_watch_buckets": {"ENTITY_STATES": ["c360.*.*.*.*.*"]}`
  (`configs/flow-bootstrap.json:274-278`, same in `configs/e2e-flow-bootstrap.json`); `platform.org` is `c360`
  (`configs/flow-bootstrap.json:3-4`).
- 49 files are loaded (`configs/flow-bootstrap.json:355-403`): 48 entity rules on `*.*.agentic-loop.agent.execution.*`
  or `*.*.chain.agent.execution.*`, one cron (`research/10`). They hold 62 actions.
- `TestWiredRulesNarrowEntityPattern` (`test/contract/predicate_contract_test.go:503`) asserts each pattern equals
  `loopEntityPattern` (`:470`, literal) or `agentrun.EntityIDPattern` (`:472`, upstream `*.*.chain...`), and its
  watch-reachability helper (`:633`) deliberately tests intersection because rule patterns left org as `*`.
  `runAnchorPattern` (`test/contract/governed_skg_reconcile_test.go:106`) compares against the same literal.
- Frozen engine: an action's `max_iterations` resolves nil → 3, 0 → unlimited (semstreams
  `processor/rule/actions.go:323-344`, `action_id.go:17,121-125` at `8b99efe9`). Its field comment says "match-cycle",
  but the evaluator carries `ActionIterations` across match exits and re-entries (`stateful_evaluator.go:188-207`) and
  skips once the count reaches the cap (`:398-423`), so the frozen cap is already lifetime per rule and entity, like
  SemEngine's (review round 1 on PR #450). An explicit 3 is the frozen default; an explicit 0 lifts the cap today. A rule-level `max_iterations` is a real per-entity cap today:
  `TestReviewerRejectedRetry_PerEntityCounterScope` (`test/contract/research_loop_budget_test.go:450-517`) pins 3
  firings on one reviewer entity across re-entries. Cron rules are not capped at SemEngine (`fire.go:117-129` per
  #405).
- Rule-level `max_iterations` is set on research 05 (3), 06 (3), autoresearch 09 (2), 10 (3) — each with one
  `publish_agent` action — and autoresearch 10b (3), whose one action is an `add_triple` recording
  `autoresearch.reply.clarification` (`configs/rules/autoresearch/10b-descended-needs-clarification-replan.json:42-49`).
  `autoresearch/05` sets `max_iterations: 0` on two of its four actions.
- Re-entry candidates on the run entity (`*.*.chain...`), which toggles on every pause and resume:
  `agent-run/09`, `11`, `12`, `13`; `agent-run/01b` re-fires on redispatch (ledger firing-cap note).
- `AGENTS.md:129` names `TestResearchContainment`, which is not a Go test; `.agents/rules-index.md:30` names
  `test/contract/research_pack_test.go`. The containment tests are `TestResearchSpawnLoopBudgets` and
  `TestResearchPlannerFanOutSchemasAndEnforcement` (`test/contract/research_loop_budget_test.go:37,157`).
  `AGENTS.md` is 23,976 bytes (cap: strictly under 24,000).

## Goals / Non-Goals

Goals: the loaded corpus loads and behaves the same under SemEngine's rules as on the frozen engine, with each change
accepted on the frozen pin and guarded by a test that can fail. The one frozen behaviour change is intended: the
actions set to 0 stop stalling after their third firing on one run (`TestFrozenCapRoundsBeyondDefault`). Non-goals: see `proposal.md`.

## Decisions

**D1. Where the org comes from.** (a) Recommended: write the literal org into the 48 patterns with a one-off script
and add a contract test that reads `platform.org` from both bootstraps, requires them equal, and requires every loaded
entity pattern's first segment to equal it (a `*` fails). Cost: 48 one-line edits; a new org is a sed plus a red test
that names every stale file. (b) Substitute `${platform.org}` at load: neither engine expands variables in
`entity.pattern`, so it needs engine work (sister repository) or a SemTeams pre-processor of rule files.
The existing tests change from equality with `*.*.<system>...` to "org segment equals config org and the remaining
five segments equal the family suffix", so `agentrun.EntityIDPattern` still drives the run suffix.
Adopter seam: a new rule file written with `*.*.` fails with the expected pattern in the message. Doing nothing:
after #404 every rule sees every org's entities on a shared NATS.

**D2. How a cap decision is recorded** (judge ruling on PR #450). Recommended: every loaded action carries an explicit
`max_iterations`. Preserve 3 where the audit establishes the default remains suitable; use 0 for actions that must keep
firing, and the existing deliberate bound where applicable. Record the reasons in the required PR audit table, which
also states that the cron rule stays uncapped at SemEngine. A flat contract test traverses the loaded actions and
rejects a missing cap; no registry of rules or mutually exclusive classification is introduced. Alternative rejected:
a test-side map of single-entry rules with reasons, which duplicated the rule inventory without proving its reasons.
An explicit 3 restates the frozen default, so it changes nothing today; it does not claim three firings are expected.
An explicit 0 changes frozen behaviour on purpose: before it, a fourth clarification or approval round on one run hit
the cap and left the run parked. A behaviour test drives five rounds through the frozen evaluator for each 0 site and
a 3 control. The flat test enumerates every action list either engine runs, including `on_recovery` and
`on_deadline`, with a sensitivity test per list.
Adopter seam: a new loaded action without `max_iterations` fails the test, which names the file and action index.

**D3. The five rule-level bounds** (judge ruling on PR #450). Recommended: for each of the five rules with a
rule-level bound, copy that bound to its existing action: four `publish_agent` actions and autoresearch/10b's
`add_triple` action. Keep the rule-level field until #404 removes it (a comment on #404). A table-driven contract
assertion checks all five action values against their rule-level values; the existing per-entity behaviour test is
reused, and no action is added or changed beyond the field. On the frozen engine the action value equals the
rule-level bound, which already limits firings per entity, so behaviour is unchanged; after the swap the action cap
carries the bound. These remain per-entity bounds, not limits across fresh loop identities. Rejected:
deleting the rule-level field now (drops a real frozen cap) or leaving only it (reads as a cap at SemEngine).

**D4. The doc fix.** Recommended: point the containment row in `.agents/rules-index.md:30` to
`research_loop_budget_test.go` and its two named tests; update `AGENTS.md:129`'s existing test reference to
`TestResearchSpawnLoopBudgets` (+5 bytes → 23,981). Preserve other independently relevant references without
implying these functions live there. Rejected: a `TestResearchContainment` wrapper test. No new rules row for D1–D3:
they are pack-config contracts enforced by named tests and the spec Requirement, and a row would push `AGENTS.md`
past its cap.

## Risks / Trade-offs

- Boot-time projection containment (contract `entity_pattern` ⊇ rule pattern): `c360.*.chain...` is a subset of the
  contracts' `*.*.chain...`, so it narrows safely; the mock-LLM journey and `TestReconcile_*` confirm it at load.
- Structural cap-presence tests cannot prove the audit's re-entry classifications. Implementation review checks the
  repeatable actions against the table; a wrong 3 surfaces after #404 as a `rule.action.capped` statement, not
  silently.

## Migration Plan

Config and test edits only; no data, KV or stream change. Rollback is a revert. #404 then removes
`entity_watch_buckets` and the rule-level fields with no semantic edit left.

## Open Questions

None beyond D1–D4, each with a recommended option above.
