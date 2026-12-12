# Boot the rule-rig integration tests on free ports instead of :8080 and :9090

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:4bb8f3435220

Track: quick. It edits one test helper, `ruleRigConfig` in `cmd/semteams/rule_rig_integration_test.go`: no gate file
(protocol § 2 *Gate files*), no Requirement (`skip_specs: true`), no exported surface, and no boot-path, durability or
production code (`cmd/semteams/main.go` is unchanged).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Pick free ports in the rig, not wait for SemEngine (recommended, #463 option 1).** Before each boot the rig asks
  the kernel for a free port (`net.Listen("tcp", "127.0.0.1:0")`, read the port, close) and passes it in the config.
  The tests stop failing when another session holds the port. A short window remains between closing the probe and
  the runtime's bind in which another process could take the same port; that is far rarer than a long-running server
  on `:8080`. The other option (#463 option 2) needs a SemEngine release with a real ephemeral `http_port`
  (`semengine@v0.1.0-alpha.16 service/service_manager.go:165-166` maps `0` to `8080`) and leaves the tests failing
  until then. The helper carries a `// shortcut:` comment naming that upgrade.
- **Also move the metrics listener off `:9090` (recommended).** The same boot adds the metrics service on fixed
  `9090` (`cmd/semteams/main.go:883-899`; SemEngine maps `port: 0` to `9090`, `service/metrics.go:77-78`), so a busy
  `:9090` fails the same tests the same way. Not doing it leaves half the defect.
- **File no SemEngine issue now (recommended).** The free-port probe makes the race rare enough that an upstream
  ask is not owed by this fix; the `// shortcut:` comment records when to make it (a recorded port-race failure).

## Why

`task validate` on PR #462 (2026-12-12, shared host) failed three rule-rig tests with `listen tcp :8080: bind: address
already in use` and passed on rerun. `ruleRigConfig` sets only `component-manager` under `services`, so the
production defaults add `service-manager` on `http_port: 8080` and `metrics` on `port: 9090`
(`cmd/semteams/main.go:244-245`). AGENTS.md §4 requires tests to bind ephemeral ports; `scripts/lint-test-ports.sh`
cannot see a bind made inside the composed runtime.

## What changes

- `ruleRigConfig` adds `service-manager` (`http_port`) and `metrics` (`port`, `path: /metrics`) entries on free
  ports, so `ensureServiceManagerConfig` and `ensureMetricsConfig` keep them. Every rule-rig user (rule rig,
  composed restart, cron containment, autoresearch seed/reply) boots through it.

## Non-goals

- Changing `cmd/semteams/main.go` defaults, other integration tests (none other calls `StartAll`), or the lint script.
- Any SemEngine change.

## Impact

- `GOFLAGS=-tags=integration go test ./cmd/semteams/` passes with `:8080` and `:9090` held by another process.

Closes #463.
