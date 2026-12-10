# Design: rule-corpus readiness on the frozen pin (#405)

## Context

- Both bootstraps watch `ENTITY_STATES` through `"entity_watch_buckets": {"ENTITY_STATES": ["c360.*.*.*.*.*"]}`
  (`configs/flow-bootstrap.json:274-278`, same in `configs/e2e-flow-bootstrap.json`); `platform.org` is `c360`
  (`configs/flow-bootstrap.json:3-4`). SemEngine refuses that key (ledger row 3, `processor/rule/MIGRATION.md:13-33`).
- 49 files are loaded (`configs/flow-bootstrap.json:355-403`): 48 entity rules on `*.*.agentic-loop.agent.execution.*`
  or `*.*.chain.agent.execution.*`, one cron (`research/10`). They hold 62 actions.
- `TestWiredRulesNarrowEntityPattern` (`test/contract/predicate_contract_test.go:503`) asserts each pattern equals
  `loopEntityPattern` (`:470`, literal) or `agentrun.EntityIDPattern` (`:472`, upstream `*.*.chain...`), and its
  watch-reachability helper (`:633`) deliberately tests intersection because rule patterns left org as `*`.
  `TestReconcile_ResolvedTargetsWithinContractScope` and `runAnchorPattern`
  (`test/contract/governed_skg_reconcile_test.go:106`) compare against the same literal.
- Frozen engine: an action's `max_iterations` is a per rule+entity **match-cycle** cap, nil → 3, 0 → unlimited
  (semstreams `processor/rule/actions.go:323-344`, `action_id.go:17,121-125` at `8b99efe9`). A rule-level
  `max_iterations` is a real per-entity cap today: `TestReviewerRejectedRetry_PerEntityCounterScope`
  (`test/contract/research_loop_budget_test.go:450-517`) pins 3 firings on one reviewer entity across re-entries.
- SemEngine `alpha.11`: the action cap never resets and the rule-level field is only `$state.max_iterations`
  (ledger rows 2b and the firing-cap note; `processor/rule/action_id.go:15`, `MIGRATION.md:53-55`). Rule-level
  `max_iterations` is set on research 05 (3), 06 (3), autoresearch 09 (2), 10 (3), 10b (3). `autoresearch/05` already
  sets `max_iterations: 0` on two of its four actions.
- Re-entry candidates on the run entity (`*.*.chain...`), which toggles on every pause and resume:
  `agent-run/09`, `11`, `12`, `13`; `agent-run/01b` re-fires on redispatch (ledger firing-cap note).
- `AGENTS.md:129` names `TestResearchContainment`, which is not a Go test; `.agents/rules-index.md:30` names
  `test/contract/research_pack_test.go`. `AGENTS.md` is 23,976 bytes (cap: strictly under 24,000).

## Goals / Non-Goals

Goals: the loaded corpus loads and behaves the same under SemEngine's rules as on the frozen engine, with each change
neutral on the frozen pin and guarded by a test that can fail. Non-goals: see `proposal.md`.

## Decisions

**D1. Where the org comes from.** (a) Recommended: write the literal org into the 48 patterns with a one-off script
and add a contract test that reads `platform.org` from both bootstraps, requires them equal, and requires every loaded
entity pattern's first segment to equal it (a `*` fails). Cost: 48 one-line edits; a new org is a sed plus a red test
that names every stale file. (b) Substitute `${platform.org}` at load: neither engine expands variables in
`entity.pattern`, so it needs engine work (sister repository) or a SemTeams pre-processor of rule files, which is the
competing-config-layer AGENTS.md § 1 warns against. Forecloses nothing (a) does not.
The existing tests change from equality with `*.*.<system>...` to "org segment equals config org and the remaining
five segments equal the family suffix", so `agentrun.EntityIDPattern` still drives the run suffix.
Adopter seam: a new rule file written with `*.*.` fails `TestWiredRulesNarrowEntityPattern` with the expected pattern
in the message. Doing nothing: after #404 every rule sees every org's entities on a shared NATS.

**D2. How a cap decision is recorded.** (a) Recommended: every action on a rule that can re-enter for one entity
carries an explicit `max_iterations` (0 = unlimited, N = deliberate bound); every other loaded rule is listed in a
test-side map `singleEntryRules` keyed by rule id with a one-line reason (e.g. "loop entity reaches this terminal
state once"). A loaded rule in neither set fails, as does a listed rule whose actions set `max_iterations` (no double
bookkeeping). Cost: one map of about 40 entries; reasons are reviewable in one place. (b) Require `max_iterations` on
all 62 actions: visible in every file, but 40-odd `max_iterations: 3` lines would read as deliberate bounds when they
only restate the default, and a value other than 3 changes frozen behaviour. (c) Record the reason in rule
`metadata`: keeps it beside the rule but the engine ignores it and nothing ties the text to behaviour.
Adopter seam: adding a loaded rule forces a choice; the failure names both remedies.

**D3. The five rule-level bounds.** (a) Recommended: add the same value as `max_iterations` on the rule's spawning
action now, and leave the rule-level field until #404 deletes it with `entity_watch_buckets` (a task appended to #404
by issue comment). On the frozen engine the action value equals the default 3 (autoresearch/09: 2 narrows within one
match cycle, where the action fires once, so no change); after the swap the action cap carries the bound the
rule-level field carried. `TestReviewerRejectedRetry_PerEntityCounterScope` gains an assertion that the action states
the bound. (b) Delete the rule-level field now: drops a real frozen cap today. (c) Leave it: after #404 it reads as
a cap and is not one (the issue's finding 3).

**D4. The doc fix.** (a) Recommended: `AGENTS.md:129` names `TestResearchSpawnLoopBudgets` (+5 bytes → 23,981);
`.agents/rules-index.md:30` names `TestResearchSpawnLoopBudgets` and `TestResearchPlannerFanOutSchemasAndEnforcement`
beside `research_pack_test.go`. (b) Add a `TestResearchContainment` wrapper: a test that exists to satisfy a doc.
No new rules row for D1/D2: they are pack-config contracts enforced by named tests and the spec Requirement, and a
row would push `AGENTS.md` past its cap.

## Risks / Trade-offs

- Boot-time projection containment (contract `entity_pattern` ⊇ rule pattern): `c360.*.chain...` is a subset of the
  contracts' `*.*.chain...`, so it narrows safely; the mock-LLM journey and `TestReconcile_*` confirm it at load.
- Re-entry is judged from conditions, not run: the cap table can miss a loop-entity rule whose conditions toggle.
  Mitigation: D2 makes the judgement explicit per rule and reviewable; a wrong "single entry" surfaces after #404 as a
  `rule.action.capped` statement, not silently.
- The mutation checks prove the tests can fail, not that every reason in `singleEntryRules` is true.

## Migration Plan

Config and test edits only; no data, KV or stream change. Rollback is a revert. #404 then removes
`entity_watch_buckets` and the rule-level fields with no semantic edit left.

## Open Questions

None beyond D1–D4, each with a recommended option above.
