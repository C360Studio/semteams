# Design: run each Go test once per gate run (#505)

Lines are at `1f0c8733`.

## Context

- `.github/workflows/ci.yml:45-46` runs `task test:race`; `:51-52` runs `task test:integration`. `scripts/validate.sh:89,91`
  runs the same two.
- `taskfiles/test.yml:17` is `go test -race -count=1 ./...`; `:47` is
  `go test -race -count=1 -tags=integration -p 1 ./...`.
- **The tagged run covers the untagged one.** `go test -list '.*' ./...` gives 2,663 package/test pairs without the tag
  and 2,877 with it; none appears only without it. 83 files are constrained `integration`; no constraint names
  `!integration`. The other constraints (`live_llm`, `parked_packs`, `ignore`, `unix`, `!unix`) select the same files in
  both runs.
- **The tag changes four packages' setup.** `TestMain` in `internal/agentic/tools/tools_integration_test.go:35`,
  `dispatch/lifecycle_integration_test.go:21`, `model/model_integration_test.go:39` and `loop/loop_integration_test.go:120`
  starts a shared broker before any test. A broker that fails to start exits non-zero or panics, so the package fails; it
  does not skip its tests. These tests already run this way in the second pass today.
- **`-p 1` reached Linux by inheritance.** `c899f13d` added it for macOS Docker Desktop and says CI's own command stays
  without it, because Ubuntu runners handle parallel packages. CI ran `go test -tags=integration -v -race ./...` until
  `3f9b8ad0` pointed it at the task. The test set has changed since, so that history is not proof for today's tests.
- **Isolation between packages:** each test process starts its own broker container (`internal/natstest/natstest.go`),
  and the sweep removes only containers older than 30 minutes (`internal/natstest/sweep.go:23`). The rule rig in
  `cmd/semteams` retries a boot that lost its port (`cfe65cc4`, #463).

Measured step times, and the makespan when the measured per-package times are scheduled in order over `-p` slots:

| Run | Unit | Integration | Package sum | `-p 2` | `-p 4` |
| --- | --- | --- | --- | --- | --- |
| 52700701682 | 226s | 707s | 657s | 333s | 272s |
| 52698413085 | 211s | 664s | 626s | 316s | 268s |
| 52691351197 | 210s | 643s | 605s | 315s | 267s |

The makespans leave out compile time and any slowdown from sharing the CPUs. `internal/agentic/dispatch` alone takes
about 255s, which bounds every option until #506 lands.

## Goals / Non-Goals

Goals: each Go test runs once per gate run, none is dropped, and the Linux setting is decided on evidence.
Non-goals: #506, #507, splitting the Go job, the `main` ruleset.

## Decisions

### D1. Which run survives

| Option | Cost | Blast radius | Forecloses |
| --- | --- | --- | --- |
| **A. Drop the `task test:race` step; keep the tagged run (recommended)** | No separate early unit result | One step in `ci.yml`, one line in `validate.sh`, the parity tests | Nothing: `task test:race` stays as a command |
| B. Keep both; limit the tagged run to tagged tests | A list or name filter to maintain; Go has no "only tagged files" flag | `taskfiles/test.yml` plus a filter script | A test missed by the filter runs nowhere |

The untagged build still compiles: `task lint` runs `go vet ./...` (`taskfiles/lint.yml:7`), which covers untagged test
files, and `go build ./...` stays.

Adopter seam: someone adding a test does nothing; it runs once with or without the tag. A Go-only gate run needs Docker,
which `validate.sh` already requires.

### D2. Package parallelism on Linux

| Option | Cost | Blast radius | Forecloses |
| --- | --- | --- | --- |
| A. Keep `-p 1` | About 13 to 14 minutes for the job | None | Nothing |
| **B. `-p 2` on Linux, `-p 1` elsewhere (recommended)** | At most two brokers' worth of load on the runner | One expression in `taskfiles/test.yml` | Nothing |
| C. `-p 4` on Linux | About a minute less than B by the table; twice the load, so more risk for tests with deadlines | As B | Nothing |
| D. Split into two CI jobs | Repeats setup and compile; `validate.sh` no longer mirrors one lane | `ci.yml` jobs, `Required` needs, parity test | A single Go lane |

B is `-p {{if eq OS "linux"}}2{{else}}1{{end}}`. The switch lives in the task, so CI and `validate.sh` keep calling one
command. B gets most of C's gain at half the load, and one flake in a required job blocks every merge.

Evidence before review: five consecutive green Go jobs at the head sent to review, with the times in the pull request.
A failure caused by packages running together sets Linux back to `-p 1`, recorded in `notes/3.3.md` with the failing log;
the spec leaves the Linux number to `taskfiles/test.yml`, so the approved digest holds and D1 stands alone. A failure
with another cause follows the known-flake rule in `.agents/protocol.md` § 4.

Adopter seam: a developer on Linux gets `-p 2` without asking; on macOS nothing changes. #506 may justify a higher value
later, by the same evidence.

### D3. Guard against a test the single run cannot see

| Option | Cost | Blast radius | Forecloses |
| --- | --- | --- | --- |
| **A. A contract test over Go build constraints (recommended)** | One small test with a sensitivity case | `test/contract/` | Go code built only when `integration` is off |
| B. Review only | None | None | Nothing, but a `!integration` test would run in no gate |

The test parses each Go file's `//go:build` line with `go/build/constraint` and fails when a file is selected without
`integration` and not with it. The parity test already fails when a second full run returns: it pins the Go steps of
`ci.yml` (`test/contract/validate_task_contract_test.go:38-47`) and the commands `validate.sh` runs (`:439-465`).

Adopter seam: the failure names the file and says to drop the constraint. Someone who never reads this gets that message.

## Risks / Trade-offs

- A unit failure shows later. `go test` prints each package as it finishes, and `task test:race` stays for quick checks.
- Each test gets one chance per run to expose an intermittent failure instead of two. `task test:repeat` is the tool for
  that; the duplicate pass was never meant as one.
- `-p` also limits compile parallelism, so the first compile moves into this step. The measured times will include it.

## Migration Plan

One pull request. Undoing it is a revert. #493 also edits `AGENTS.md` and #506 may edit `taskfiles/test.yml`; the
coordinator orders the merges. `AGENTS.md` is 23,998 bytes with a limit under 24,000, so its row is reworded without
growing.

## Open Questions

None. D1 to D3 each carry a recommended option.
