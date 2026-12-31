# Workload qualification on SemEngine v0.1.0-beta.1 (#494)

Records what was run on the build pinned to SemEngine `v0.1.0-beta.1`, and what each run showed. The previous record,
on `v0.1.0-alpha.16`, is [`../semengine-qualification/README.md`](../semengine-qualification/README.md).

Status: the mock-LLM journeys are measured and pass. The real-LLM `/pulse` run has **not** been done; it costs money
and waits for the owner's approval (§ 3).

Not covered: starting on NATS state written by the alpha.16 build. The owner removed it from the scope
([#494 comment](https://github.com/C360Studio/semteams/issues/494#issuecomment-8227232104)); a beta.1 build needs a fresh NATS.

## 1. What was tested

| Subject | Value |
| --- | --- |
| SemTeams | runtime code of `c169936d` (`main`). The branch commit under test, `c6e06786`, adds only this file |
| SemEngine | `v0.1.0-beta.1`, `h1:K7kWrfNtF8Vm13CS+jYoTE8GRVnWj0RuGKVQuTGrqU8=` |
| Go, Task | 1.27.5, 3.55.0 |
| E2E NATS | `nats:2.15.0-alpine@sha256:ac8f88a6…`, as pinned in `ui/docker-compose.agentic-e2e.yml` |
| Date, host | 2026-12-31, macOS (arm64), Docker Desktop |

Every journey starts on an empty NATS volume, because `stack:up` runs `down -v` first.

## 2. Mock-LLM journeys

A watcher sampled the test output, the backend log, `/message-logger/entries` and `/teams-dispatch/loops` every 3
seconds during both runs.

| Run | Result | On alpha.16 |
| --- | --- | --- |
| `task ui:test:e2e` (23 journeys) | exit 0: 18 journeys passed (22 tests), 5 skipped, 0 failed | same: 18 passed, 5 skipped |
| `qualify-interactive-pulse` (`/pulse` through dispatch) | passed | passed |
| `qualify-scheduled-pulse` (cron rule, to a finished artifact) | passed | passed |
| `autoresearch`, `autoresearch-guardrails` | both passed | passed |

The last three rows are outside `task ui:test:e2e` and run by hand; the previous record's § 4.3 says how. Playwright
retries were off (`ui/playwright.config.ts` sets 0 outside CI), so each pass is a first attempt.

The 5 skips are the ones the previous record lists: `artifact-context-handoff`, `run-failed-coordinator`,
`run-failed-coordinator-inherit`, `ask-user-pause` and `clarification-resume`. Their specs skip themselves.

No defect was found. Backend log lines that look like faults and are not:

- `loop listing refused while loop authority is unavailable` (ERROR): the known `503` on `/teams-dispatch/loops` just
  after boot, described in the previous record's § 4.1. `stack:up` waits for it to clear.
- `rule template tokens did not resolve` (WARN) for `agent.lineage.researcher`: rule `research/03b` names the previous
  synthesize loop, which exists only on a revision, and its prompt says so. SemEngine alpha.16 logs it too
  (`processor/rule/execution_context.go:133` in both versions).
- `composition finding` (WARN): 6 per boot, all in the previous record's § 5 table, which had 8. The `graph-ingest` and
  `teams-loop` optional-index rows are gone.

Probes from the previous record that were not repeated: the 7 boundary scenarios, the two retry probes, the live GitHub
`/work` probe and the `work_item_ref` probe.

## 3. Real-LLM `/pulse` run

Not run. What it will use:

- **Command**, from this branch's worktree. The worktree has no `.env`, so the first line loads the main checkout's:

  ```bash
  set -a; . /Users/coby/Code/c360/semteams/.env; set +a
  SEMTEAMS_GITHUB_API_URL=https://api.github.com DEBUG=1 task ui:test:e2e:agentic:smoke6:run RUN_ID=pulse-beta1 PROMPT='/pulse Summarize what changed across semteams and semengine in the last 7 days.'
  ```

  `SEMTEAMS_GITHUB_API_URL` is needed because the E2E stack otherwise sends `github_read` to the mock server.
  `DEBUG=1` keeps the stack up so the artifact can be copied out before teardown.
- **Models** (`configs/flow-bootstrap.json`): coordinator on `gemini-3.1-pro-preview`, every other role on
  `gemini-3-flash-preview`. If Gemini fails, calls fall back to `claude-haiku`.
- **Keys:** `GEMINI_API_KEY` and `BRAVE_SEARCH_API_KEY` are required, `ANTHROPIC_API_KEY` only for the fallback.
- **GitHub:** anonymous, 60 requests an hour. A default `github_read` call makes 5 requests per repository, so a run can
  reach the limit; the tool then reports those reads as failures and the artifact should list them as gaps.
- **Evidence:** `loops.json`, the trajectories, the per-loop cost facts and the rendered artifact, committed under
  `evidence/` beside this file. The captured `*.inspect.json` files hold the API keys and are never committed.
