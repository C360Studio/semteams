# Tasks: re-pin SemEngine to v0.1.0-beta.1 (#493)

## 1. Approval

- [ ] 1.1 Owner approves `proposal.md`, `design.md` (D1-D5, Open Questions) and the `framework-adoption` delta at the digest `task spec:queue` prints. Hold: OPEN-Q proposal awaits owner approval

## 2. Pin and code

- [ ] 2.1 `go.mod`/`go.sum`: `semengine v0.1.0-beta.1`, `go 1.27.5`, tidy. `GO_VERSION` in `docker/Dockerfile:18`, `docker/sandbox.Dockerfile:7-8` and `test/e2e/mock/Dockerfile:9`. Acceptance: `task tidy:check`; the three images build.
- [ ] 2.2 Pass the pack ID constant at `cmd/semteams/main.go:218` and `platform_identity_integration_test.go:34`. Correct the stored key at `rule_restart_integration_test.go:104`, and make that test require the refusal to name the undeclared predicate. Acceptance: the boot integration tests pass on the constant (D1); the restart test fails when the old key is put back.
- [ ] 2.3 Replace `CreateEntity` in the three integration tests (`design.md` § Context) with `internal/agentic/graphmutation.Client.Create`. Acceptance: `go vet -tags=integration ./...` is clean and the three tests pass.
- [ ] 2.4 Refuse `all` and `none` in `agenticLoopConsumerPolicy` (`internal/agentic/loop/component.go:1294`, D5). Acceptance: a table test over the loop's inputs; `task mutate:check` without the condition reports `detection`.

## 3. Configuration and schemas

- [ ] 3.1 Both bootstrap configs: drop `tier`, move the `model_registry` notes under `product`, version 2.1.0 (D2, D3). Point `test/contract/endpoint_pricing_test.go` at the new place. Acceptance: contract tests pass; an endpoint without a dated note fails, by name.
- [ ] 3.2 `task schema:generate`. Acceptance: only the two `graph-gateway` keys change; a second run changes nothing.

## 4. Documents

- [ ] 4.1 Name beta.1 and its commit in `AGENTS.md:12` (under 24,000 bytes), `.agents/contracts/{architect.md:38,go-developer.md:50}`, `openspec/{config.yaml,project.md}`, `README.md`, `docs/ROADMAP.md`, `docs/product/program-manager.md` § Release posture, and a dated re-pin note in `docs/migrations/semengine-port-ledger.md` and ADR-065 § 1. Records of alpha.16 evidence (`docs/migrations/semengine-qualification/`, the v0.4.0 release notes, code comments citing a line at alpha.16) stay as they are. Acceptance: `git grep alpha.16` leaves only such records.
- [ ] 4.2 `docs/release.md`: an upgrade section from v0.4.0 (stop, move stored rules, copy wanted settings, start; how to go back). Acceptance: the move commands are run once against a scratch NATS holding a rule under the old key, and the boot then accepts it.
- [ ] 4.3 `notes/upgrade-walk.md`: every row of `docs/upgrade-to-beta.1.md`, marked "applies" with the change or "does not apply" with the reason; linked from the pull request body. Acceptance: its row count per tag equals the page's.

## 5. Verify, review, archive

- [ ] 5.1 Merge `origin/main` after PRs #508 and #509. `task validate` and `task test:integration` pass on a clean tree. Anything found and not fixed goes through the protocol's *File* rule.
- [ ] 5.2 `go-reviewer` lane cross-agent review records `Verdict: APPROVE`.
- [ ] 5.3 `openspec archive repin-semengine-beta1` in one documents-only commit.
