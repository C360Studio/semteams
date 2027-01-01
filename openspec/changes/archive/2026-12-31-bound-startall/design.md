# Design: bound StartAll with the stop signal (#467)

`E@b1` is SemEngine at `v0.1.0-beta.1` (`ff6fcb44041d69a8eab8e61c7a14fe397949b987`), the version in `go.mod`. Local
lines are at `4d0abf22`. "Probe" is a throwaway clone of that commit with D1-B applied, run on 2026-12-31; not committed.
"Ruling 1" is the [judge's No](https://github.com/C360Studio/semteams/pull/515#issuecomment-8262219463) on an earlier D1.

## Context

**What SemEngine promises, rechecked at beta.1.** Every alpha.16 behaviour the issue cites still holds:

| Behaviour | `E@b1` |
| --- | --- |
| `StartAll`'s context bounds `StartAll` only; ending it later stops nothing | `service/service_manager.go:355-357` |
| It goes to each service's `Start` unchanged | `service/service_manager.go:384` |
| The component manager hands it to each component's `Start` and never ends it | `service/component_manager_lifecycle.go:22-23,113` |
| A `Start` that returns nil after the context ended counts as failed | `service/component_manager_lifecycle.go:119-121` |
| A component runs its continuing work under its own context, which `Stop` ends | `component/lifecycle.go:47-53`; ADR-113 |
| Each failed `Start` rolls back on one fresh five-second context, shared by its steps | `pkg/lifecyclecleanup/lifecyclecleanup.go:29-55`; `internal/lifecycleguard/guard.go:70-89` |
| A consumer takes separate setup and handler contexts; a request subscription uses its context for setup only | `natsclient/stream.go:720-744`; `natsclient/request.go:226-236` |
| After a failed `StartAll`, call `StopAll`: it reruns a failed rollback | `docs/boot.md:268-271` |

SemEngine's own components comply: each builds its run context from `context.WithoutCancel(ctx)` (for example
`processor/rule/processor.go:424`, `processor/graph-ingest/component.go:425`, `storage/objectstore/component.go:358`,
`service/base.go:200`). The gateway and metrics server hold no start context.

**What SemTeams does.**

- `run()` makes a context only its own deferred cancel ends (`cmd/semteams/main.go:136-137`) and `StartAll` gets it
  (`:1091`). The signal is read only after `StartAll` returns (`:1096`). Before `signal.NotifyContext` (`:1063`), Go's
  default handling ends the process, so the earlier boot steps are already interruptible.
- **Five** owners derive continuing work from the start context, all by `context.WithCancel(ctx)`:
  `internal/agentic/loop/component.go:602`, `dispatch/component.go:391`, `model/component.go:263`,
  `tools/component.go:226`, and `agentrun/agentrun.go:981`, started by the milestone service
  (`milestone/milestone_service.go:111`). The issue's comment names the first four.
- Their consumers parent each handler on that context (`model/component.go:412`, `tools/component.go:455`,
  `dispatch/component.go:538`, `loop/component.go:643`), and `E@b1 natsclient/stream.go:731-733` says its end reaches
  every later handler. So today's code under a signal context would cut in-flight work before `Stop` drains it, on
  every shutdown.
- **What a cut costs:** a cancelled model call publishes an error response on a context without the cancellation
  (`model/component.go:825`), then acknowledges the request, so it is not tried again.
- `trajectory-gateway` starts no work. The chain-pause and approval-pause subscribers use `run()`'s context, not
  `StartAll`'s, and are unaffected.
- The loop already takes a setup and a handler context (`loop/component.go:989,1254-1258`) and passes the same one twice
  (`:643`). It sets `started` (`:678-681`) before its last setup steps (`:709-715`), and rollback does not clear it.
  Nothing after `:681` can fail today; D1's final check can.

**Probe:** `go vet` passes with and without `-tags=integration`; the unit tests of all six packages pass once four
assertions change (task 2.3). Five shipped files change (+67/-47), and 17 test files.

## Goals / Non-Goals

Goals: a stop signal ends a boot in progress and stops what started; a completed start does not depend on its start
context. Non-goals: as in `proposal.md`.

## Decisions

### D1. Where continuing work gets its context

- **A: one run context, linked to `ctx` by `context.AfterFunc` until the start commits.** About five lines per owner and
  no signature changes. Rejected by ruling 1, and rechecked: the link cancels without the caller's cause, so a start
  that hits its deadline reports `context.Canceled`. The probe shows it, and
  `agentrun/agentrun_integration_test.go:298-319` requires `DeadlineExceeded`. It also cancels a delivery already being
  handled while a later acquisition is still waiting, before rollback drains it.
- **B (recommended; ruling 1): setup under `ctx`, continuing work under the owner's own context.**
  - `runCtx` is `WithCancel(WithoutCancel(ctx))`. Handlers, lane observers, the loop's sweeper and dispatch's activity
    view get `runCtx`. Bucket, stream, subscription, persona and model-endpoint setup gets `ctx`.
  - The model, tools and dispatch consumer setup takes both contexts, as the loop's does. The milestone's two
    acquisitions take `ctx`; `consumeLane` and its observers take `runCtx`. The `AfterFunc` in
    `agentrun/milestone_settlement.go:275` stays: it ties a callback to `runCtx` (#457).
  - After the last setup step and before publishing `started` or `running`, `ctx.Err()` fails the start. The existing
    rollback runs, and keeps any handle it could not release. The loop's `started` moves down to that point.
  - Only rollback or `Stop` ends `runCtx`, after asking the consumers to drain. Cost: the wider diff above.
- **C: change `main.go` only.** Link the signal to `StartAll`'s context and unlink it when `StartAll` returns. The
  smallest diff, and it holds after a completed start. But a signal mid-boot cancels work in components already started
  before any drain, the five owners keep breaking ADR-113, and it misses what the issue's comment asks.

Adopter seam: someone adding a component to `internal/agentic/` must not derive continuing work from `Start`'s context.
If they do, it dies at the stop signal, before `Stop` drains it. The new Requirement says so; no check enforces it.

### D2. What bounds `StartAll`

- **A (recommended): the stop signal only.** `runUntilShutdown` takes the signal context in place of `ctx` plus
  `stopped`, passes it to `StartAll`, then waits on it. `shutdown` keeps its fresh bounded contexts (`main.go:1111-1126`).
- **B: signal plus a deadline** (a flag, about two minutes by default). It ends an unattended hang, but needs a value
  nobody has measured, and a wrong one fails a slow, healthy boot. It must also be a timer that cancels, not a context
  deadline: nats.go applies its five-second default to a JetStream call only when the context has none
  (`nats.go@v1.56.0 jetstream/jetstream.go:1277-1282`), so a deadline would let one dead call use the whole budget.
  Nothing in A forecloses adding it.

Adopter seam: an operator who does nothing gets today's boot, plus a stop that works. An unattended hang is visible on
`/readyz`, whose startup routes are served before any service starts (`E@b1 service/service_manager.go:374`).

### D3. Exit status of an interrupted boot

- **A (recommended): the error.** `StartAll`'s error is returned as now (`main.go:1091-1092`), so the process exits 1
  (`main.go:73-76`). No new code, and a real failure that coincides with the signal is never hidden.
- **B: exit 0 when the signal caused it.** It needs a rule for telling "cancelled" apart from a joined real failure,
  which can hide one. A supervisor that restarts on failure does not restart what it was itself told to stop.

## Risks / Trade-offs

- **Shorter grace mid-boot.** Each failed-start rollback has a fresh five-second budget shared by its cleanup steps, not
  `--shutdown-timeout`. Individual deliveries have no guaranteed five-second grace. Any failed `StartAll` does this today.
- **Two stops after an interrupted boot.** SemEngine can stop services during rollback, before `StartAll` returns
  (`E@b1 service/service_manager.go:357-389,706-728`, `service/component_manager_lifecycle.go:155-192`). The shell then
  calls `rules.Stop` followed by `StopAll`, on separate fresh bounded contexts, as for any failed `StartAll` today.
- **A start that ignores its context still holds the boot.** One known case: a write the NATS server is not reading
  lasts until nats.go's write timeout, one minute by default (`E@b1 natsclient/stream.go:434-436`,
  measured there on nats.go v1.55.0).
- **A second signal is still ignored** until shutdown ends, as today.

## Migration Plan

None: no stored state, setting or wire shape changes. Rollback is reverting the commit. Merges after PR #511, which
changes one file under `docs/migrations/`; no file overlaps.

## Open Questions

None beyond D1-D3. Approval accepts D1-B, D2-A and D3-A.
