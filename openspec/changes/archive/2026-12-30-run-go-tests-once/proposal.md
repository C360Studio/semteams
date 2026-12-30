# Run each Go test once per gate run

Approved-by: Coby Leuschke (2026-12-30) sha256:33b40ba9e6f7

Track: `design`, as #505 sets it: the change edits `.github/workflows/ci.yml`, a gate file, so the owner approves it, not
a judge. It modifies one Requirement in `repository-governance` and adds none. Closes #505 (PR #508).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- The gate stops running the ordinary Go tests on their own. One run covers them together with the tests that need
  Docker, on every ready pull request and every local validation. A broken ordinary test is still caught, but it is
  reported inside the longer run instead of about four minutes in. The short run without Docker stays available as a
  command.
- On Linux, which means our hosted checks, two packages are tested at the same time instead of one. Macs keep testing
  one at a time. The other options are four at a time, about a minute faster by estimate with twice the load, or staying at one.
- The two-at-a-time setting has to prove itself before review: five passes in a row on the hosted machine. If running
  packages together causes a failure, the setting goes back to one and the pull request says so. You would not be asked
  again for that step back.
- A new check fails when someone adds Go code that is left out of the single run. Today no such code exists, but after
  this change nothing else would notice it.

## Why

The Go job took 16m53s on 2026-12-30 (run 52700701682). It runs every ordinary test twice: 226s on its own, then again
inside the 707s Docker-backed step, which tests one package at a time. About 280s of that step repeats the first. Every
non-draft pull request head and every `task validate` pays for it, and the re-pin work (#493, #494) runs this gate often.

The one-at-a-time rule was written for Docker Desktop on Macs. The commit that added it (`c899f13d`, 2026-04-12) says
hosted Linux machines handle parallel packages fine and ran without it. The hosted job inherited the rule when it
started calling the shared task (`3f9b8ad0`, 2026-08-24).

## What changes

- `.github/workflows/ci.yml` and `scripts/validate.sh`: the separate unit-test step goes.
- `taskfiles/test.yml`: the integration task picks its package parallelism by operating system.
- `test/contract/`: the CI parity expectations, and the new check.
- `AGENTS.md`, `.agents/rules-index.md`, `.agents/contracts/go-developer.md`, `.agents/skills/preflight/SKILL.md` and
  `README.md`: the lines that describe these steps.

Expected Go job time is about 8 to 9 minutes. That is an estimate; the pull request will carry the measured times.

## Non-goals

- The slow tests in `internal/agentic/dispatch` (#506), a Playwright lane (#507), and the second run on `main` after a
  merge.
- Splitting the Go job, or changing which checks a merge requires.
- Runtime, pack, `configs/` or `ui/` changes.
