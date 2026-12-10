# Make the live rule corpus SemEngine-ready on the frozen pin

Approved-by:

Track: design. This change adds a spec Requirement to `runtime-composition`. It touches no gate file
(`.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`); it edits two agent
instruction files (`AGENTS.md`, `.agents/rules-index.md`), so the pull request is a code pull request for review.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Every live rule names the organisation it watches in its own pattern, and a test reads that organisation from the
  product config, so the rules keep ignoring other organisations' records once the shared watch filter goes away.
- Every rule action that can fire again for the same run or loop says how often it may fire, and a test fails when a
  new one does not, so pause/resume and approval rounds keep working past the third round after the engine swap.
- The five retry and clarification rules keep their three-round (two for one autoresearch rule) bound by stating it
  on the action as well; the old rule-wide field stays until the engine swap removes it, so nothing changes today.
- The agent rules file names the containment test that really exists; no new rule row is added, because the file
  is 24 bytes under its size cap.

## Why

SemEngine's rule engine (`processor/rule` at `v0.1.0-alpha.11`) refuses `entity_watch_buckets`, never resets its
per-action firing cap (default 3 per action, rule and entity), and treats a rule-level `max_iterations` as a readable
value, not a limit (`docs/migrations/semengine-port-ledger.md`, "Alpha.11 checkpoint", rows 2b, 2d, 3 and the
firing-cap note). The swap (#404) should change engines, not rule semantics, so the corpus is made ready first, on
the frozen pin, where every edit here is accepted and behaves as today.

## What changes

- 48 loaded entity rules: `entity.pattern` first segment `*` becomes the configured org (`c360`).
- Loaded actions that can re-enter for one rule and one entity carry an explicit `max_iterations` (0 or a bound),
  justified by a cap-audit table in the pull request.
- Five rules with a rule-level `max_iterations` also state that bound on their action.
- A contract test derives the org from `platform.org` and checks every loaded entity pattern; a contract test fails
  when a loaded action lacks a recorded cap decision; each gets a paired mutation check.
- `AGENTS.md` and `.agents/rules-index.md` name `TestResearchSpawnLoopBudgets` instead of `TestResearchContainment`.

## Non-goals

- The `publish_agent` handler, `RegisterWith` wiring, `run_scope` tests, removing `entity_watch_buckets` or the
  rule-level `max_iterations` field (all #404).
- Parked packs (`create-change`, `proof-readiness`, `dev-from-task`, `dev-via-test`): not loaded, not edited.
- Run-wide retry or cost ceilings across fresh loop identities (semengine#24, #408).
- Engine retry of a failed action and "ends or fails loudly" (semengine#704): carried to #408.

## Impact

- `configs/rules/{research,autoresearch,coordinator,agent-run,ops}/*.json` (loaded files only), contract tests under
  `test/contract/`, `openspec/specs/runtime-composition/spec.md` at archive, `AGENTS.md` (+5 bytes, 23,981),
  `.agents/rules-index.md`.
- No runtime behaviour change on the frozen pin; `main` stays green on its own.

Closes #405; addresses #412.
