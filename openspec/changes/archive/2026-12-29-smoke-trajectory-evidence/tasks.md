# Tasks: smoke evidence capture reads the trajectory gateway (#476)

## 1. Approval

- [x] 1.1 Approve `proposal.md` by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. Touches no gate file, so a judge may rule it under hold-my-beer.

## 2. Change

- [x] 2.1 Add `ui/scripts/smoke-trajectories.sh capture <base-url> <out-dir>`: for each `loop_id` in `loops.json`, `GET <base-url>/trajectory-gateway/trajectories/<loop_id>?limit=256`, then follow `next_cursor` until it is absent, writing the pages unmodified to `trajectory-<loop_id>.json`. A failed loop warns on stderr and does not stop the others or fail the command. Acceptance: the capture cases of 2.4 pass.
- [x] 2.2 Add `terminal <file>`: print the last tool fact as `<tool>(status=<status>, args unavailable)`, `(no tool calls)` when no tool fact exists, `(no trajectory)` when the file is missing or unreadable, with ` [partial trajectory]` appended when the last page still has a `next_cursor`. Acceptance: the terminal cases of 2.4 pass.
- [x] 2.3 Call both from `smoke7:capture` and `smoke7:wedge-report` in `ui/Taskfile.yml`. Acceptance: `grep -nE '/graphql|\.steps\[|tool_arguments' ui/Taskfile.yml` prints nothing, and `RUN_ID=<fixture dir> task ui:test:e2e:agentic:smoke7:wedge-report` over captured fixture pages prints the terminal column; quote its output in the PR.
- [x] 2.4 Add `test/contract/smoke_trajectories_test.go`, citing the *Product-served trajectory route* Requirement. It runs the script against an `httptest` server that answers pages built from `agentic.TrajectoryPage`, refuses `limit` above 256 with 400, and serves one loop over two pages, one unknown loop, one loop whose second page fails and one loop with no tool fact. It also checks that the Taskfile calls the script. Acceptance: it passes, and each of these mutations of a script copy fails it, with results quoted in the PR: `limit=500`, no cursor following, and reading `.steps[]`.
- [x] 2.5 From round 1 of the review (`notes/2.2.md`): `terminal` keeps reading the `.steps[]` files that earlier captures saved, and the two operator hints in `ui/Taskfile.yml` name `coordinator.decision.next-action`. Acceptance: the saved-file cases of `TestSmokeTrajectoryEvidence` pass, including the replay of a checked-in run against its own `wedge-report.txt`.

## 3. Gates, review and archive

- [x] 3.1 Run `task validate` on a clean tree and request a cross-agent review (`ui/Taskfile.yml` and a `.go` file make this a code PR, protocol § 4). Acceptance: the result is quoted in the PR's `Review request`.
- [x] 3.2 After the approving review record, archive this change (`openspec archive smoke-trajectory-evidence`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
