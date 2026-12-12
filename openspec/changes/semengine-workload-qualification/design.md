# Design: end-to-end workload qualification on SemEngine (#408)

## Context

- **Pins:** `main` at `3c64f0e5` requires `github.com/c360studio/semengine v0.1.0-alpha.16` (`go.mod:34`) and no
  SemStreams (Requirement "SemEngine-only module graph"). The floor to grade against is #403 at `e6cd8470`
  (`docs/migrations/semengine-port-baseline/README.md`, `baseline.json`), frozen since PR #454.
- **Brokers disagree:** Go integration tests run `nats:2.15.0-alpine@sha256:ac8f88a6…` (`internal/natstest/nats-image`),
  the same line SemEngine pins (`semengine internal/harness/natsfixture/nats-image`); the Docker stacks run
  `nats:2.14.4-alpine` with no digest (`ui/docker-compose.agentic-e2e.yml:28`, `ui/docker-compose.dev.yml:25`). The
  #403 README §1 note names #408 as the change that aligns the E2E pin.
- **Restart today:** `TestStoredRulesApplyBeforeComponentsStart` (`cmd/semteams/rule_restart_integration_test.go:44`)
  already stops and re-boots the production composition (`composeRuntime` → `runUntilShutdown`) on one broker through
  the rule rig (`rule_rig_integration_test.go`), but asserts only rule reconciliation. SemEngine's model is
  `TestSmoke_StackRestartKeepsAnswers` (`semengine internal/smoke/smoke_integration_test.go:951`).
- **Readiness:** SemEngine exports `semengine_<producer>_readiness`, which "may remain 0 under continuous load", and
  `staleness_seconds`, NaN when unknown (`semengine graph/readiness/gauges.go:50-66`; ADR-066). A grep of `cmd/`,
  `internal/`, `ui/src`, `ui/e2e`, `ui/Taskfile.yml`, `scripts/`, `Taskfile.yml` finds no reader of either; E2E
  `stack:up` waits on `/health` (`ui/Taskfile.yml:105`).
- **E2E dependency:** #453 (draft PR #461) changes E2E teardown; the suite is qualified after it merges, on `main`.

## Goals / Non-Goals

Goals: the #408 task list, evidence another machine can open, one new durability proof. Non-goals: as in `proposal.md`.

## Decisions

**D1. One NATS image for every broker (recommended) vs. leave the stacks on 2.14.4.** (a) Both compose files use the
`internal/natstest/nats-image` line verbatim (tag + digest), with `max_pending` and other flags unchanged; a contract
test reads the three places and fails on drift. Cost: one `docker compose down -v` per developer. (b) Leave 2.14.4:
the E2E suite would qualify a broker neither the Go tests nor SemEngine run. **Recommend (a).**

**D2. Composed-stack restart on the same store.** (a, recommended) Extend the rule rig: boot the production
composition, drive a loop and a run to a terminal state through the mock model, record their entity triples, the
stored rule set and the JetStream stream/consumer list; `StopAll` (via `runUntilShutdown`); boot a fresh composition
on the same broker; assert the same entities read back unchanged through `graph-query`, the rule processor's
`bootstrap_complete` arrives, no boot error names an existing stream or consumer, and a new loop runs to completion.
Synchronization is on `bootstrap_complete` and entity reads, never sleeps. Mutation: drop the durable consumer name
in the restarted boot or wipe the KV bucket between boots → detection. (b) A Docker-stack restart in Playwright:
slower, no explicit synchronization point, harder to make fail on purpose. **Recommend (a).**

**D3. Readiness under load: record the bound, build nothing (recommended) vs. add a staleness wait.** (a) No consumer
exists, so the evidence README states the rule for a future one (accept only a present `staleness_seconds` sample
`< 30s`; NaN never passes) and names this grep. (b) Make `stack:up` poll `/metrics` for staleness: new code whose
only reader is the harness, and `/health` + `/teams-dispatch/loops` (after #461) already gate the suite. **Recommend
(a).**

**D4. Failures found during qualification.** (a, recommended) A failure that also occurs on the #403 floor or is
listed in #403 §4.3/§4.4 is pre-existing: file or link its issue, record it, do not fix here. A failure that the floor
passed is a port regression: fix it in this PR (with a test) when it is in SemTeams code, or file it on SemEngine with
the evidence and put a `Hold:` on task 4.x. (b) Fix everything seen: unbounded scope. **Recommend (a).**

**D5. Evidence shape.** (a, recommended) `docs/migrations/semengine-qualification/README.md` (readable) and
`qualification.json` (machine-readable: SemTeams SHA, SemEngine version + commit + `h1:`, NATS digest, image IDs,
per-gate counts, composition findings, per-scenario result), each row naming its #403 counterpart and `same | better
| regressed | pre-existing`. The #403 files get no edit (their header already says they are frozen). (b) Append to
`baseline.json` under `superseded_by`: mixes a frozen record with a live one. **Recommend (a).**

## Risks / Trade-offs

- The E2E run waits on #461 and serializes with other Docker users; wall clock is long and runs may be interrupted by
  sibling sessions (relaunch, record the interruption).
- Counts differ from #403 by construction (SemStreams-only tests retired in #454, new tests added since); the
  comparison is per named gate and per scenario, not by raw totals.
- D3 leaves load-time readiness unproved for consumers that do not exist yet; the rule is written down for them.

## Open Questions

None beyond the decisions above; each carries a recommended option.
