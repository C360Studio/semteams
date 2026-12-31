# Workload qualification on SemEngine v0.1.0-beta.1 (#494)

Records what was run on the build pinned to SemEngine `v0.1.0-beta.1`, and what each run showed. The previous record,
on `v0.1.0-alpha.16`, is [`../semengine-qualification/README.md`](../semengine-qualification/README.md).

Status: **qualified.** The mock-LLM journeys pass, also after the Gemini model update (§ 2.1), and one real-LLM `/pulse`
run completed (§ 4). An earlier real run was stopped by its spending limit during the gather step (§ 3). No beta.1
defect was found.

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
| The § 3 run on the shipped `flow-bootstrap.json`, with a local mock LLM in place of Google | exit 0; the same 8 loops completed; 11 model calls: 10 on `gemini-helium`, 1 on `gemini-4-neon` (the final coordinator) |
| The same with the limit set to $0.262, too low for the first call | the guard refused it; the loop failed at once with `HTTP 402: spend guard: spending limit`, with no retry and no call sent on |

This is enough because #512 changed no runtime Go code: outside tests and documentation it changed model IDs and
prices. The mock journeys load `e2e-flow-bootstrap.json`, where only the two prices changed; they reach a run as the
stamped cost, and no journey asserts on that. The other journeys would repeat § 2 with nothing different. The new model
IDs are only in `flow-bootstrap.json`, which the second row covers. How the real models behave was checked by #513's
live check and is what §§ 3 and 4 test.

`test_spend_guard.py` checks the guard on its own (8 tests, not part of CI): the limit, waiting calls, thinking, cached
input, unknown models, provider errors, and the call and time limits. Breaking the thinking count, the hold or the cached price makes it fail.

One false alarm: `wedge-report.txt` said `WEDGE` on the completed rehearsal. It takes the last entry of `loops.json` as
the final loop, but that list is not in time order (`ui/Taskfile.yml`, `smoke7:wedge-report`). Judge the run by its loop states.

## 3. First real-LLM `/pulse` run: stopped by the spending limit

The owner approved one run with a $2.00 limit. It ran on 2026-12-31 at `b671b1a3`, from 19:35:13 to 19:36:47 UTC, with
the prompt `/pulse Summarize what changed across semteams and semengine in the last 7 days.` The guard refused the 29th
model call with $1.71 counted, because one more call could have passed $2.00.

**How far it got:** the coordinator chose `research`, the planner wrote its plan and started two gatherers, and both
gatherers read real GitHub data. The refusal failed both, which failed the run. The ops observer started on that failure
and was refused too. Synthesize, reviewer and final coordinator never started, and there is no Pulse artifact.

| Loop | Calls | Input | of which cached | Visible output | Thinking | Guard's cost | Stamped cost | Likely bill |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Coordinator | 1 | 8,010 | 0 | 68 | 299 | $0.015 | $0.013 | $0.015 |
| Plan | 4 | 29,801 | 16,271 | 4,051 | 1,131 | $0.084 | $0.075 | $0.060 |
| Gather, semteams | 12 | 648,757 | 555,104 | 1,503 | 3,691 | $1.012 | $0.984 | $0.221 |
| Gather, semengine | 11 | 378,547 | 286,486 | 873 | 2,715 | $0.595 | $0.574 | $0.187 |
| **Total** | **28** | **1,065,115** | **857,861** | **6,495** | **7,836** | **$1.71** | **$1.65** | **$0.48** |

- **Likely bill, $0.48:** the same tokens with cached input at Google's cached price ($0.075 per 1M). Not checked
  against Google's own figure; the owner can see that on AI Studio's Spend page. Brave was not used.
- **The guard stopped too early.** It charged cached input at the full price, which was known to count high, but 81% of
  the input was cached. It now charges the cached price for input that a response reports as cached.
- **The stamped cost is wrong in both directions.** It leaves out thinking ($0.06 here) and ignores the cached price
  ($1.22 here), so for long loops it reads about 3.4 times too high, not too low as #513 expected.

**Why the input was so large:** `github_read` returns whole issue, pull request, commit and release texts, and has no
date filter. The gatherers passed `limit` values up to 50 and `include_unchanged: true`. Twelve of 13 results were
between 23 KB and 187 KB. The loop cuts each result at 32 KB (`tool_result_max_bytes`, `internal/agentic/loop/config.go:374`)
but sends all earlier results again on every call, so a gatherer's input grew from about 7,500 to 86,000 tokens. Eight
results were cut, so the model never saw the rest of those.

**Did #512 or beta.1 cause it?** Nothing found says so. Neither changed `github_read`, the 32 KB cut, the research
rules or the personas (`git diff 1ea757d9 HEAD`). The new model may choose larger `limit` values than the old one; that
was not measured. The 2026-05-29 run is not comparable: about 95,000 input tokens in 13 calls, for a web research
prompt, before `github_read` existed (#327). Its "$0.30" was a rough figure, so the estimate built on it was too.

**What it shows about beta.1**, on real models and the shipped config with the changes in § 5:

- Shown: start-up, `/pulse` routing, plan, two parallel gatherers, 28 model calls in loops of up to 12 calls with thought
  signatures accepted, real GitHub reads, cost facts, and a failed loop ending its run and starting the ops observer.
- Not shown: joining the gatherers' results, synthesize, reviewer, final coordinator (so `gemini-4-neon` was never
  called), the artifact, and a completed run. The mock journeys cover these on beta.1, but not with real models.
- This run did not meet #494's "one real-LLM `/pulse` run completes"; § 4 did. The cause was the limit, not beta.1.

**What § 5 said to watch:** the longest call took 8.9 s, no loop reached 300 s, no context summary ran, and no answer
was cut off.

**Evidence:** [`evidence/pulse-beta1/`](evidence/pulse-beta1/): each model call (`spend.jsonl`), each tool result's size
(`per-loop-and-tool-results.txt`; its `real` column is the likely bill), `cost-facts.json`, `loops.json`, the
trajectories and the plan. The full message log and backend log are local only.

## 4. Second real-LLM `/pulse` run: completed

The owner approved one more run, with smaller reads and a $2.00 limit. It ran on 2026-12-31 at `78c18033`, from 23:50:25
to 23:54:02 UTC, and made 37 model calls:

```bash
LIMIT_USD=2.00 PROMPT='/pulse Summarize the latest changes in semteams and semengine. Skip releases, and read at most 5 items of each kind per repository.' ENV_FILE=/Users/coby/Code/semteams/.env docs/migrations/semengine-beta1-qualification/run-pulse.sh pulse-beta1-b
```

**Result:** all 8 loops ended `complete` with outcome `success`, and the run's phase is `completed`. The reviewer approved
the first revision. The [Pulse artifact](evidence/pulse-beta1-b/pulse-artifact.md) covers both repositories, and the
final coordinator answered from it.

| Loop | Calls | Input | of which cached | Visible output | Thinking | Likely bill | Stamped cost |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Coordinator | 1 | 8,021 | 0 | 68 | 508 | $0.016 | $0.013 |
| Plan | 4 | 28,162 | 13,878 | 2,913 | 896 | $0.051 | $0.064 |
| Gather, semteams | 6 | 132,745 | 94,740 | 10,221 | 3,206 | $0.165 | $0.276 |
| Gather, semengine | 6 | 125,682 | 90,228 | 8,889 | 1,359 | $0.137 | $0.255 |
| Synthesize | 6 | 130,581 | 89,054 | 12,935 | 5,774 | $0.209 | $0.293 |
| Reviewer | 3 | 19,121 | 4,778 | 243 | 1,873 | $0.038 | $0.031 |
| Final coordinator (`gemini-4-neon`) | 7 | 70,386 | 41,509 | 841 | 2,263 | $0.139 | $0.224 |
| Ops observer | 4 | 36,742 | 21,529 | 426 | 1,623 | $0.040 | $0.058 |
| **Total** | **37** | **551,440** | **355,716** | **36,536** | **17,502** | **$0.80** | **$1.21** |

- **Likely bill, $0.80:** the guard's own count, which now uses the cached price. Like the $0.48 in § 3, it was not
  checked against Google's figure. Both runs together: about $1.28.
- **The stamped cost** equals visible tokens at the full prices, as in § 3, and reads about 1.5 times too high here.

**Checks:**

- The limit was never near: no call was refused or had to wait. The longest call took 33 s, no loop reached 300 s, no
  context summary ran, and no answer was cut off.
- The backend log has one ERROR, the known `503` just after boot (§ 2). Besides the warnings in § 2 there is one more,
  `agent.loop.run triple absent — falling back to ancestry walk`, for the ops observer, which is not part of the run it
  observes. It also appears in the mock rehearsals.
- The answer was compared with GitHub: the state of the 5 merged semteams pull requests, #515 and its place after #511,
  4 open semteams issues, and 6 semengine items all match, as does the 160.9 s to 0.9 s claim (#509 says 0.85 s). The
  other claims in the artifact were not checked.
- `wedge-report.txt` said `WEDGE` again, wrongly (§ 2.1).

**What it adds to § 3:** joining the gatherers' results, synthesize, reviewer, the final coordinator on `gemini-4-neon`,
the artifact and a completed run, all with real models. **Not shown with real models:** a rejected artifact and its
revision, `/research`, `/optimize`, the scheduled Pulse, and a Pulse without the read limits in this prompt, which § 3
shows costs more. The scheduled Pulse and `/optimize` pass on mock-LLM (§ 2).

**Seen, not defects of beta.1:**

- The backend sends model calls one at a time (`MaxAckPending: 1`, `internal/agentic/model/component.go:384`), so the two
  gatherers waited for each other's calls.
- The final coordinator was not told where the artifact is. It spent 4 of its 7 calls on `bash` commands to find it.

**Evidence:** [`evidence/pulse-beta1-b/`](evidence/pulse-beta1-b/), the same files as in § 3 plus the artifact. The full
message log and backend log are local only.

## 5. How the run is limited

[`run-pulse.sh`](run-pulse.sh) runs `task ui:test:e2e:agentic:smoke6:run` and sends `github_read` to the real GitHub API. All model
calls go through [`spend-guard.py`](spend-guard.py), a proxy on this machine that enforces the limit below.

**Models and prices** (`configs/flow-bootstrap.json`, per 1M tokens; output includes thinking):

| Model | Used by | Input | Output | Output cap in this run |
| --- | --- | --- | --- | --- |
| `gemini-helium` | first coordinator, plan, gather, synthesize, reviewer, ops observer, context summaries | $1.50 | $7.50 | 32,768 tokens |
| `gemini-4-neon` | final coordinator | $3.00 | $15.00 | 16,384 tokens |

**Differences from the shipped config:** the endpoint URL, these two output caps (Google's default is 65,536 tokens),
and no fallback to `claude-haiku`, so that no paid model call passes outside the guard. If Gemini fails, the run fails.

**Limit:** `LIMIT_USD`, $2.00 by default. The guard does not use the stamped cost:

- It reads the usage in each response and counts output as `total_tokens - prompt_tokens`, which includes thinking if
  Google reports it there. It did on all 65 calls of both runs. Input reported as cached is charged at the cached price.
- Before each call it adds up the money spent, the highest possible cost of the calls still running, and the highest
  possible cost of this call. If that is over the limit the call waits for a running one to finish. If none is running it
  is refused, and so is every later call. The backend does not retry a refusal, so the run fails instead of spending more.
- It also stops at 60 calls, at 20 minutes, and after 3 calls if none of them reports any thinking, because then the
  count cannot be trusted.
- A call with no usable answer is charged at its highest possible cost. A 4xx or 5xx is charged nothing, as
  [Google's billing page](https://aistudio.google.com/docs/billing) says.

How sure: very, but not certain; it held in §§ 3 and 4. The limit holds as long as Google's usage numbers match its bill, its output cap
includes thinking ([its documentation](https://aistudio.google.com/docs/thinking) says so), and three bytes of request
make at least one token. The guard
can end a run before it finishes: the final coordinator needs about $0.25 to $0.35 free.

To stop by hand, press Ctrl-C or run `pkill -f spend-guard.py`; without the guard no model call can leave.

**What to watch**, all in `/tmp/<run-id>/spend.jsonl`, one line per call:

| Risk | Sign |
| --- | --- |
| 180 s request timeout (Google advises at least 15 minutes for Neon) | `seconds` above 180 and `delivered: false` |
| 300 s loop timeout | a loop in `loops.json` that failed at about 300 s; `waited_s` shows whether the guard's queue caused it |
| Summary cut at 2,048 tokens | `max_tokens: 2048` with `finish: ["length"]` |
| Our output cap was too low | `max_tokens: 32768` or `16384` with `finish: ["length"]` |

**Keys:** `GEMINI_API_KEY` and `BRAVE_SEARCH_API_KEY`, both present in that `.env`.

**GitHub:** anonymous, 60 requests an hour. A default `github_read` call makes 5 requests per repository, so a run can
reach the limit; the tool then reports those reads as failures and the artifact should list them as gaps.

The `*.inspect.json` files hold the API keys and are never committed; the script lists every captured file that contains one.
