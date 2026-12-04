# Tasks: enable hold-my-beer mode (#435)

## 1. Approval

- [ ] 1.1 Owner approves `proposal.md` and `design.md` (D1–D5) by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. This change is approved by the owner, not a judge: it edits a gate file. Hold: OPEN-Q proposal awaits owner approval

## 2. Policy and protocol

- [ ] 2.1 Add `"hold_my_beer": true` to `.agents/review-policy.json` (no such key at `:1-52`; `internal/review/policy.go:42-45`), leaving `model_tiers` unchanged (D2). Acceptance: `scripts/ateam doctor --check` passes; in a `git archive HEAD` copy with a probe change, `scripts/ateam state spec-check` passes a `Judged-by: codex (gpt-6-sol, high) sha256:<digest>` line with the flag and fails with `judged approval without hold_my_beer` after removing it (`internal/state/openspec.go:982-995`); both outputs quoted in a PR comment.
- [ ] 2.2 In `.agents/protocol.md` § 4 add a **Hold-my-beer** bullet carrying `design.md`'s gate table (owner-only gates named: gate-file proposals, `gate-change-approved`, `class:flake`, other `status:blocked`, `CONFIRM-CLOSE`, tags and releases, `Approved-by:`), saying that the coordinator quotes the `:81-86` gate-file list in every proposal judge's Evidence and that the judge reads it as the list `judge.md:7` means by `scripts/gate-files.sh` (D1), and that the Ponytail ladder of `judge.md:9` is `.agents/skills/ponytail/SKILL.md` § 2; replace "off here; #435" at `:216` with a pointer to that bullet; add to the gate-files item (`:81-86`) that a proposal touching a listed path stays the owner's under `hold_my_beer` (#608). Drop "(off here; #435)" at `.agents/README.md:23`, naming the owner decision of 2026-12-04 on #412. Acceptance: `go test ./test/contract/... -run TestAgentSetupParity`.

## 3. Rule rows

- [ ] 3.1 Add one row at the end of `AGENTS.md` § 5 (`:157-179`): `spec:check+review` gate; rule: under `hold_my_beer` a `frontier`/`high` judge of another agent, passing `ateam review compare`, may rule proposal approval (`Judged-by:`), design and developer questions, a third `REQUEST CHANGES`, milestone scope/order and clearable `status:` labels (Ponytail ladder: `ponytail` skill); gate-file proposals, `gate-change-approved`, `class:flake`, `CONFIRM-CLOSE`, tags and releases stay the owner's; where: `protocol` § 4, `judge`, `coordinator`, `task spec:check` (488 bytes as drafted, D4). Trim at least as many bytes from non-rule prose without dropping a rule (the file is 23,979 bytes). Add the matching row at the end of `.agents/rules-index.md` § 5 (`:56-78`): enforced by `ateam state spec-check` (refuses `Judged-by:` without the flag) and the coordinator's `ateam review compare`; gaps: the gate-file list and judge strength are review only, `Judged-by:` is self-reported, merge never checks `gate-change-approved` (D1, D5). Acceptance: `wc -c AGENTS.md` under 24,000; `task ateam:doctor`.

## 4. Gates, review and archive

- [ ] 4.1 Run the gates on a clean tree at the pinned binary. Acceptance: `task ateam:doctor`, `task spec:check` and `task validate` pass, quoted in the PR's `Review request`; request a cross-agent review (agent instruction files are code, `.agents/protocol.md:179-185`).
- [ ] 4.2 After the approving review record, archive this change (`openspec archive enable-hold-my-beer`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
