# Smoke evidence capture reads trajectories from the trajectory gateway

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:ef2e5b750df9

Track: quick. It edits the smoke evidence helper in `ui/Taskfile.yml`, moves its trajectory steps into one script under
`ui/scripts/` and adds one contract test: no gate file (protocol § 2 *Gate files*), no Requirement
(`skip_specs: true`; it applies the existing *Product-served trajectory route* Requirement), no exported surface, and
no product boot path or durability behavior.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Request `limit=256` and follow `next_cursor`, not the issue's `limit=500` (recommended).** The responder refuses a
  limit above 256 as an invalid request (`internal/agentic/loop/trajectory_reader.go:23,125-128`), which the gateway
  answers as HTTP 400 (`internal/gateway/trajectory/handler.go:101-119`), so the issue's URL would capture nothing.
  Facts are sorted oldest first and paged from the start, so one page of a loop with more than 256 facts would report
  a mid-run call as the terminal one. Other option: one page of 256, simpler and wrong for long loops.
- **Keep the gateway's pages unmodified (recommended).** `trajectory-<loop_id>.json` holds each page as answered, one
  after another; `jq` reads such a file directly, and `jq -s` merges it. When a later page fails, the earlier pages
  stay and the report marks that loop `[partial trajectory]`. When the first page fails, no file is left, so the report
  says `(no trajectory)`; today it leaves an empty file and a blank column.
- **Report the last tool call's name and status, and say that arguments are unavailable (recommended).** The report
  prints, for example, `decide(status=completed, args unavailable)`. Facts carry a tool name and status but no
  arguments (`internal/agentic/trajectory_fact.go:142-171`), so the old `decide(action=...)` cannot be derived from
  them. The chosen action stays readable in the captured `triples.json`, as the report's wedge hint already says.
- **Move the two trajectory steps into a script so a test can run them (recommended).** `task validate` never runs the
  paid smokes, which is how this broke unnoticed. A Go contract test runs the script against a local HTTP server that
  answers gateway pages. Other option: fix the inline shell and check it once by hand, leaving the next break silent.

## Why

#476: the helper POSTs a GraphQL `trajectory` query that SemEngine's graph gateway refuses, then reads `.steps[]` and
`tool_arguments`, which trajectory pages do not have. The fetch is best-effort, so the three paid smokes (`smoke6:run`,
`smoke:autonomous:run`, `smoke13:run`) stay green while losing their per-loop trajectory evidence.

## What changes

- New `ui/scripts/smoke-trajectories.sh` with two subcommands: `capture <base-url> <out-dir>` fetches every page for
  each loop in `loops.json`, and `terminal <file>` prints one loop's terminal summary.
- `test:e2e:agentic:smoke7:capture` and `test:e2e:agentic:smoke7:wedge-report` call it in place of the GraphQL query
  and the `.steps[]` filter.
- New `test/contract/smoke_trajectories_test.go`.

## Non-goals

- Fetching evidence bodies to recover tool arguments, or any gateway, responder or UI change.
- The helper's other captures (logs, messages, triples, tool-issue and rate-limit scans).
- Running a live, paid smoke. The live path stays unproven until the next one runs.

Closes #476.
