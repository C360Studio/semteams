# Tasks: end-to-end workload qualification on SemEngine (#408)

## 1. Approval

- [ ] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1-D5) and the spec delta at the digest `task spec:queue` prints. Hold: OPEN-Q proposal awaits owner approval

## 2. Broker pin and restart safety (D1, D2)

- [ ] 2.1 D1: set the `nats` image in `ui/docker-compose.dev.yml` and `ui/docker-compose.agentic-e2e.yml` to the `internal/natstest/nats-image` line; add a contract test that fails on drift, naming the file and both images. Acceptance: `task test`; `task mutate:check` with a drifted compose copy reports detection.
- [ ] 2.2 D2: `TestComposedStackRestartRecoversState` in `cmd/semteams` (integration tag) on the rule rig: run a loop and a run to terminal, record entities, stored rules and stream/consumer names; stop; boot fresh on the same broker; assert read-back, `bootstrap_complete`, no collision, and a new loop completing. Acceptance: `GOFLAGS=-tags=integration go test ./cmd/semteams/ -run TestComposedStackRestartRecoversState -race`; mutation wiping the KV bucket between boots reports detection.

## 3. Go and UI parity (D4)

- [ ] 3.1 `task validate`, `task test:repeat` and `task test:integration` (`-p 1`, serialized with other Docker users) on a clean tree at the branch head; record pass/skip/fail counts per gate and compare by named gate with #403 §2, including the #289/#293/#295/#268 boundary suites. Acceptance: counts in `qualification.json`; every regression fixed with a test or filed with a hold on this task.

## 4. Playwright E2E (D1, D4)

- [ ] 4.1 After #453 (PR #461) merges, merge `origin/main`, `docker compose down -v`, then run `task ui:test:e2e`, the opt-in `autoresearch` journeys and the 7-scenario boundary matrix covering the #408 list (coordinator intake, `respond_direct`, `ask_user`/autonomous overlay; research fan-out and containment, synthesis, review retry, artifact, `/pulse` and the scheduled profile; `/work` live source, overlays, workbench, `run.issue.ref`; `approvalpause`, `chainpause`, cancellation, `ops` observer; the 5 `#280` autoresearch proofs). Hold: #453 (PR #461) must merge first. Acceptance: per-scenario result against #403 §4.2 in `qualification.json`; pre-existing failures linked to their issues.

## 5. Evidence (D3, D5)

- [ ] 5.1 `docs/migrations/semengine-qualification/README.md` and `qualification.json`: SemTeams and SemEngine SHAs, SemEngine `h1:`, NATS digest, stack image IDs, startup composition diagnostics ledger compared row by row with #403 §3.1, cold-start `/loops` window compared with §3.2, the D3 readiness rule and its grep. Acceptance: `task validate`; every row names its #403 counterpart.

## 6. Review and archive

- [ ] 6.1 Cross-agent `go-reviewer` and `svelte-reviewer` records approve the review head. Acceptance: `task merge:check -- <pr>` passes its review gate.
- [ ] 6.2 Archive (`openspec archive semengine-workload-qualification`) after `Verdict: APPROVE`, one documents-only commit moving test citations to `openspec/specs/runtime-composition/spec.md`.
