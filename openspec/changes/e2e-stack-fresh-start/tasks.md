# Tasks: e2e journeys start on a fresh stack (#453)

## 1. Approval

- [ ] 1.1 Approve `proposal.md` by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. Touches no gate file, so a judge may rule it under hold-my-beer.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 In `ui/Taskfile.yml` `test:e2e:agentic:stack:up`, before the build step, run `docker compose -f docker-compose.agentic-e2e.yml --profile semsource --profile local-models down -v` in the env `up` uses, failing the task on error. Acceptance: with a stack left up by `KEEP_STACK_UP=1 task ui:test:e2e:agentic:research-mvp`, `task ui:test:e2e:agentic:research-fanout` (no `SEMTEAMS_TENANT_ROOT` exported) passes, where before the change it times out on 15 loops; quote both outcomes in the PR.
- [ ] 2.2 In `test:e2e:agentic:cleanup`, exit with the `npm run test:e2e:cleanup` status; only `docker builder prune` may fail harmlessly; keep the `DEBUG=1` / `KEEP_STACK_UP=1` skip. Acceptance: `task ui:test:e2e:agentic:cleanup` exits non-zero when the teardown fails and 0 when it succeeds or is skipped.
- [ ] 2.3 In every journey that defers `test:e2e:agentic:cleanup` except `smoke6:run`, `smoke:autonomous:run` and `smoke13:run`, replace the defer with `defer: '{{if .EXIT_CODE}}task test:e2e:agentic:cleanup{{end}}'`-equivalent best-effort teardown and add `task: test:e2e:agentic:cleanup` as the last step. Acceptance: `grep` shows no ungated cleanup defer outside the three smokes, and each converted journey ends with the checked step.

## 3. Probes

Each probe injects its fault non-destructively (a copy of the file, restored and checked with `shasum -a 256`, protocol § 2 step 4) or through Docker state, and is quoted in the PR with its exit codes.

- [ ] 3.1 Final teardown only fails: stack:up and Playwright pass and only the success-path teardown fails; the journey exits non-zero, also when it is the last task of a chain (`task ui:test:e2e:agentic:demo-mvp` with the fault on its last journey).
- [ ] 3.2 Initial reset fails: the reset in `stack:up` fails; the journey exits non-zero, and neither `docker compose build` nor Playwright runs (no build or `npx playwright` line in the output).
- [ ] 3.3 Earlier failure: a Playwright failure still triggers the best-effort teardown (the project's volumes are gone afterwards) and the journey exits with Playwright's failure.

## 4. Gates, review and archive

- [ ] 4.1 Run `task validate` on a clean tree and request a cross-agent review (`ui/Taskfile.yml` makes this a code PR, protocol § 4). Acceptance: the result is quoted in the PR's `Review request`.
- [ ] 4.2 After the approving review record, archive this change (`openspec archive e2e-stack-fresh-start`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
