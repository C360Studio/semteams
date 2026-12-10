# Swap to SemEngine v0.1.0-alpha.16 and absorb the agent runtime

Approved-by: Coby Leuschke (2026-12-10) sha256:83c2ab024733

Track: design. This change swaps `go.mod`, touches the boot path (`cmd/semteams/main.go`), absorbs the agent runtime
under `internal/`, adds Requirements to `runtime-composition` and modifies `framework-adoption`. Its tasks change no gate file
(`.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`; the workflows read the
Go version from `go.mod`). It edits the agent instruction files `AGENTS.md` and `.agents/rules-index.md` (boot row).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Stored rule edits are applied before any component starts, and stopped first at shutdown, instead of by a service
  that runs after the components start. After a restart a rule you disabled or changed in the UI can no longer fire
  its old action first. The health listing no longer shows a separate `rule-config` service; a bad stored rule still
  fails the boot.
- When an agent component loses ownership of its delivery work it reports itself `degraded`, with the reason as the
  error text, instead of a free-form status word the new engine refuses. No SemTeams screen or test reads the old
  words.
- A `publish_agent` action that fails once is not retried: the run waits until its entity is written again. This is
  the known gap the owner waived (SemEngine #24); the pull request records it and SemTeams builds no retry of its own.
- The copied agent-runtime code (20 of the 21 donor units) lands first as exact copies of the frozen files, then as
  separate adaptation commits, so the reviewer reads only what changed from the frozen source. The trajectory route
  #406 already shipped is kept and only adapted, not recopied.
- The adoption spec names SemEngine as the pinned engine and keeps frozen SemStreams as history and the source of the
  copied code; the copied tests count as inherited coverage of that code (judge ruling on PR #454, Q1 and Q3).
- A lesson's lifecycle status is written under the source that created the lesson, so promoting, retiring or
  superseding it replaces the old status instead of leaving two (judge ruling on PR #454, Q4).
- The migration evidence that measured SemStreams imports becomes a frozen record; one guard test now fails if code imports
  SemStreams or `go.mod` requires it again, and the provenance check keeps verifying the copied files against the frozen source.

## Why

Adding SemEngine beside SemStreams does not compile (`docs/migrations/semengine-port-ledger.md`, "Slicing"), so the
swap is one PR that must leave `main` green (owner ruling 2026-12-04 on #412; pin moved to alpha.16 on #446). The
pre-swap work (#405, #406, #407) has merged.

## What changes

- `go.mod`/`go.sum` on `semengine@v0.1.0-alpha.16` (`fc5b464e`) and its toolchain; `semstreams` removed.
- 137 importing files rewired; 20 donor units absorbed under `internal/` with provenance (the 21st, the graph
  gateway, is #406's shipped trajectory route, kept and adapted); `publish_agent` as a SemEngine rule action
  handler; `pkg/lifecyclecleanup` in the absorbed components.
- Boot: `rules.Start` after `ConfigureRulePackMutations`, before `StartAll`; `rules.Stop` before `StopAll`.
- Bootstrap configs and examples for SemEngine's strict decoders, carried edits from #405, #406 and #407.
- `AGENTS.md`, `.agents/rules-index.md`, ADR-029 and `openspec/config.yaml` state the SemEngine pin and boot row.

## Non-goals

- ADR-113 bounded `StartAll` context; adopter-skill re-pin (follow-up named in #407).
- A local retry or journal for failed rule actions (ADR-061; waits for SemEngine #24).
- Dev-pack activation, `semvocab` convergence (#427), and #287's proof of the rollback contract.

## Impact

- Every Go package; `configs/`, `ui/docker-compose.{dev,agentic-e2e}.yml`, `schemas/`, `specs/openapi.v3.yaml`.
- Fresh storage is required (`docker compose down -v`); no stored-state conversion is offered.

Closes #404; addresses #412.
