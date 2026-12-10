# Make the live rule corpus SemEngine-ready on the frozen pin

Approved-by:
Judged-by: codex (gpt-6-astra, high) sha256:2223828ec57b

Track: design. This change adds a spec Requirement to `runtime-composition`. It touches no gate file
(`.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`); it edits two agent
instruction files (`AGENTS.md`, `.agents/rules-index.md`), so the pull request is a code pull request for review.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Every live rule names the organisation it watches in its own pattern, and a test reads that organisation from the
  product config, so the rules keep ignoring other organisations' records once the shared watch filter goes away.
- Every live rule action states how often it may fire, with the reason for each value in the pull request's audit
  table, and a test fails when one does not, so pause/resume and approval rounds keep working past the third round
  after the engine swap.
- The five retry and clarification rules keep their bound (three, or two for one autoresearch rule) by stating it on
  their existing action as well; the old rule-wide field stays until the engine swap removes it, so nothing changes
  today.
- The agent rules files name the containment tests that really exist; no new rule row is added, because `AGENTS.md`
  is 24 bytes under its size cap.

## Why

SemEngine's rule engine (`processor/rule` at `v0.1.0-alpha.16`, `fc5b464e`) refuses `entity_watch_buckets`, never
resets its per-action firing cap (default 3 per action, rule and entity), and treats a rule-level `max_iterations` as
a readable value, not a limit (`processor/rule/MIGRATION.md:13-59` at `fc5b464e`). The same findings were first
verified at `alpha.11` (`docs/migrations/semengine-port-ledger.md`, "Alpha.11 checkpoint", rows 2b, 2d, 3 and the
firing-cap note), kept here as historical evidence. The swap (#404) should change engines, not rule semantics, so the
corpus is made ready first, on the frozen pin, where every edit here is accepted and behaves as today.

## What changes

- 48 loaded entity rules: `entity.pattern` first segment `*` becomes the configured org (`c360`).
- All 62 loaded actions carry an explicit `max_iterations` (3 where the default stays right, 0 where the action must
  keep firing, or an existing deliberate bound), justified by a cap-audit table in the pull request.
- Five rules with a rule-level `max_iterations` also state that bound on their existing action.
- Contract tests: the org comes from `platform.org` and every loaded entity pattern names it; every loaded action
  sets `max_iterations`; the five action bounds equal their rule-level values. Each gets a paired mutation check.
- `AGENTS.md` and `.agents/rules-index.md` point at `test/contract/research_loop_budget_test.go` and its tests
  instead of `TestResearchContainment`.

## Non-goals

- The `publish_agent` handler, `RegisterWith` wiring, `run_scope` tests, removing `entity_watch_buckets` or the
  rule-level `max_iterations` field (all #404).
- Parked packs (`create-change`, `proof-readiness`, `dev-from-task`, `dev-via-test`): not loaded, not edited.
- Run-wide retry or cost ceilings across fresh loop identities (semengine#24, #408).
- Engine retry of a failed action and "ends or fails loudly" (semengine#704): carried to #408.

## Impact

- `configs/rules/{research,autoresearch,coordinator,agent-run,ops}/*.json` (loaded files only), contract tests under
  `test/contract/`, `openspec/specs/runtime-composition/spec.md` at archive, `AGENTS.md`, `.agents/rules-index.md`.
- No runtime behaviour change on the frozen pin; `main` stays green on its own.

Closes #405; addresses #412.
