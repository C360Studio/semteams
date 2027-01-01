# Tasks: bound StartAll with the stop signal (#467)

No task touches a gate file. Tests follow the host rule: integration runs only once the coordinator says the host is free.

## 1. Approval

- [x] 1.1 Owner approves `proposal.md`, `design.md` (D1-D3) and the spec delta at the digest `task spec:queue` prints. (A judge approved it: [ruling 2](https://github.com/C360Studio/semteams/pull/515#issuecomment-8262351968).)

## 2. Continuing work outlives the start context (D1)

- [x] 2.1 (notes: `notes/2.1-2.3.md`) Failing tests first, per owner, through the existing seams (`loop/component.go:138`, `dispatch/component.go:161`, `model/component.go:68`, `tools/component.go:90`, `agentrun/agentrun.go:547-551`). (a) Lifetime: end the start context after `Start` returned; setup's context has ended, the handler context is live, and `Stop` ends it after `Drain`. (b) End the start context inside the last acquisition, which succeeds: `Start` returns its error, every handle is drained, and `Health` does not report running. (c) A start whose deadline passes during setup returns `context.DeadlineExceeded`. (d) A handler blocked while a later acquisition waits stays live when the start context ends, until rollback drains it. For the milestone, whose seam's context is setup only, (a) and (d) run the captured callback, as `agentrun/milestone_settlement_internal_test.go:892-948` does. Acceptance: (a), (b) and (d) fail on today's code; (c) passes today and fails when D1-A's link is put in its place.
- [x] 2.2 Apply D1-B at `loop/component.go:602-716`, `dispatch/component.go:391-438` and its consumer setup (`:527-690`), `model/component.go:263-306,315-431`, `tools/component.go:226-303,372-487` and `agentrun/agentrun.go:981-1096`. The loop's `started` (`:678-681`) moves to the commit. In tools, the observer's `recordHandlerError` takes the run context, which its comment relies on. The milestone's final check uses the rollback its second lane already uses (`:1086-1092`), before `owner.running`. Correct the comments that say the start context controls callbacks (`agentrun.go:939-941`, `milestone_service.go:42-47`, `model/component.go:409-410`, `tools/component.go:452-453`, `dispatch/component.go:534-537`). Acceptance: 2.1 passes; `task mutate:check` reports `detection` in each package for `WithoutCancel` removed and for the final check removed.
- [x] 2.3 Update the tests written to the old shape. Four assert that setup's context is the run context: `loop/loop_authority_test.go:125` and `TestLifecycleCausalStartStopRollbackRetention` in dispatch, model and tools; the last three read the handler context instead. The rest gain the second context parameter. Acceptance: the six packages' unit tests pass; `go vet -tags=integration ./internal/agentic/...` is clean; once the host is free, `TestIntegration_MilestoneSubscriberCancelledBootIsNotAGracefulSkip` passes unchanged.

## 3. The signal reaches StartAll (D2, D3)

- [x] 3.1 Failing test first in `cmd/semteams/shutdown_test.go`: a manager whose `StartAll` announces it has started and then waits for its context. End the signal context: `runUntilShutdown` returns the start error, and the shell's own calls stop the rules, then the services, on separate live contexts with deadlines. No sleeps. Acceptance: it fails on today's code.
- [x] 3.2 `cmd/semteams/main.go:1055-1105`: `runUntilShutdown` takes the signal context in place of `ctx` and `stopped`; rewrite the `:1079-1080` comment to SemEngine's contract. Update its callers (`identity_test.go:138`, `shutdown_test.go`, `rule_rig_integration_test.go:206`) and `lifecycleProbe.StopAll`, whose live-start-context check (`shutdown_test.go:29-31`) states the frozen contract. Acceptance: 3.1 passes; `go vet -tags=integration ./cmd/semteams/` is clean.
- [x] 3.3 Integration test on the real composition (`rule_rig_integration_test.go`): a registered service whose `Start` waits for its context; end the signal context; boot returns the error and every started service is stopped. Acceptance: it passes once the host is free.

## 4. Documents

- [x] 4.1 Say what is true now where "boot is not yet bounded (#467)" stands: `docs/architecture.md:508-509`, `docs/release.md:55-56`, `docs/ROADMAP.md:31`, `docs/demo-mvp-claims.md:19-20,70`, `openspec/project.md:56`, `openspec/config.yaml:24-25`, and a dated note in ADR-065 (§4 and Consequences). Each says a stop signal ends a boot and that there is no time limit. Acceptance: `git grep -n '#467' -- docs openspec ':!openspec/changes' ':!docs/migrations'`, which leaves out this change and the archives, lists only the ADR's record. Code comments may still name the issue.

## 5. Review round 1

- [x] 5.1 `persona.NewManager` takes the caller's context; the loop and the shell pass theirs. Acceptance: `TestIntegrationInterruptedStartCreatesNoPersonaBucket` fails when the bucket is opened under a detached context.
- [x] 5.2 A sweep loses each broker request of the five owners' `Start` in turn (`internal/natstest/lost_reply.go`; its reach is in the notes). Acceptance: it fails on `c9b97408` in the loop and passes in all five packages.
- [x] 5.3 The loop loads personas before it subscribes. Acceptance: `TestIntegrationQueuedTaskRunsWithStoredPersonas` fails with the old order.
- [x] 5.4 Correct task 4.1's search and the no-time-limit wording in `docs/ROADMAP.md`.

## 6. Verify, review, archive

- [x] 6.1 `task validate` passes on a clean tree at `98d41282`. Merging `main` after PR #511, and validating that head, come after this archive and are recorded on PR #515.
- [x] 6.2 `go-reviewer` lane cross-agent review records `Verdict: APPROVE` ([round 2](https://github.com/C360Studio/semteams/pull/515#issuecomment-8263921194), at `98d41282`).
- [x] 6.3 In one commit: `openspec archive bound-startall`, the spec sync, and the test citations moved to the living spec. The citations are comment lines in 15 test files, so this commit needs a review record of its own.
