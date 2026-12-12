# Tasks: end-to-end workload qualification on SemEngine (#408)

## 1. Approval

- [x] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1-D5, task 4.1 mapping) and the spec delta at the digest `task spec:queue` prints.

## 2. Broker pin and restart safety (D1, D2)

- [x] 2.1 D1: set the `nats` service image in `ui/docker-compose.agentic-e2e.yml` to the exact `internal/natstest/nats-image` line. Acceptance: the stack boots on fresh `nats-agentic-data` storage and the running digest from `docker inspect` is recorded in the README.
- [x] 2.2 D2: `TestComposedStackRestartRecoversState` in `cmd/semteams` (integration tag) on the rule rig with the composed E2E components: after restart, read back the first loop's persisted record from the configured loop bucket and the loop and run facts; require the newly submitted loop's own state to equal `agentic.LoopStateComplete` (`complete`), failed or cancelled loops failing the test; a stored rule override distinguishable from its file default is in effect; startup has no stream or consumer conflict. Acceptance: `GOFLAGS=-tags=integration go test ./cmd/semteams/ -run TestComposedStackRestartRecoversState -race`; mutation purging the loop bucket between boots reports detection.

## 3. Go and UI parity (D4)

- [ ] 3.1 `task validate`, `task test:repeat` and `task test:integration` (`-p 1`, serialized with other Docker users) on a clean tree at the branch head, compared by named gate and failure cause with #403 §2 and its #289/#293/#295/#268 boundary suites. Acceptance: results in the README; a SemTeams port regression fixed with a test, an upstream one held on this task, an independent defect filed and linked.

## 4. Playwright E2E and capability proofs (D1, D4)

- [ ] 4.1 After #453 merges, merge `origin/main` and map each #408 capability to an observed assertion on that head: coordinator intake, `respond_direct`, `ask_user`/autonomous overlay; research fan-out (`1..4`), containment budget, synthesis, review retry, artifact, `/pulse`; the scheduled Pulse rule enabled in a probe and run to terminal; `/work` against the live GitHub WorkSource; overlays and inline workbench; a positive explicit `run.issue.ref` match; `approvalpause`, `chainpause`, cancellation, `ops` observer; the 5 `#280` autoresearch proofs. Run `task ui:test:e2e` and focused probes for gaps; reproduce ambiguous failures against `053e8361`. Acceptance: every capability names its assertion and result in the README; a missing proof keeps this task open. Judge ruling on PR #462 (issuecomment-7656324594) replaces the positive explicit `run.issue.ref` proof: "Prove a run submitted with a matching `[Work item: owner/repo#number …]` header resolves through `work_item_ref` to that run and its stage. Retain the unmatched `partial` / `unknown` assertion. Record explicit `run.issue.ref` production as unwired on both runtimes (#464), never as a pass." Proved by `ui/e2e/agentic/qualify-work-item-ref.spec.ts` (README §4.3).

## 5. Evidence (D3, D5)

- [ ] 5.1 `docs/migrations/semengine-qualification/README.md`: SemTeams and SemEngine SHAs, SemEngine `h1:`, running NATS digest, stack image IDs, gate counts, startup composition diagnostics compared with #403 §3.1, cold-start `/loops` observations compared with §3.2, scenario comparisons, the D3 readiness rule and its search; new proofs marked as having no floor counterpart. Acceptance: `task validate`; #403 files unchanged.

## 6a. Review round 1 (https://github.com/C360Studio/semteams/pull/462#issuecomment-7656871393)

- [ ] 6a.1 BLOCKING: interactive `/pulse` proof. On a fresh stack with scheduling off, `/pulse <request>` sent through dispatch reaches the coordinator as `@pulse <request>`, which routes to research and spawns its planner (`ui/e2e/agentic/qualify-interactive-pulse.spec.ts`). Acceptance: probe passes at the qualification head; the mutant mapping `pulse` to `research` in `cmd/semteams/product_commands.go` is detected.
- [ ] 6a.2 BLOCKING: one qualification head for all evidence. Re-run `task test:repeat`, `task validate` (integration included), the `task ui:test:e2e` journeys, the autoresearch pair, the boundary matrix and every `qualify-*` probe at one post-fix head. Record built stack image IDs (backend, mock-llm, sandbox, ui, caddy, nats) as #403 §1 does, and name the runtime head and the evidence-docs head separately. Acceptance: README §§1, 2 and 4 cite that head.

## 6. Review and archive

- [ ] 6.1 Cross-agent `go-reviewer` and `svelte-reviewer` records approve the review head. Acceptance: `task merge:check -- <pr>` passes its review gate.
- [ ] 6.2 Archive (`openspec archive semengine-workload-qualification`) after `Verdict: APPROVE`, one documents-only commit moving test citations to `openspec/specs/runtime-composition/spec.md`.
