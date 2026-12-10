# Boot from the effective configuration on the frozen pin

Approved-by:
Judged-by: codex (gpt-6-astra, high) sha256:feadf488d440

Track: design. This change touches the boot path (`cmd/semteams/main.go`) and adds a spec Requirement to
`runtime-composition`. It touches no gate file (`.agents/review-policy.json`, `.agents/hosts/`,
`scripts/merge-check.sh`, `.github/workflows/`) and no agent instruction file.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- After the configuration manager starts, every later boot step reads the configuration the deployment actually
  adopted (the stored copy when it wins over the file), not only streams and services. A service or component
  edited through the UI and stored is what runs on the next boot, including the tool and pause wiring that reads
  component settings.
- The built-in API server and metrics defaults are added to that adopted configuration in memory when it lacks them;
  they are not written back to the stored copy, so the stored copy keeps meaning "what the operator set".
- The log forwarder keeps starting before the configuration manager and reads its filter from the file. On a
  first boot, log lines written while the configuration manager starts reach the console but not the NATS log
  stream, because that stream is created a step later; later boots are unaffected.
- The larger NATS buffer SemEngine asks for on warm restarts is added with the engine swap, where SemEngine
  requires it. Today's engine already has readers that replay a whole bucket at boot; whether any deployment
  outgrows the current limit is not established here, and no large-store warm restart is claimed.

## Why

SemEngine documents one boot order (`docs/boot.md:21-37` at `v0.1.0-alpha.16`): start the configuration manager,
take the effective configuration, then create streams and services from it. `cmd/semteams/main.go` creates streams
from the file before the manager starts (`:128`), passes the file's services to `ConfigureFromServices` (`:216,888`)
and applies its defaults to the file copy (`:721-722`). On the frozen pin a stored service map replaces the file's
(`semstreams config/manager.go:1321-1331`), so today a stored edit is silently ignored for services. Doing the
reorder now, with calls the frozen pin already has, keeps the swap (#404) from also reordering boot.

## What changes

- `run()` order: load, validate, connect, logger, rule manager, config manager `Start`, `effective`,
  `EnsureStreams(effective)`, defaults applied to `effective`, registrations, tools and pause subscribers from
  `effective`, `ConfigureFromServices(effective.Services, deps)` with `Platform` from `effective`.
- An integration test runs the production boot wiring over a stored configuration that differs from the file and
  proves the stored services, streams, tool/pause settings and platform are what boot uses and that no default is
  persisted, with mutation checks for each stale argument.
- The design records the `max_pending` decision.

## Non-goals

- `rules.Start` before `StartAll`, the `AGENTS.md` boot-order row and ADR-029 edits (#404, ledger "Boot order" step 9).
- A `StartAll` context that ends on SIGINT/SIGTERM (ADR-113; proposed follow-up "#407b").
- Skill reconciliation and strict-decoder config keys (#404 / #407b).
- Any compose or NATS server configuration change.

## Impact

- `cmd/semteams/main.go`, one new integration test under `cmd/semteams/`, and
  `openspec/specs/runtime-composition/spec.md` at archive.
- First boot runs the same services and streams as today, except that NATS copies of log lines written while the
  configuration manager starts are lost (stdout keeps them); a later boot whose stored configuration differs from the
  file now runs the stored one.

Closes #407; addresses #412.
