# Tasks: re-pin SemEngine to v0.1.0-beta.1 (#493)

## 1. Approval

- [ ] 1.1 Hold: OPEN-Q proposal awaits owner approval. Owner approves `proposal.md`, `design.md` (D1-D6; D3 withdrawn) and the two spec deltas at the digest `task spec:queue` prints. (A judge approved an earlier text at `sha256:99f0bc28feef`; tasks 2.1-4.3 were done under it. That text did not cover the gate file.)

## 2. Pin and code

- [x] 2.1 `go.mod`/`go.sum`: `semengine v0.1.0-beta.1`, `go 1.27.5`, tidy. `GO_VERSION` in `docker/Dockerfile:18`, `docker/sandbox.Dockerfile:7-8` and `test/e2e/mock/Dockerfile:9`. Acceptance: `task tidy:check`; the three images build.
- [x] 2.2 Pass the pack ID constant at `cmd/semteams/main.go:218` and `platform_identity_integration_test.go:34`. Correct the stored key at `rule_restart_integration_test.go:104`, and make that test require the refusal to name the undeclared predicate. Acceptance: the boot integration tests pass on the constant (D1); the restart test fails when the old key is put back.
- [x] 2.3 Replace `CreateEntity` in the three integration tests (`design.md` § Context) with `internal/agentic/graphmutation.Client.Create`. Acceptance: `go vet -tags=integration ./...` is clean and the three tests pass.
- [x] 2.4 Refuse `all` and `none` in `agenticLoopConsumerPolicy` (`internal/agentic/loop/component.go:1294`, D5). Acceptance: a table test over the loop's inputs; `task mutate:check` without the condition reports `detection`.

- [ ] 2.5 Task 3.54.0 (D6): `.github/workflows/ci.yml:38,132` (**gate file**), `.task-version`, `.devcontainer/{go-backend,full-stack-e2e}/devcontainer.json`, `README.md:83`. Not before 1.1. Acceptance: `git grep -F 3.51.1` leaves only archives, `docs/migrations/`, `docs/sponsor-packages/`, this change and the `repository-governance` spec line its delta replaces; `task doctor` passes the Task line under 3.54.0; the CI jobs `Go` and `Governance` install it and pass.

## 3. Configuration and schemas

- [x] 3.1 Both bootstrap configs: drop `tier`, move the `model_registry` notes under `product` (D2). Point `test/contract/endpoint_pricing_test.go` at the new place. Acceptance: contract tests pass; an endpoint without a dated note fails, by name.
- [x] 3.2 `task schema:generate`. Acceptance: only the two `graph-gateway` keys change; a second run changes nothing. (Two generated 403 responses change too: `notes/3.2.md`.)

## 4. Documents

- [x] 4.1 Name beta.1 and its commit in `AGENTS.md:12` (under 24,000 bytes), `.agents/contracts/{architect.md:38,go-developer.md:50}`, `openspec/{config.yaml,project.md}`, `README.md`, `docs/ROADMAP.md`, `docs/product/program-manager.md` § Release posture, and a dated re-pin note in `docs/migrations/semengine-port-ledger.md` and ADR-065 § 1. Records of alpha.16 evidence (`docs/migrations/semengine-qualification/`, the v0.4.0 release notes, code comments citing a line at alpha.16) stay as they are. Acceptance: `git grep alpha.16` leaves only such records.
- [x] 4.2 `docs/release.md`: one line saying a build on SemEngine beta.1 needs a fresh NATS, and that upgrading v0.4.0 in place is not supported (D1). Acceptance: the line is there; no move commands.
- [x] 4.3 `notes/upgrade-walk.md`: every row of `docs/upgrade-to-beta.1.md`, marked "applies" with the change or "does not apply" with the reason ("fresh NATS (owner ruling)" for rows about stored state); linked from the pull request body. Acceptance: its row count per tag equals the page's.

## 5. Verify, review, archive

- [ ] 5.1 Merge `origin/main` after PRs #508 and #509. `task validate` and `task test:integration` pass on a clean tree, under Task 3.54.0, and `Required` is green at the head. Anything found and not fixed goes through the protocol's *File* rule.
- [ ] 5.2 `go-reviewer` lane cross-agent review records `Verdict: APPROVE`.
- [ ] 5.3 In one documents-only commit: `openspec archive repin-semengine-beta1`. The owner's `gate-change-approved` for `ci.yml` follows at the live head.
