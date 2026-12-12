# Qualify the SemTeams workload end to end on SemEngine (#408)

Approved-by:

Track: design. This change adds two `runtime-composition` Requirements (composed-stack restart on the same store; one broker image) and
changes durability verification and the E2E broker pin. Its tasks change no gate file (`.agents/review-policy.json`,
`.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`) and no agent instruction file.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- The dev and E2E Docker stacks run the same content-addressed NATS image as the Go integration tests and SemEngine
  (`nats:2.15.0-alpine@sha256:ac8f88a6…`) instead of `nats:2.14.4-alpine`. Anyone with an old local stack must
  `docker compose down -v` once (D1).
- A new integration test stops the whole product and boots a fresh one on the same broker store, and fails if loop,
  run or rule state is lost or a stream or consumer collides. It runs in `task test:integration`, not in CI (D2).
- No readiness consumer is added: nothing in SemTeams waits on `readiness == 1` today, so the staleness bound is
  recorded as a rule for any future consumer, not built (D3).
- E2E failures found during qualification are fixed here only when the SemEngine port caused them; anything also
  failing on the recorded floor (#403) is filed as its own issue and named in the evidence, not fixed here (D4).
- The before/after evidence is a new record under `docs/migrations/semengine-qualification/`; the #403 floor stays
  frozen and is not edited (D5).

## Why

Milestone 2 (#404–#407, #287) has merged, so `main` runs on SemEngine `v0.1.0-alpha.16`. #408 is the gate before
Milestone 4 (mainline cutover): the full workload must be shown to pass on SemEngine against the #403 floor
(`docs/migrations/semengine-port-baseline/README.md`), mirroring `semsource#233/#234` and `semengine#557`.

## What changes

- Full local parity on `main` + this branch: `task validate`, `task test:repeat`, `task test:integration` (`-p 1`).
- `TestComposedStackRestartRecoversState` in `cmd/semteams` (integration tag).
- NATS image pin in `ui/docker-compose.agentic-e2e.yml` and `ui/docker-compose.dev.yml`.
- The full mock-LLM Playwright suite (`task ui:test:e2e`) plus the opt-in autoresearch and boundary-matrix scenarios,
  after #453 (PR #461) lands, on fresh storage.
- `docs/migrations/semengine-qualification/README.md` + `qualification.json`: SHAs, NATS digest, composition
  diagnostics ledger, and a per-row before/after comparison against #403.

## Non-goals

- Un-skipping the 5 explicit skips or the 2 parked donor specs (#403 §4.4); rewiring parked packs (ADR-058).
- Paid real-LLM smoke journeys (owner ruling recorded in #403).
- Mainline cutover work (Milestone 4) and ADR-113 bounded `StartAll`.
- A local retry or journal for failed rule actions (ADR-061; SemEngine #24).

## Impact

- `cmd/semteams/` (one new integration test), `ui/docker-compose.{dev,agentic-e2e}.yml`, `docs/migrations/`.
- Heavy Docker runs serialize with #461 on this host.

Closes #408.
