# Qualify the SemTeams workload end to end on SemEngine (#408)

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:dce7310236b9

Track: design. This change adds a `runtime-composition` Requirement (composed-stack restart on the same store),
changes durability verification and the E2E broker pin. Its tasks change no gate file (`.agents/review-policy.json`,
`.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`) and no agent instruction file. Revised to the judge
rulings on PR #462 (No 1 and No 2 of 3).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Only the E2E stack's NATS service moves from `nats:2.14.4-alpine` to the exact `internal/natstest/nats-image` line
  (`nats:2.15.0-alpine@sha256:ac8f88a6…`), the image the Go tests and SemEngine run. Qualification starts it on fresh
  storage for the E2E project only and records the running digest. The dev stack is unchanged (D1).
- A new integration test stops the composed product and boots a fresh one on the same broker store. It fails unless
  the first loop's stored record and its loop and run facts read back, a stored rule that differs from its file default is the one in effect, startup
  reports no stream or consumer conflict, and a new loop's own state ends `complete`; failed or cancelled fails (D2).
- No readiness poller is added: nothing in SemTeams reads the readiness gauges today. Any future steady-load
  readiness wait must accept only a present, known `staleness_seconds` sample below 30 s; missing or NaN fails (D3).
- E2E results are compared by failure cause, not scenario name. A port regression in SemTeams is fixed here; an
  upstream one is held on SemEngine; an independent defect is filed and linked; a required proof still missing keeps
  its task open (D4).
- Each #408 capability is mapped to an observed assertion, including a live GitHub WorkSource run, a positive
  `run.issue.ref` match and the scheduled Pulse rule enabled for the probe (task 4.1).
- The evidence is one README under `docs/migrations/semengine-qualification/`; #403 stays frozen and new proofs are
  marked as having no floor counterpart (D5).

## Why

Milestone 2 (#404–#407, #287) has merged, so `main` runs on SemEngine `v0.1.0-alpha.16`. #408 is the gate before
Milestone 4 (mainline cutover): the workload must be shown to pass on SemEngine against the #403 floor
(`docs/migrations/semengine-port-baseline/README.md`), mirroring `semsource#233/#234` and `semengine#557`.

## What changes

- Full local parity at the branch head: `task validate`, `task test:repeat`, `task test:integration` (`-p 1`).
- `TestComposedStackRestartRecoversState` in `cmd/semteams` (integration tag).
- The `nats` image in `ui/docker-compose.agentic-e2e.yml`.
- The Playwright suite plus focused probes for gaps, after #453 (PR #461) lands.
- `docs/migrations/semengine-qualification/README.md`.

## Non-goals

- The dev stack's broker; a drift test across compose files.
- Un-skipping the 5 explicit skips or the 2 parked donor specs (#403 §4.4); rewiring parked packs (ADR-058).
- Paid real-LLM smoke journeys; Milestone 4 cutover; a local retry for failed rule actions (ADR-061, SemEngine #24).

Closes #408.
