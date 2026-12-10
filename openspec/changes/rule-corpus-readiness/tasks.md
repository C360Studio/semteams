# Tasks: rule-corpus readiness on the frozen pin (#405)

## 1. Approval

- [ ] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1–D4) and the spec delta at the digest `task spec:queue` prints. Re-approval needed after review round 1 corrected the frozen-behaviour claims (the earlier `Judged-by:` digest is stale). Hold: OPEN-Q proposal awaits owner approval

## 2. Org-first entity patterns (D1)

- [x] 2.1 Rewrite the first segment of `entity.pattern` from `*` to `c360` in the 48 loaded entity rules (`configs/flow-bootstrap.json:355-403`), keeping `entity_watch_buckets`. Acceptance: no loaded file's pattern starts with `*.`; the parked packs' files are unchanged.
- [x] 2.2 Contract test: read `platform.org` from both bootstraps (equal, non-empty), require every loaded entity rule's pattern first segment to equal it; move `TestWiredRulesNarrowEntityPattern` (`test/contract/predicate_contract_test.go:503`) and `runAnchorPattern` (`test/contract/governed_skg_reconcile_test.go:106`) to org plus family suffix, the run suffix still from `agentrun.EntityIDPattern`. Acceptance: `go test ./test/contract/... -run 'TestWiredRules|TestReconcile|TestLoadedRule'`; `task mutate:check` with a mutant that accepts `*` reports `detection`.
- [x] 2.3 If `research/01` changes, update the `TestRuleFamilyLiveSourceProjection` SHA pin (`docs/migrations/rule-family-consumer/README.md`). Acceptance: `go test ./test/contract/... -run TestRuleFamilyLiveSourceProjection`.

## 3. Firing caps (D2, D3)

- [x] 3.1 Cap audit of the 62 actions in the 49 loaded files, posted as a PR comment table (rule, entity pattern, can it re-enter for one entity, value and reason; the cron rule noted as uncapped at SemEngine); set an explicit `max_iterations` on every loaded action: 3 where the default stays suitable, 0 where it must keep firing (candidates `agent-run/01b`, `09`, `11`, `12`, `13`), or the bound the rule already sets. Acceptance: the comment link in the PR body.
- [x] 3.2 Copy the rule-level bound to the existing action of research 05, 06, autoresearch 09, 10 (`publish_agent`) and autoresearch 10b (`add_triple`), keeping the rule-level field; comment on #404 that it removes the rule-level field. Acceptance: a table-driven assertion in `test/contract/research_loop_budget_test.go` checks the five action values equal their rule-level values; `go test ./test/contract/... -run TestReviewerRejectedRetry_PerEntityCounterScope` still passes; the #404 comment link in a PR comment.
- [x] 3.3 Flat contract test: every loaded action sets `max_iterations`. Acceptance: `task mutate:check` with a mutant that skips the check reports `detection`.

## 4. Docs and verification

- [x] 4.1 `.agents/rules-index.md:30` points the containment row to `test/contract/research_loop_budget_test.go` (`TestResearchSpawnLoopBudgets`, `TestResearchPlannerFanOutSchemasAndEnforcement`); `AGENTS.md:129` names `TestResearchSpawnLoopBudgets` (D4). Acceptance: `wc -c < AGENTS.md` below 24,000; `task ateam:doctor`.
- [ ] 4.2 `task validate` green on a clean tree at the review head. Acceptance: result quoted in the `Review request` comment.
- [x] 5.1 Review round 1 (HIGH): correct the frozen-behaviour claims in `proposal.md`, `design.md` and the spec delta. The frozen evaluator keeps `ActionIterations` across match exits (semstreams `processor/rule/stateful_evaluator.go:188-207,398-423` at `8b99efe9`), so the explicit 0 caps are a frozen behaviour fix. Add `TestFrozenCapRoundsBeyondDefault`. Acceptance: it drives five rounds per 0 site plus a 3 control; a config mutant that sets agent-run/12 back to 3 reports `detection` (expected 5, actual 3).
- [x] 5.2 Review round 1 (HIGH): make `loadedRuleFile.allActions` enumerate `on_recovery` and `on_deadline`, and add the per-list sensitivity test `TestLoadedRuleFileEnumeratesEveryActionList`. Acceptance: a `go test -overlay` mutant that drops `on_recovery` reports `detection` at the test's `require.Len`.
- [ ] 4.3 Archive the change (`openspec archive rule-corpus-readiness`) after `Verdict: APPROVE`, in one documents-only commit that moves test citations to `openspec/specs/runtime-composition/spec.md`.
