# Retry the `go install` tool steps in required CI jobs so one dropped proxy fetch does not turn `Required` red

Approved-by:

Track: design. It edits `.github/workflows/ci.yml` and `.github/workflows/merge-check.yml`, gate files (protocol § 2
*Gate files*), so you approve it, not a judge. It changes no Requirement (`skip_specs: true`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- When a tool download in a required CI job fails, CI tries the same download again, up to three times in all with a
  short pause between tries, instead of switching to another download source or relying on a cache.
- A failed try leaves a warning on the CI run summary, so retries stay visible; only the third failure fails the job.
- The retry covers the Go tool installs in the Go, Governance and Merge check jobs. The npm installs keep npm's own
  built-in retries, and the local `task tools:ateam` install is left alone.
- The repository's own CI tests are tightened so that a Go tool install added later without the retry fails them.
- No flaky-test issue is filed for the 2026-12-04 failure: it is a network fetch that did not answer.

## Why

On PR #438 the Governance job failed in `Install pinned governance tools` before any check ran (run 47403177248,
attempt 1, head `44cc3541`): `github.com/sajari/fuzzy@v1.0.0: read "https://proxy.golang.org/...v1.0.0.zip": stream
error: stream ID 101; INTERNAL_ERROR`. `Required` went red; Go and UI passed. That attempt had a cold Go cache
(`Cache is not found`), so the download had nothing to fall back on. `go install` does not retry a failed fetch, and
none of the four install steps wraps it (`ci.yml:36-40`, `:130-136`, `merge-check.yml:54-57`, `:101-104`).

## What changes

- Each of those four steps defines a one-line `retry` shell function and runs every `go install` through it.
- `test/contract/validate_task_contract_test.go` (`isToolInstallStep`) and `test/contract/workflow_gate_test.go`
  (the exact Merge check install line) accept the retried form and reject a bare `go install`.

## Non-goals

- The `GOTOOLCHAIN=auto` toolchain switch (#431, draft PR #443) and any `go.mod`, Go version or pin change.
- `npm ci`, `npm install --global`, `Taskfile.yml` installs, `publish.yml`, and module or binary caching (design D1).

## Impact

- A transient proxy failure costs up to 45 seconds of pauses instead of a red `Required` and a manual rerun.
- A persistent failure (a pin that does not exist) still fails, after three tries.

Closes #440.
