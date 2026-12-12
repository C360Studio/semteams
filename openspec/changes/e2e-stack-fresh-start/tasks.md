# Tasks: e2e journeys start on a fresh stack (#453)

## 1. Approval

- [ ] 1.1 Approve `proposal.md` by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. Touches no gate file, so a judge may rule it under hold-my-beer.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 In `ui/Taskfile.yml` `test:e2e:agentic:stack:up`, run `docker compose -f docker-compose.agentic-e2e.yml --profile semsource --profile local-models down -v --remove-orphans` before the build step. Acceptance: with a stack left up by `KEEP_STACK_UP=1 task ui:test:e2e:agentic:research-mvp`, `task ui:test:e2e:agentic:research-fanout` (no `SEMTEAMS_TENANT_ROOT` exported) passes, where before the change it times out on 15 loops; quote both runs' outcomes in the PR.
- [ ] 2.2 In `test:e2e:agentic:cleanup`, preserve the `npm run test:e2e:cleanup` exit status across the prune. Acceptance: with the compose file made unreadable to Compose for one run (copy + `shasum -a 256` restore, protocol § 2 step 4), `task ui:test:e2e:agentic:cleanup` exits non-zero, and exits 0 once restored.

## 3. Gates, review and archive

- [ ] 3.1 Run `task validate` on a clean tree and request a cross-agent review (`ui/Taskfile.yml` makes this a code PR, protocol § 4). Acceptance: the result is quoted in the PR's `Review request`.
- [ ] 3.2 After the approving review record, archive this change (`openspec archive e2e-stack-fresh-start`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
