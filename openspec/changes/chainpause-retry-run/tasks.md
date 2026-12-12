# Tasks: operator retry continues in a linked run (#465)

## 1. Approval

- [ ] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1-D4) and the spec delta at the digest `task spec:queue` prints.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Retry anchoring (D1, D3)

- [ ] 2.1 `chainpause.DecisionHandler.retry` (`cmd/semteams/chainpause/decision_handler.go:200-262`): mint the run with `agentrun.Mint(ctx, mgr, org, platform, failedLoopID, failedLoopEntityID)` before publishing, write `agent.run.parent-entity-id` = the failed run, set `task.RunID = failedLoopID`, publish, then stamp `agent.run.handoff` on the new run; return errors as D3 says. Pass the lifecycle manager at `cmd/semteams/main.go:488`. Acceptance: unit tests in `cmd/semteams/chainpause` assert the task's `RunID`, that the handoff stamp comes only after a successful publish, and that a mint error publishes nothing. `task mutate:check` dropping `task.RunID` reports detection.
- [ ] 2.2 Rule-rig integration test in `cmd/semteams` (integration tag): a retry decision on a failed loop that has a run anchor yields a run at `executing` with the parent link. Acceptance: `GOFLAGS=-tags=integration go test ./cmd/semteams/ -run <Test> -race -p 1`.

## 3. End-to-end proof (D2, D4)

- [ ] 3.1 Extend `ui/e2e/agentic/qualify-run-failed-retry.spec.ts` (and its fixture if needed) with the D4 assertions. Acceptance: the probe passes on a fresh stack. With the 2.1 change reverted (`cp` + `shasum -a 256` restore), the probe fails at the run-completed assertion.

## 4. Follow-ups and verification

- [ ] 4.1 Probe or reason through the autoresearch lineage case (design Risks). File an issue linked from the PR unless it is shown to complete.
- [ ] 4.2 `task validate` on a clean tree at the branch head.

## 5. Review and archive

- [ ] 5.1 `go-reviewer` lane cross-agent review records `Verdict: APPROVE` at the head.
- [ ] 5.2 `openspec archive chainpause-retry-run` in one documents-only commit.
