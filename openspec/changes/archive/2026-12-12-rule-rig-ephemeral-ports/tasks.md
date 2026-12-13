# Tasks: boot the rule-rig integration tests on free ports (#463)

## 1. Approval

- [x] 1.1 Approve `proposal.md` by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. Touches no gate file, so a judge may rule it under hold-my-beer.

## 2. Change

- [x] 2.1 In `ruleRigConfig` (`cmd/semteams/rule_rig_integration_test.go`), add `service-manager` with `http_port` and `metrics` with `port` and `path: /metrics`, each from a free-port probe (`net.Listen("tcp", "127.0.0.1:0")`, closed before use), with a `// shortcut:` comment naming the probe-to-bind race and the SemEngine ephemeral-port upgrade. Acceptance: `task lint` passes.
- [x] 2.2 Show the fix with the ports held: with dual-stack listeners on `:8080` and `:9090` (an IPv6 socket with `IPV6_V6ONLY=0`: on macOS an IPv4-only `*:8080` does not conflict with Go's `[::]:8080` bind; see `notes/2.2.md`), `GOFLAGS=-tags=integration go test ./cmd/semteams/ -race -count=1 -p 1 -run 'TestReviewerRejectedRetry_PerEntityCounterScope|TestFrozenCapRoundsBeyondDefault|TestStoredRulesApplyBeforeComponentsStart|TestComposedStackRestartRecoversState'` fails with `address already in use` on `origin/main` (the `origin/main` helper via `go test -overlay`) and passes on this branch. Acceptance: both outputs quoted in the PR's `Review request`.

## 3. Gates, review and archive

- [x] 3.1 Run `task validate` and `task test:integration` on a clean tree. Acceptance: both quoted in the PR's `Review request`; request a cross-agent `go-reviewer` review (a `.go` file makes this a code PR, protocol § 4).
- [x] 3.2 After the approving review record, archive this change (`openspec archive rule-rig-ephemeral-ports`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
