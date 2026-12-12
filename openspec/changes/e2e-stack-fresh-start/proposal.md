# E2E journeys start on a fresh stack, and a failed teardown fails the run

Approved-by:

Track: quick. It edits `ui/Taskfile.yml` only: no gate file (protocol § 2 *Gate files*), no Requirement
(`skip_specs: true`), no exported surface, and no product boot path or durability behavior (the E2E harness's Docker
stack, not `cmd/semteams`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **`stack:up` tears the stack down (`down -v`) before it brings it up (recommended).** Every journey then starts on
  empty NATS volumes whatever the previous journey left, and a teardown that fails stops that journey with Compose's
  error. Other options: (b) `stack:up` refuses to start while the project's containers or volumes exist, which fails
  loud but makes you run `task ui:test:e2e:agentic:cleanup` by hand after every kept stack; (c) move the teardown out
  of `defer:` in all ~40 journeys, which still never runs when Playwright fails, because a failed command skips the
  rest of `cmds`.
- **A stack kept with `DEBUG=1` / `KEEP_STACK_UP=1` is torn down when the next journey starts (recommended).** Inspect
  it before you launch another journey. Honoring the flags in `stack:up` would bring the stale-state bug back for
  `DEBUG=1 task ui:test:e2e`, the run where you most need clean evidence.
- **`task ui:test:e2e:agentic:cleanup` exits non-zero when the teardown fails (recommended).** Today its last line,
  `docker builder prune ... || true`, makes the script exit 0 after `npm run test:e2e:cleanup` fails.

## Why

#453 reported `research-fanout` timing out on 15 loops (research-mvp's 7 plus its own 8) because the deferred cleanup
failed and the next `stack:up` reused the NATS volume. The variable half is already fixed on `main`
(`ui/package.json:21` defaults `SEMTEAMS_TENANT_ROOT`, 0a734349, #454). The other half is not: go-task 3.51.1 ignores
a failing `defer:` task (probe: a deferred task exiting 1 inside the first of two chained tasks leaves the second to
run and `task` to exit 0), and the cleanup script masks the failure anyway. Any teardown failure (Docker hiccup,
interrupted run, a kept stack) still hands the next journey stale state with no error.

## What changes

- `test:e2e:agentic:stack:up`: one `docker compose -f docker-compose.agentic-e2e.yml --profile semsource --profile
  local-models down -v --remove-orphans` before `build`, in the env `up` uses (`COMPOSE_PROJECT_NAME`,
  `SEMTEAMS_TENANT_ROOT`).
- `test:e2e:agentic:cleanup`: keep the teardown's exit status after the prune.

## Non-goals

- Replacing `defer:` in the journeys, the npm `test:e2e:cleanup` script's fixed `--project-name`, or `cleanup:orphans`.
- Playwright specs, compose files, or `task validate` lanes.

## Impact

- Each journey pays one `down -v` on an already-empty project (seconds); chained runs can no longer pass or fail on
  the previous journey's loops.

Closes #453.
