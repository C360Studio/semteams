# Workload qualification on SemEngine v0.1.0-beta.1 (#494)

Records what was run on the build pinned to SemEngine `v0.1.0-beta.1`, and what each run showed. The previous record,
on `v0.1.0-alpha.16`, is [`../semengine-qualification/README.md`](../semengine-qualification/README.md).

Status: the mock-LLM journeys are measured and pass, also after the Gemini model update (§ 2.1). The real-LLM `/pulse`
run has **not** been done; it costs money and waits for the owner's approval (§ 3).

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

### 2.1 After the Gemini model update (#512)

#512 merged after the runs above (`4d0abf22`). Only what it can affect was run again, on 2026-12-31 with no provider
keys set:

| Run | Result |
| --- | --- |
| `qualify-interactive-pulse` on `e2e-flow-bootstrap.json` | passed; 8 loops completed; every loop's stamped cost equals its tokens at the new prices |
| The § 3 command on the shipped `flow-bootstrap.json`, with a local mock LLM in place of Google | exit 0; the same 8 loops completed; 11 model calls: 10 on `gemini-helium`, 1 on `gemini-4-neon` (the final coordinator) |
| The same with the limit set to $0.262, too low for the first call | the guard refused it; the loop failed at once with `HTTP 402: spend guard: spending limit`, with no retry and no call sent on |

This is enough because #512 changed no runtime Go code: outside tests and documentation it changed model IDs and
prices. The mock journeys load `e2e-flow-bootstrap.json`, where only the two prices changed; they reach a run as the
stamped cost, and no journey asserts on that. The other journeys would repeat § 2 with nothing different. The new model
IDs are only in `flow-bootstrap.json`, which the second row covers. How the real models behave was checked by #513's
live check and is what § 3 tests.

`test_spend_guard.py` checks the guard on its own (7 tests, not part of CI): the limit, waiting calls, thinking, unknown
models, provider errors, and the call and time limits. Breaking the thinking count or the hold makes it fail.

One false alarm: `wedge-report.txt` said `WEDGE` on the completed rehearsal. It takes the last entry of `loops.json` as
the final loop, but that list is not in time order (`ui/Taskfile.yml`, `smoke7:wedge-report`). Judge the run by its loop states.

## 3. Real-LLM `/pulse` run

Not run. It costs money and waits for the owner's yes.

**Command**, from the root of this branch's worktree:

```bash
ENV_FILE=/Users/coby/Code/semteams/.env docs/migrations/semengine-beta1-qualification/run-pulse.sh pulse-beta1
```

[`run-pulse.sh`](run-pulse.sh) runs `task ui:test:e2e:agentic:smoke6:run` with the prompt `/pulse Summarize what
changed across semteams and semengine in the last 7 days.` and sends `github_read` to the real GitHub API. All model
calls go through [`spend-guard.py`](spend-guard.py), a proxy on this machine that enforces the limit below.

**Models and prices** (`configs/flow-bootstrap.json`, per 1M tokens; output includes thinking):

| Model | Used by | Input | Output | Output cap in this run |
| --- | --- | --- | --- | --- |
| `gemini-helium` | first coordinator, plan, gather, synthesize, reviewer, ops observer, context summaries | $1.50 | $7.50 | 32,768 tokens |
| `gemini-4-neon` | final coordinator | $3.00 | $15.00 | 16,384 tokens |

**Differences from the shipped config:** the endpoint URL, these two output caps (Google's default is 65,536 tokens),
and no fallback to `claude-haiku`, so that no paid model call passes outside the guard. If Gemini fails, the run fails.

**Expected cost: $1.00 to $1.80, not measured.** An earlier 8-loop research run cost about $0.30 by its stamped cost,
which is $0.75 to $0.90 at the new prices. The stamp probably leaves out thinking. Allowing 1,000 to 4,000 thinking
tokens on each of about 30 calls adds $0.23 to $0.90. Google's lower price for cached input could reduce it. Brave
searches are billed separately and the guard does not count them.

**Limit: $2.00.** The guard does not use the stamped cost:

- It reads the usage in each response and counts output as `total_tokens - prompt_tokens`, which includes thinking if
  Google reports it there.
- Before each call it adds up the money spent, the highest possible cost of the calls still running, and the highest
  possible cost of this call. If that is over $2.00 the call waits for a running one to finish. If none is running it
  is refused, and so is every later call. The backend does not retry a refusal, so the run fails instead of spending more.
- It also stops at 60 calls, at 20 minutes, and after 3 calls if none of them reports any thinking, because then the
  count cannot be trusted.
- A call with no usable answer is charged at its highest possible cost. A 4xx or 5xx is charged nothing, as
  [Google's billing page](https://aistudio.google.com/docs/billing) says.

How sure: very, but not certain. The limit holds as long as Google's usage numbers match its bill, its output cap
includes thinking ([its documentation](https://aistudio.google.com/docs/thinking) says so), and three bytes of request
make at least one token. The likelier problem is the opposite: the guard ends the run before it finishes. The final
coordinator needs about $0.25 to $0.35 free, so it is refused once about $1.70 is spent. A second attempt needs a new yes.

To stop by hand, press Ctrl-C or run `pkill -f spend-guard.py`; without the guard no model call can leave.

**What to watch**, all in `/tmp/pulse-beta1/spend.jsonl`, one line per call:

| Risk | Sign |
| --- | --- |
| 180 s request timeout (Google advises at least 15 minutes for Neon) | `seconds` above 180 and `delivered: false` |
| 300 s loop timeout | a loop in `loops.json` that failed at about 300 s; `waited_s` shows whether the guard's queue caused it |
| Summary cut at 2,048 tokens | `max_tokens: 2048` with `finish: ["length"]` |
| Our output cap was too low | `max_tokens: 32768` or `16384` with `finish: ["length"]` |

**Afterwards:** compare the guard's total with the sum of `agent.loop.cost-usd` in `triples.json`; the difference is
what the stamp misses. The owner can compare both with Google AI Studio's Spend page, which lags by about 10 minutes.

**Keys:** `GEMINI_API_KEY` and `BRAVE_SEARCH_API_KEY`, both present in that `.env`.

**GitHub:** anonymous, 60 requests an hour. A default `github_read` call makes 5 requests per repository, so a run can
reach the limit; the tool then reports those reads as failures and the artifact should list them as gaps.

**Evidence:** `loops.json`, the trajectories, `spend.jsonl`, the per-loop cost facts and the rendered artifact,
committed under `evidence/` beside this file. The `*.inspect.json` files hold the API keys and are never committed; the
script lists every captured file that contains a key.
