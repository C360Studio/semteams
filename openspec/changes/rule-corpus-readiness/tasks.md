# Tasks: rule-corpus readiness on the frozen pin (#405)

## 1. Approval

- [ ] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1–D4) and the spec delta at the digest `task spec:queue` prints. Hold: OPEN-Q proposal awaits owner approval

## 2. Org-first entity patterns (D1)

- [ ] 2.1 Rewrite the first segment of `entity.pattern` from `*` to `c360` in the 48 loaded entity rules (`configs/flow-bootstrap.json:355-403`), keeping `entity_watch_buckets`. Acceptance: `git grep -n '"pattern": "\*\.\*\.' -- $(loaded files)` is empty; the parked packs' files are unchanged.
- [ ] 2.2 Contract test: read `platform.org` from both bootstraps (equal, non-empty), require every loaded entity rule's pattern first segment to equal it; move `TestWiredRulesNarrowEntityPattern` (`test/contract/predicate_contract_test.go:503`) and `runAnchorPattern` (`test/contract/governed_skg_reconcile_test.go:106`) to org plus family suffix, the run suffix still from `agentrun.EntityIDPattern`. Acceptance: `go test ./test/contract/... -run 'TestWiredRules|TestReconcile|TestLoadedRule'`; `task mutate:check` with a mutant that accepts `*` reports `detection`.
- [ ] 2.3 If `research/01` changes, update the `TestRuleFamilyLiveSourceProjection` SHA pin (`docs/migrations/rule-family-consumer/README.md`). Acceptance: `go test ./test/contract/... -run TestRuleFamilyLiveSourceProjection`.

## 3. Firing caps (D2, D3)

- [ ] 3.1 Cap audit of the 62 actions in the 49 loaded files, posted as a PR comment table (rule, entity pattern, can it re-enter for one entity, cap decision); add `max_iterations` where it says so (candidates `agent-run/01b`, `09`, `11`, `12`, `13`). Acceptance: the comment link in the PR body.
- [ ] 3.2 Add the rule-level bound as action `max_iterations` on research 05, 06 and autoresearch 09, 10, 10b, keeping the rule-level field; comment on #404 that it removes the rule-level field. Acceptance: `go test ./test/contract/... -run TestReviewerRejectedRetry_PerEntityCounterScope` with the added action-bound assertion; the #404 comment link in a PR comment.
- [ ] 3.3 Contract test: every loaded action either sets `max_iterations` or belongs to a rule in `singleEntryRules` with a reason; a rule in both or neither fails. Acceptance: `task mutate:check` with a mutant that drops one `max_iterations` check reports `detection`.

## 4. Docs and verification

- [ ] 4.1 `AGENTS.md:129` names `TestResearchSpawnLoopBudgets`; `.agents/rules-index.md:30` names it and `TestResearchPlannerFanOutSchemasAndEnforcement` (D4). Acceptance: `wc -c < AGENTS.md` below 24,000; `task ateam:doctor`.
- [ ] 4.2 `task validate` green on a clean tree at the review head. Acceptance: result quoted in the `Review request` comment.
- [ ] 4.3 Archive the change (`openspec archive rule-corpus-readiness`) after `Verdict: APPROVE`, in one documents-only commit that moves test citations to `openspec/specs/runtime-composition/spec.md`.
