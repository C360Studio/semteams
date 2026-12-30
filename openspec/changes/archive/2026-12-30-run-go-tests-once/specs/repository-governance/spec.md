# repository-governance delta

## MODIFIED Requirements

### Requirement: Repository CI runs the obvious repository checks

The repository SHALL run separate Go, UI, and governance jobs using repository commands and exact semantic tool pins.
The Go job SHALL run each Go test once, and SHALL fail when a Go file is built only while the `integration` tag is off.

#### Scenario: Go checks cover lint, test, build, and generated drift

- GIVEN the Go job runs
- WHEN it evaluates a pull request head
- THEN `task lint` runs Go fmt, vet, and revive
- AND `task test:integration` runs every unit, contract and integration test in one `-tags=integration -race -count=1`
  pass, one package at a time on macOS and at the package parallelism `taskfiles/test.yml` sets on Linux
- AND no other Go step runs the test suite
- AND `go build ./...` runs
- AND `task schema:generate` regenerates schema/OpenAPI artifacts and the job fails on drift

#### Scenario: A Go file the single pass cannot see fails

- GIVEN a Go file whose build constraint holds without the `integration` tag and not with it
- WHEN the contract tests run
- THEN they fail and name the file

#### Scenario: UI checks cover the maintained package contract

- GIVEN the UI job has run `npm ci`
- WHEN it evaluates the checked-out UI
- THEN it runs the `lint`, `check`, `test:unit`, `generate-types:check`, and `build` package scripts

#### Scenario: Governance checks use reviewed validation semantics

- GIVEN the governance job runs
- WHEN it evaluates repository policy artifacts
- THEN it runs `ateam doctor --check` with session-ID environment variables unset so multi-agent setup, hooks, MCP config, skills, and review-policy parity are verified without mutating the worktree
- AND it runs `task openspec:validate`, which runs `openspec validate --all --strict` and then `ateam state spec-check`, so a missing `openspec` fails rather than skips
- AND it runs `task test:spec` against the pull request base, or the previous `main` commit on a push (`ateam test-spec --base`)
- AND it runs `task publish:verify-test`, which proves the publication evidence gate fails closed
- AND ATeam is the version `.agents/ateam.json` pins (`ateam_version`), OpenSpec is 1.7.0, Task is 3.51.1, revive is 1.15.0, and Node is 22.20.0
- AND setup-go reads the Go version from `go.mod`
- AND official GitHub Actions use reviewed major-version tags rather than floating `latest` or a repository SHA policy

#### Scenario: Local hooks and MCP resolve the repository-pinned ATeam install

- GIVEN a primary checkout or linked `.worktrees/` checkout where `task tools:ateam` installed the ATeam version `.agents/ateam.json` pins into `<main-checkout>/.tools/bin/ateam`
- WHEN `scripts/ateam` is invoked by an agent hook or MCP server registration
- THEN it executes `<main-checkout>/.tools/bin/ateam` before any worktree-local `.tools/bin/ateam` or global `PATH` binary without forking `git`
- AND when no `.tools/bin/ateam` or `PATH` binary exists it exits 127 naming `task tools:ateam`
