# Design: retry the `go install` tool steps in required CI jobs (#440)

## Context

Drafted by claude (`claude-opus-5-5`, effort `low`) on `main` at `495e5442`; every line opened in this session.

- **The failure.** PR #438, run 47403177248 attempt 1, job Governance (id 145286753079): `Cache is not found` at the
  `actions/setup-go` step, then `go install github.com/go-task/task/v3/cmd/task@v3.51.1` failed on
  `github.com/sajari/fuzzy@v1.0.0: read "https://proxy.golang.org/...": stream error: stream ID 101; INTERNAL_ERROR`
  (log lines 203 and 441). Attempt 2 of the same run restored the cache (`Cache hit for: setup-go-Linux-x64-...`) and
  passed. So the cache does not help a cold first run, which is when the download happens.
- **The four install steps.** `ci.yml:36-40` (Go: task, revive, ateam with `GOTOOLCHAIN=auto` inline),
  `ci.yml:130-136` (Governance: task, ateam, then `npm install --global @fission-ai/openspec@1.7.0`; `GOTOOLCHAIN: auto`
  in the step env), `merge-check.yml:54-57` and `:101-104` (`GOBIN="$RUNNER_TEMP" go install .../ateam@v0.4.14`,
  `cache: false` at `:52`, `:99`). None retries. `go install` itself does not retry a failed module fetch, and
  `GOPROXY`'s default `https://proxy.golang.org,direct` falls through to `direct` only on 404/410 (Go Modules
  Reference, `go.dev/ref/mod#environment-variables`, not probed here).
- **Contract tests that read these lines.** `test/contract/validate_task_contract_test.go:62-77` (`isToolInstallStep`)
  skips a step only when every line starts with `go install `, `GOTOOLCHAIN=auto go install ` or `npm install `; any
  other step counts as a validation step that must mirror `scripts/validate.sh` (`:97`, `:104-106`). A wrapper line
  would therefore fail `TestValidateTaskMirrorsRepositoryCI` (`:132`) today. `test/contract/workflow_gate_test.go:159`
  requires a Merge check step whose `run` equals `GOBIN="$RUNNER_TEMP" go install .../ateam@<pin>` exactly
  (`TestMergeCheckWorkflow`, `:366`, pin from `.agents/ateam.json`).
- **Merge check reads its workflow from the pull request** but checks out the base commit
  (`openspec/specs/repository-governance/spec.md:176-182`), so a helper script added by this change would be missing
  from this pull request's own Merge check run; a step-local shell function is not.
- **npm.** `npm config get fetch-retries` prints `2` on this host (npm's default), so the npm installs already retry.
- **#431 overlap.** Draft PR #443 (`claude/go-toolchain-1264`) changes only `openspec/changes/bump-go-directive-1264/*`
  so far and plans `go.mod`, `README.md` and `Taskfile.yml`; no file is shared. It removes the `GOTOOLCHAIN=auto`
  toolchain download, a different fetch; this change leaves `GOTOOLCHAIN` alone.

## Goals / Non-Goals

Goal: a single transient proxy failure during a required job's Go tool install no longer fails the job. Non-goals: as
`proposal.md`.

## Decisions

### D1. How to survive the failed fetch: recommended A

- **A. Bounded retry (recommended).** Each step defines
  `retry() { for n in 1 2 3; do "$@" && return 0; echo "::warning::attempt $n failed: $*"; [ "$n" -lt 3 ] && sleep $((n * 15)); done; return 1; }`
  and runs each `go install` as `retry go install ...`. The module cache keeps every module already fetched, so a
  retry refetches only what failed. Cost: one line per step, two contract tests updated. Forecloses nothing.
- **B. `GOPROXY: https://proxy.golang.org|direct` in the step env.** On any proxy error Go fetches from the origin
  (GitHub, `charm.land`, `mvdan.cc`) with checksums still verified against `sum.golang.org`. No run line or test
  changes. But it is one fallback, not a retry; it depends on several more hosts and on `git`; and the checksum
  database lookup it still needs is itself an unretried fetch.
- **C. Cache the built tool binaries (`actions/cache` keyed on the pins).** Skips the network on a hit, but the
  failure above was a cold miss, every pin bump starts cold, and it adds a cache step per job. Does not fix #440.

Adopter seam: whoever adds a Go tool install to a required job writes `retry go install ...` in a step that defines
`retry`; the contract tests (D3) fail if they write a bare `go install`.

### D2. Attempts and pauses: recommended 3 tries, 15 s then 30 s

Three tries with 15 s and 30 s pauses add at most 45 s to a job that fails anyway, and outlast a stream reset. Five
tries (up to 150 s of pauses) mostly lengthen a persistent failure such as a mistyped pin. Each failure prints a
`::warning::` annotation, so a retried run is visible on its summary.

### D3. Scope of the guard: recommended Go installs only, tests tightened

The retry wraps the five `go install` lines in `ci.yml` and the two in `merge-check.yml`. `isToolInstallStep` then
accepts the `retry() {` definition line, `retry go install ` with or without leading `VAR=value`
assignments (`GOTOOLCHAIN=auto retry go install ...`), and `npm install ` (the bare `go install` prefixes are dropped), and `workflow_gate_test.go:159` expects the retried Merge check line; a bare `go install` in
a required job then fails both tests, which each get a sensitivity case. The alternative, accepting both forms, keeps
the tests looser and lets a later edit drop the retry silently. npm installs (`ci.yml:84`, `:128`, `:136`) keep npm's
own retries; `Taskfile.yml:56` runs locally and is out of scope.

## Risks / Trade-offs

- A retry hides the first sign of a degrading proxy; the `::warning::` annotation is the trace. No alert is added.
- `retry` runs with the step's `bash -e`: the `&&` list and the `[ ] &&` test do not trip `-e`, and the final
  `return 1` fails the step. Task 2.1 proves both paths locally before CI does.
- Under `GOTOOLCHAIN=auto` a retry may also retry a toolchain download (#431's failure); a mid-publish 404 lasts
  longer than 45 s, so #443 remains the fix for that.

## Migration Plan

None: the next run of each workflow uses the retried steps. Reverting is a revert of this pull request.

## Open Questions

None beyond D1-D3, each with a recommended option above; all three are the owner's (gate-file change, no judge).
