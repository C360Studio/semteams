# Design: end-to-end workload qualification on SemEngine (#408)

## Context

- **Pins:** `main` at `3c64f0e5` requires `github.com/c360studio/semengine v0.1.0-alpha.16` (`go.mod:34`) and no
  SemStreams. The floor is #403 at `e6cd8470` (`docs/migrations/semengine-port-baseline/README.md`, frozen by #454).
  #403 §4.3 is historical: #422 fixed #420 (`1a4c38eb`).
- **E2E broker:** Go integration tests run `nats:2.15.0-alpine@sha256:ac8f88a6…` (`internal/natstest/nats-image`),
  the line SemEngine pins; the E2E stack runs `nats:2.14.4-alpine` with no digest
  (`ui/docker-compose.agentic-e2e.yml:28`). #403 §1 names #408 as the change that aligns it.
- **Restart rig:** `startRuleRig` (`cmd/semteams/rule_rig_integration_test.go`) owns a broker, shutdown and fresh boot
  through `composeRuntime`/`runUntilShutdown`, but keeps only `graph-ingest` and `rule` (`:237-259`).
  `TestStoredRulesApplyBeforeComponentsStart` (`rule_restart_integration_test.go:44`) shows the stored-override
  pattern (a stored `loop_max_iterations` of 5 against the file's 8).
- **Readiness:** SemEngine exports `readiness` (may stay 0 under load) and `staleness_seconds` (NaN when unknown)
  (`semengine graph/readiness/gauges.go:50-66`; ADR-066). A search of `cmd/`, `internal/`, `ui/src`, `ui/e2e`,
  `ui/Taskfile.yml`, `scripts/`, `Taskfile.yml` finds no reader of either.
- **Fixtures select coverage:** `test:e2e:agentic:work-board` runs `WORK_SOURCE=fixture` (`ui/Taskfile.yml:1123-1146`,
  `ui/docker-compose.agentic-e2e.yml:497-498`); `work-board.spec.ts:417-432` checks an unmatched ref only. The
  scheduled Pulse rule ships disabled (`cron_containment_integration_test.go:249-252`).
- **E2E dependency:** #453 (draft PR #461) changes E2E teardown; the suite is qualified after it merges.

## Goals / Non-Goals

Goals: the #408 task list, evidence another machine can open, one new durability proof. Non-goals: `proposal.md`.

## Decisions

**D1. Pin the E2E broker only (recommended).** "Pin the E2E nats service to the exact internal/natstest/nats-image
reference. Start with fresh storage scoped to that E2E project and verify the running image digest in the evidence."
Fresh storage is the E2E project's own volume (`nats-agentic-data`), removed through the E2E cleanup task, never a
blanket volume prune. The running digest comes from `docker inspect` of `semteams-ui-agentic-nats`. No drift test
and no Requirement: the pin is a qualification input, and the dev stack mounts config only (`docker-compose.dev.yml:24-29`).

**D2. Composed restart on the rig (recommended).** Reuse the rig's broker, shutdown and fresh boot with the composed
E2E components enabled (loop, dispatch, model on mock-llm, tools, graph-query beside graph-ingest and rule). Boot 1:
store an override of a shipped rule that differs from its file default, complete one loop and its run. Stop. Boot 2
fresh on the same broker: "After restart, read back the first loop's persisted record and the loop and run facts.
Require the newly submitted loop's own state to equal `agentic.LoopStateComplete` (`complete`). Failed or cancelled
loops fail the test." (judge ruling No 2 on PR #462). The first loop's record is read from the configured loop bucket
(`AGENT_LOOPS`, separate from `ENTITY_STATES` in `configs/e2e-flow-bootstrap.json:486,568`), so losing it is
observable even when graph facts survive. Also assert the stored override (not the file value) is what fires and that
startup returns no stream or consumer conflict error. `complete` is the loop state (`internal/agentic/state.go:25`);
`completed` is a run phase and is not the loop assertion. Synchronize on `bootstrap_complete` and entity reads, never
sleeps. Mutation: purge the loop bucket between boots (isolated state loss) → detection. No stream/consumer inventory
is asserted.

**D3. Readiness under load: record, build nothing (recommended).** "Record the search and require a present, known
staleness_seconds sample below 30 seconds for any steady-load readiness wait. Missing or NaN fails." The README
states the rule and the search; no poller is added.

**D4. Failures by cause (recommended).** "Compare by failure cause. Treat #403 §4.3 as historical because #422 fixed
#420 (1a4c38eb). Reproduce ambiguous failures against the relevant pre-port control. Fix demonstrated SemTeams port
regressions here, hold upstream regressions, and file/link independent defects. Keep unresolved required proofs
open." The pre-port control is `053e8361` (last SemStreams-pinned `main`) on the same broker pin. A matching scenario
name never excuses a new failure, and a floor pass alone does not prove port causation.

**Task 4.1 mapping.** "After #461 merges, map each #408 capability to an observed assertion on the current main-based
qualification head. Use focused probes for gaps and hold any missing proof." Known gaps to probe: `/work` against the
live GitHub WorkSource (read-only, a public repository, `WORK_SOURCE=github`), a positive explicit `run.issue.ref`
match, and the scheduled Pulse proof (rule 10 enabled in a probe config, one scheduled run observed to terminal).

**D5. Evidence (recommended).** "Keep #403 frozen. Put the required identities, counts, diagnostics, cold-start
observations and scenario comparisons in docs/migrations/semengine-qualification/README.md once. Mark new proofs as
having no floor counterpart." No `qualification.json`.

## Risks / Trade-offs

- The E2E run waits on #461 and serializes with other Docker users; interrupted runs are relaunched and recorded.
- Gate counts differ from #403 by construction (retired and added tests); the comparison is per named gate and cause.
- The live GitHub probe depends on network and rate limits; a fetch that did not answer is re-run, not a flake.
- D3 leaves load-time readiness unproved for consumers that do not exist yet; the rule is written for them.

## Open Questions

None; each decision carries the judge-ruled option.
