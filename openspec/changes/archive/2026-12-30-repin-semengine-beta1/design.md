# Design: re-pin SemEngine to v0.1.0-beta.1 (#493)

`E@b1` is SemEngine at `v0.1.0-beta.1` (`ff6fcb44041d69a8eab8e61c7a14fe397949b987`). "Probe" is a throwaway clone of `1f0c8733` built against `E@b1` on
2026-12-30; it is not committed.

## Context

What the probe found, against the issue's list:

- **Compile:** one error in shipped code, `rulepkg.NewConfigManager(logger)` (`cmd/semteams/main.go:218`), which now takes
  the pack ID. With `-tags=integration`: the same call in `platform_identity_integration_test.go:34`, and `CreateEntity`
  at `internal/agentic/tools/{lesson_promotion_integration_test.go:58,write_todos_integration_test.go:33}` and
  `internal/agentic/loop/todos_integration_test.go:128`. The issue's `CreateStream` hits are our own fixture
  (`internal/natstest/natstest.go:145`) and nats.go, not the removed method.
- **Configuration load:** refused for the top-level `tier` (`configs/flow-bootstrap.json:10`, `e2e-flow-bootstrap.json:10`)
  and `_comment` under `model_registry` (`:47,61,76,93,111`; e2e `:47,59`). Nothing reads `tier`.
  `test/contract/endpoint_pricing_test.go:155-180` requires a dated `_comment` on each endpoint. `_e2e_divergence`
  (e2e `:505`) sits in our own component's config and still loads. With those keys gone, `composition.Validate`
  reports no error on either file, and six warnings about optional ports and the unconnected `objectstore`.
- **Schema:** `graph-gateway` gains `max_request_bytes` and `max_response_bytes`; nothing else drifts.
- **Unit tests:** with the keys moved, only the pricing test fails, because it reads `_comment`.
- **Integration tests:** with the call sites, configs and stored key corrected, the 14 packages holding integration-tagged
  tests ran at `-p 1`, without `-race`: 13 pass, and `test/contract` fails only on that same pricing test. The rule
  processor's new wait for graph-ingest (up to 15 s) never ran out.
- **Models (SemEngine #1074), no change needed:** every capability the wired rules name (`coordinator`, `research`,
  `reviewing`, `general`) is bound in both files. The one unbound name in use is intent classification, whose timeout
  becomes its own 15 s default instead of the default endpoint's 180 s
  (`internal/agentic/dispatch/intent_classifier.go:120-121`); its endpoint lookup asks for the default itself (`:182`).
- **Vocabulary, no change needed:** `E@b1 vocabulary/MIGRATION.md` lists SemTeams as unaffected; no test panicked.
- **Services:** `service.RegisterAll` (`main.go:863`) already brings in the max-delivery observer, so nothing is refused.
- **Stored rules:** the key becomes `rules.<pack>.<id>` (`E@b1 processor/rule/MIGRATION.md`, alpha.21). The rule tools
  `create_rule`, `update_rule` and `delete_rule` write them (`internal/agentic/tools/executors/rules.go:168-238`).
  `rule_restart_integration_test.go:104` writes the old key; left alone it would pass on the old-key refusal.
- **UI:** `ui/src/lib/services/graphApi.ts` sends strings for `String` variables and reads fields by name.

- **CI (found at the first ready head, `de728b4a`):** the `Go` and `Governance` jobs fail installing Task 3.51.1
  ([run](https://github.com/C360Studio/semteams/actions/runs/52832480635)): its `grpc` does not compile on Go 1.27.5.

## Goals / Non-Goals

Goals: `main` builds, boots and passes its gates on beta.1, started on a fresh NATS.
Non-goals: as in `proposal.md`.

## Decisions

### D1. State left by an earlier version (ruled)

The owner ruled: "we are greenfield so assume fresh nats" ([2026-12-30](https://github.com/C360Studio/semteams/pull/510#issuecomment-8227224512)). There is
no migration, at boot or as documented commands; `docs/release.md` gets one line saying beta.1 needs a fresh NATS.
Declined: documented move commands, and moving the rules at boot. If someone starts beta.1 on an old store that holds
rules under the old keys, the engine still refuses to start and names them.

The pack ID is the constant `semteams`, equal to `pack_id` in both configs. Adopter seam: whoever renames `pack_id` must
rename the constant too; a mismatch fails the start and names both packs (`E@b1 processor/rule/config_manager.go:157-180`), and
every boot integration test would fail on it.

### D2. Where the configuration notes go

- **A. Under the top-level `product` key (recommended).** `product.model_registry_notes` holds one note per endpoint and
  one for `defaults`; `E@b1 config/README.md:115` reserves `product` for this and the engine never reads it. The pricing test
  reads the dated note there. `tier` is deleted. Cost: a note is no longer beside its price.
- **B. Move them to a document.** The dated-price test then parses prose. **C. Delete them.** Loses the price dates.

Adopter seam: a new endpoint needs a dated note under `product`; without one the contract test names the endpoint. A
note put back beside the endpoint stops the program at load, and the error names the key.

### D3. The configuration version (withdrawn)

Both files stay at 2.0.0. Raising it only made a new file win over a stored copy (`E@b1 config/doc.go:114`), and a fresh
NATS holds none.

### D4. The max-delivery observer

- **A. Leave it on, its default (recommended).** It logs and counts each message JetStream gave up on. Boot now also
  fails if its stream or consumer cannot be created (`E@b1 service/max_delivery_observer.go:75-81`).
- **B. `"max-delivery-observer": {"enabled": false}`.** Keeps today's silence.

### D5. Acknowledgement policy on inputs the engine does not check

`ValidateHeartbeatDeliveryPolicy` now refuses `all` and `none`. The loop's settle-only inputs (`agent.signal`,
`agent.approval_response`; `internal/agentic/loop/component.go:1081-1096`) take the port's policy and do not pass
through it; SemEngine's page says such code must refuse the values itself. Dispatch hard-codes `explicit`.

- **A. Refuse both values in `agenticLoopConsumerPolicy` (`component.go:1294`) (recommended).** One condition, one table
  test. No shipped config sets the field.
- **B. Leave it.** A configured `all` or `none` can drop an approval or cancel signal with no error.

### D6. Task version (upgrade ruled by the owner; the version is open)

The owner chose [upgrading Task](https://github.com/C360Studio/semteams/pull/510#issuecomment-8233669155) over building
3.51.1 with an older Go. 3.52.0, 3.53.1, 3.54.0 and 3.55.0 all build on Go 1.27.5.

- **A. 3.55.0 (recommended).** Homebrew's current stable, so `brew upgrade go-task` gives exactly the version
  `task doctor` requires. Its new core utilities and watcher do not reach us: macOS and Linux keep the system utilities
  by default (Task v3.55.0 `internal/execext/coreutils.go:21-23`), and no task of ours watches.
- **B. 3.54.0.** Fewer changes, but Homebrew users must swap the formula for a versioned cask.

The other behavior changes since 3.51.1 (checksum variables, `for: matrix`, remote Taskfiles, completion, the exit code
of a cancelled run) touch nothing we use. Probe: both versions print the same `--dry` commands for all 217 tasks. Under
3.55.0 `task lint`, `spec:check`, `test:spec`, `ateam:doctor` and `publish:verify-test` pass with the pin at 3.51.1.

The pin lives in `ci.yml:38,132`, `.task-version` (read by `scripts/doctor.sh:25`, which needs an exact match),
`.devcontainer/{go-backend,full-stack-e2e}/devcontainer.json`, `README.md:83` and `repository-governance` (delta); no
test names it. Records keep 3.51.1. Seam: once Homebrew moves to 3.56, `brew upgrade` overshoots the pin.

## Risks / Trade-offs

- `golang.org/x/*`, `nkeys`, `moby` and `gqlparser` move with the pin. No direct dependency is added.
- Graph-ingest retries a failed input after 5 s, then 30 s, and is not ready meanwhile; no SemTeams code reads that readiness.
- Playwright journeys are not proved here; #494 does that before the milestone closes.
- Rollback: revert the squash commit and start on a fresh NATS again.

## Migration Plan

One pull request. Start on a fresh NATS.

## Open Questions

D6's version is decided by approving. Ruled: the `AGENTS.md` pin edit needs no `gate-change-approved` ([judge](https://github.com/C360Studio/semteams/pull/510#issuecomment-8227054139)).
The `ci.yml` edit does: the owner gives it at the live head, after review.
