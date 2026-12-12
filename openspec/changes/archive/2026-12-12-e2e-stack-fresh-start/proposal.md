# E2E journeys start on a fresh stack, and a failed teardown fails its journey

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:d54e64db2e4e

Track: quick. It edits `ui/Taskfile.yml` only: no gate file (protocol § 2 *Gate files*), no Requirement
(`skip_specs: true`), no exported surface, and no product boot path or durability behavior (the E2E harness's Docker
stack, not `cmd/semteams`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **`stack:up` resets the stack before it builds (recommended).** Before build, run Compose `down -v` with both
  existing profiles (`semsource`, `local-models`) in the same project and tenant environment as `up`. Stop on error:
  a failed reset fails the journey before build or Playwright. No `--remove-orphans`. A run that was interrupted or
  deliberately kept can leave state even when exit codes are right; the npm `test:e2e:cleanup` script pins its project
  name, so it cannot stand in for this project-aware reset.
- **`DEBUG=1` / `KEEP_STACK_UP=1` skip end-of-journey teardown only (recommended).** The next journey's start resets
  the stack, so inspect a kept stack before launching another journey. No new flag or detection logic.
- **Reset and cleanup run one shared Compose teardown (recommended).** Reuse the same checked two-profile Compose
  `down -v` for reset and cleanup in `ui/Taskfile.yml`. Honor the effective `COMPOSE_PROJECT_NAME` at both ends.
  Supply the existing tenant-root fallback for direct cleanup. Apply the keep flags only in cleanup, propagate `down`
  failure and allow only builder prune to fail harmlessly. The npm `test:e2e:cleanup` script, which pins
  `--project-name semteams-agentic` (`ui/package.json:21`), stays unchanged and is no longer called by the cleanup task:
  under `COMPOSE_PROJECT_NAME=<other>` it would report success while the journey's own project stayed up.
- **Each journey runs teardown as a checked step on the success path (recommended).** After Playwright passes, the 33
  Playwright journeys call `test:e2e:agentic:cleanup` as their last step, so a failed teardown fails that journey, even
  as the last journey of a chain. When an earlier step failed, a deferred best-effort teardown gated on go-task's
  `{{.EXIT_CODE}}` still runs and the earlier failure is preserved.
- **When the checked teardown itself fails, the gated defer tries teardown once more (recommended).** go-task sets
  `EXIT_CODE` for that failure too, and `down -v` is idempotent; the journey still exits non-zero. Other option: a
  sentinel file so teardown never runs twice, which adds state to the harness for no observable gain.
- **The three real-LLM smoke runs keep their defers (recommended).** `smoke6:run`, `smoke:autonomous:run` and
  `smoke13:run` defer an evidence capture that reads the running stack; a success-path teardown would run before it
  and lose the evidence. They are paid, manual runs outside `task ui:test:e2e`, and they still get the start reset.

## Why

#453 reported `research-fanout` timing out on 15 loops (research-mvp's 7 plus its own 8) after a failed deferred
cleanup. The variable half is fixed on `main` (`ui/package.json:21`, 0a734349, #454). The rest is not: go-task 3.51.1
ignores a failing `defer:` task (local probe: chained tasks run on and `task` exits 0), and
`test:e2e:agentic:cleanup` ends in `docker builder prune ... || true`, so a failed teardown is green and hands the next
journey stale state. A reset alone would still leave a single run green after its final teardown failed.

## What changes

- One shared checked Compose `down -v` task, called by `stack:up` before build and by `test:e2e:agentic:cleanup`
  (which exits with its status; the prune stays `|| true`).
- The 36 journeys deferring cleanup, except the three smokes: `defer` becomes the `EXIT_CODE`-gated best-effort
  teardown, plus a final checked `task: test:e2e:agentic:cleanup` step.

## Non-goals

- Any file but `ui/Taskfile.yml`: the npm `test:e2e:cleanup` script stays as is. `cleanup:orphans` and the sandbox
  DooD smoke cleanup are untouched.
- Playwright specs, compose files, or `task validate` lanes.

Closes #453.
