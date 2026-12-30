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

Overlap: PR #508 (#505) also edits `AGENTS.md`, `README.md` and `.agents/contracts/go-developer.md`; PR #509 (#506) edits dispatch tests. Both merge first; `origin/main` is
merged in here before `ready`.

## Goals / Non-Goals

Goals: `main` builds, boots and passes its gates on beta.1, and an operator of v0.4.0 can read what to do.
Non-goals: as in `proposal.md`.

## Decisions

### D1. Rules stored by an earlier version

- **A. Refuse and document (recommended).** The engine already refuses to start and lists the old keys. `docs/release.md`
  gains an upgrade section with SemEngine's move commands for pack `semteams`. Cost: a manual step per stored rule.
  Forecloses nothing.
- **B. Move them at boot.** About 60 lines on the boot path plus tests, for one release step. A crash between copy and
  delete, or an old process still running, needs handling that the manual steps avoid by stopping everything first.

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

### D3. The configuration version

- **A. Raise it from 2.0.0 to 2.1.0 in both files (recommended).** At an equal version the stored copy wins
  (`E@b1 config/doc.go`, "Which copy wins at Start"), so an upgraded deployment would keep its old settings. The file
  then replaces stored settings but not `rules.*`. Cost: settings changed in the bucket are lost unless copied first.
- **B. Leave it.** Nothing is overwritten, but the shipped file has no effect on an existing deployment.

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

## Risks / Trade-offs

- `golang.org/x/*`, `nkeys`, `moby` and `gqlparser` move with the pin. No direct dependency is added.
- Graph-ingest retries a failed input after 5 s, then 30 s, and is not ready meanwhile; no SemTeams code reads that readiness.
- Playwright journeys and an in-place upgrade are not proved here; #494 does that before the milestone closes.
- Rollback: revert the squash commit. Rules moved to new keys must be moved back (same document).

## Migration Plan

One pull request. Fresh deployments need nothing. For v0.4.0: stop, move stored rules, copy wanted settings, start.

## Open Questions

None open. Ruled:

- **Does the `AGENTS.md` pin edit need `gate-change-approved`? No** ([judge ruling, 2026-12-30](https://github.com/C360Studio/semteams/pull/510#issuecomment-8227054139)).
  Protocol § 2 *Gate files* does not list `AGENTS.md`, and #493 cannot extend that list. The edit keeps the cross-agent
  code review (task 5.2). If a later task touches a listed path, only the owner can approve that at the live head.
