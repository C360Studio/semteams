# Design: boot from the effective configuration on the frozen pin (#407)

## Context

SemEngine (`docs/boot.md` at `v0.1.0-alpha.16`, `C360Studio/semengine@82e3f2ae`): steps 3-8 are config manager
`Start`, `effective := mgr.GetConfig().Get()`, `EnsureStreams(ctx, effective)`, registrations,
`ConfigureFromServices(effective.Services, deps)` with `deps.Platform` from `effective` (`:21-35`); "use the effective
configuration for every step from 4 on" (`:37`); `max_pending: 536870912` for warm restarts (`:61-73`); file services
run "next to the effective components. Nothing checks this for you" (`:177-178`).

`cmd/semteams/main.go` today (frozen pin `8b99efe9`):

| Step | Line | Reads |
| --- | --- | --- |
| load, `Validate` | `:97,109` | file |
| connect | `:121` → `createNATSClient` `:681-691` | file `nats.urls` (or `SEMSTREAMS_NATS_URLS`) |
| `EnsureStreams` | `:128` → `:637-651` | **file**, before the manager starts |
| logger | `:133` → `logging.go:44-98` | file `services.log-forwarder.exclude_sources` |
| config manager `Start`, `platform` | `:146` → `:666-677` | effective (platform only) |
| `ensureServiceManagerConfig`, `ensureMetricsConfig` | `:153` → `:721-722` | **file**, mutated in place |
| tools, chain/approval pause | `:190` → `:288,298,312,320,333` | **file** components |
| `ConfigureFromServices` | `:216` → `:888` | **file** services |

Frozen behaviour (`semstreams@8b99efe9`): `NewSafeConfig` keeps the caller's pointer (`config/config.go:78-85`) and
every `Mutate` swaps in a clone (`:131-143`); `Get` returns a deep clone (`:88-92`). `Start` mints or adopts the
platform ID through `Mutate` (`config/manager.go:1285-1293`), so after `Start` the file `cfg` and the effective copy
are different objects. On a later boot with equal or older file version, `syncFromKV` resets `Services` and replaces
it with the stored `services.*` keys (`config/manager.go:1315-1331`) and applies `components.*` (`:651-700`).
`planStreams` reads `cfg.Streams` and every component's ports (`config/stream_bounds.go:241-263`). So today a stored
service or component edit is ignored by `ConfigureFromServices` and `EnsureStreams`, and the in-place default edit at
`:721` reaches the manager's copy only on a first boot, when no `Mutate` has run yet.

## Goals / Non-Goals

Goals: the SemEngine step order with frozen calls only; one `effective` value read once after `Start`; a test that
fails if any step reads the file after `Start`. Non-goals: as in `proposal.md` (`rules.Start` placement, ADR-113
context, skills, strict-decoder keys are #404 / "#407b").

## Decisions

**D1. What reads `effective`.** (a, recommended) Take `effective` once right after `Start` and pass it to every later
step: `EnsureStreams`, the `ensure*Config` defaults, `setupToolsAndPreprocessor` (`extractRestrictedDecideActions`,
`extractLoopsBucket`, `extractStorageBuckets`, both pause subscribers' `portresolver.SubjectOrDefault`) and
`ConfigureFromServices`. Cost: one signature-preserving argument swap at each call site. Matches `docs/boot.md:37`, so
#404 changes no reader. (b) Only streams and services, as the issue lists. Cheaper by three call sites but leaves tools
and pause subscribers on file components while the component manager runs the stored ones; #404 would reopen it.
Adopter seam: any new boot step after `Start` takes `effective`; `cfg` is valid only for connect and logger.

**D2. Defaults.** (a, recommended) Apply `ensureServiceManagerConfig` / `ensureMetricsConfig` to the `effective` clone
before `ConfigureFromServices`; never write them to KV. Same running services as a first boot today; a stored map
that lacks them still gets them. (b) `PutComponentToKV`-style write-back so the UI shows them: changes the stored
state the operator owns and adds a boot-time write; forecloses telling operator edits from defaults.

**D3. Logger placement.** (a, recommended; issue text "keep that") Logger stays before `Start`, reading the file's
`log-forwarder.exclude_sources`. Declared cost: on a first boot the `LOGS` stream does not exist until
`EnsureStreams(effective)`, so records emitted during `Start` fail their async `PublishToStream`, whose error is
discarded (`logging.go:148-152`); stdout keeps them. A stored `exclude_sources` edit applies only to the file's value.
(b) Give `Start` a stdout-only logger and build the NATS logger from `effective` after streams: no lost records and
stored filters apply, but diverges from the issue and from `docs/boot.md`, where the logger precedes step 3.

**D4. `max_pending`.** (a, recommended) Not now; add it in #404 with the whole-bucket followers it protects
(`docs/boot.md:61-73`). The frozen pin is not promised to need it; dev and E2E stores are small
(`ui/docker-compose.dev.yml:24-27`, `ui/docker-compose.agentic-e2e.yml:27-30`). Comment on #404 so the swap carries it.
(b) Add `--max_pending 536870912` to both compose NATS commands now: harmless, but untested here and outside scope.

## Test (task 2.2)

Integration test (`//go:build integration`, `internal/natstest`): boot 1 runs the extracted post-`Start` steps over
file A. Then a stored service entry and a stored component whose port declares a bounded stream absent from A are
written to the bucket (`PutComponentToKV`, `services.*` key) at A's version. Boot 2 over the same server and file A
must (i) hand `ConfigureFromServices` a service map equal to the stored map plus the two defaults, and (ii) leave the
stored component's stream present. Oracle: the values the test itself wrote, not `GetConfig()`. Wrong behaviour it
catches: any step passing `cfg`. Mutation: `task mutate:check` with `EnsureStreams(ctx, cfg)` and with
`cfg.Services` each reports `detection`.

## Risks / Trade-offs

- A stored configuration now wins for services and streams where it was ignored; a stale stored service map would
  now run. That is the frozen `syncFromKV` contract and SemEngine's; operators bump the file version to override.
- D3(a) loses NATS copies of first-boot `Start` logs (stdout keeps them).

## Migration Plan

One PR on `main`, green on the frozen pin. #404 then swaps imports without reordering boot.

## Open Questions

- D1-D4 above, each with its recommended option; one approval at the digest `task spec:queue` prints rules them.
