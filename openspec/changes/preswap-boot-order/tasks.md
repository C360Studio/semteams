# Tasks: pre-swap boot order from the effective configuration (#407)

## 1. Approval

- [ ] 1.1 Owner (or a judge under hold-my-beer; no gate file is touched) approves `proposal.md`, `design.md` (D1-D4) and the spec delta at the digest `task spec:queue` prints. Hold: OPEN-Q proposal awaits owner approval

## 2. Boot order (D1, D2, D3)

- [ ] 2.1 Reorder `run()` (`cmd/semteams/main.go:116-216`): connect, logger, rule manager, config manager `Start`, `effective := configManager.GetConfig().Get()`, `EnsureStreams(ctx, effective)`, `ensureServiceManagerConfig(effective)` / `ensureMetricsConfig(effective)` (moved out of `setupRegistriesAndManager`, `:721-722`), `setupToolsAndPreprocessor(..., effective, ...)`, `configureAndCreateServices(effective, ...)`; `platform` from `effective`. Keep `config.WithKeyFamily` before `Start` (`:666`). Comment each step with the configuration it reads. Acceptance: `grep -n 'cfg' cmd/semteams/main.go` shows `cfg` only in load, validate, connect, logger and `NewConfigManager`; `task lint`.
- [ ] 2.2 Integration test per `design.md` § Test, citing the new `runtime-composition` Requirement. Acceptance: `GOFLAGS=-tags=integration go test ./cmd/semteams/ -run <TestName> -race`; `task mutate:check` with `cfg` passed to `EnsureStreams`, `configureAndCreateServices` and `setupToolsAndPreprocessor` each reports `detection`.

## 3. Records and verification

- [ ] 3.1 Comment on #404 that it adds `max_pending: 536870912` to the dev and E2E NATS servers (D4). Acceptance: the comment link in a PR comment.
- [ ] 3.2 `task validate` green on a clean tree at the review head. Acceptance: result quoted in the `Review request` comment.
- [ ] 3.3 Archive the change (`openspec archive preswap-boot-order`) after `Verdict: APPROVE`, in one documents-only commit that moves the test citation to `openspec/specs/runtime-composition/spec.md`.
