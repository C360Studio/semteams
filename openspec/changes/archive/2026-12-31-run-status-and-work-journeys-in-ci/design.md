# Design: four journeys in CI, outside Required (#507)

## Context

Read at `4d0abf22`. Lines move when #511, #515 and #517 merge.

- **CI:** `ci.yml` has jobs `go`, `ui`, `governance` and `required`. `TestCIWorkflowGate` rejects any other job id
  (`test/contract/workflow_gate_test.go:250-257`) and requires `required.needs` to be exactly the three lanes.
  `verifyCIWorkflowParity` reads only those three (`validate_task_contract_test.go:90`), so `scripts/validate.sh` needs
  no change.
- **Publish** waits for every `ci.yml` run on the commit to complete, then reads only `Required`
  (`scripts/publish-verify.sh`, rules 3 and 4).
- **Stack:** each journey task is `stack:up`, `npx playwright test <spec>`, `cleanup`. `stack:up` removes the previous
  project's volumes first (#453), so a journey always starts empty. `KEEP_STACK_UP=1` skips `cleanup`.
- **Work pages:** `work-board.spec.ts` has one long test that needs a finished run and walks the run board at `/`, and
  an "in-page URL state" group that needs only the fixture work source. Two of that group are the two Work journeys.
- **Requested report:** `qualify-interactive-pulse.spec.ts` ends when the planner is spawned. It does not check that the
  run finishes or that a report exists.
- **Scheduled report:** `qualify-scheduled-pulse.spec.ts` checks the finished run, the `github_read` results and the
  emitted artifact. Its config is made by a `jq` command that exists only in
  `docs/migrations/semengine-qualification/README.md:146-147`.
- **Evidence:** `emit_research_artifact` fails unless each actor and integration point has a citation
  (`cmd/semteams/research/artifact.go:202`) that matches a real tool result (`emitartifact/derivation.go:172`). An
  artifact with no actors passes, so success alone does not prove evidence; the result carries `actors_count`.
- **Retries:** `playwright.config.ts` sets `retries: 2` under `CI` and `trace: "on-first-retry"`. No CI job uses it yet.
- **Flake label:** `ateam review gate` fails every pull request while any `class:flake` issue is open, whichever job it
  is about (ateam v0.7.2 `internal/review/gate.go:38-39`).
- **No paid calls:** the e2e config points models at `mock-llm`, `github_read` is pointed at its stub and the work source
  is a fixture (`ui/docker-compose.agentic-e2e.yml`). The job sets no key and uses no secret.
- Both report specs passed on beta.1 with mock models on a Mac (PR #511 README § 2). No journey has run on a hosted runner.

## Goals / Non-Goals

Goal: the four journeys run on every non-draft pull request and push to `main`, and a failure leaves enough to diagnose
it. Non-goals are in the proposal.

## Decisions

### D1. Where the job lives

- **A (recommended): a `journeys` job in `ci.yml`**, with the same draft guard and name pattern as the other lanes, absent
  from `required.needs`, and no `continue-on-error`. Cost: a red journey marks the whole run red while `Required` is
  green, and a tag waits for the job. Joining `Required` later is a small edit to `required` and its test.
- **B: its own workflow.** A tag would not wait for it. Cost: a job in another workflow cannot be in `required.needs`, so
  requiring it means another context in the `main` ruleset, as `Merge check` has, or moving it. #507 asks for a job in
  `Repository CI`.
- **Adopter seam:** do nothing and the check reports on your pull request. `TestCIWorkflowGate` accepts exactly this one
  extra job, and still fails if `required` starts to need it.

### D2. Stacks

- **A (recommended): one stack for each of the three groups**, through the existing task pattern. `test:e2e:ci` calls
  `work-board` with a filter, then `status-requested`, then `status-scheduled`. Cost: three starts; images are built once.
- **B: run the work pages on the requested-report stack.** Saves one start, and makes that task run two unrelated things.
- All four on one stack is not possible: the mock serves each role's replies in order, and the scheduled journey asserts
  that exactly one run exists.
- **Adopter seam:** to add a journey to CI, add its task to `test:e2e:ci`. The first failing journey ends the run.

### D3. Which Work tests

- **A (recommended): filter `work-board.spec.ts` to "in-page Table toggle" and "in-page card selection".** Two edits: the
  table test also asserts that it lists the same number of items as the board, since today an empty table passes; and the
  group gets a longer timeout, because these tests have always run after the long one had warmed up the UI server.
- **B: run the whole file.** More coverage, but it ties the check to the run board that the owner is replacing.
- **Adopter seam:** the filter matches titles. Renaming both tests fails the job with "no tests found"; renaming one drops
  it silently. The card test also checks the chat context chip, so the chat drawer work will have to update it.

### D4. What the report journeys check

- **A (recommended): one shared check in `status_report.ts`,** moved out of the scheduled spec: one run, phase `completed`;
  every `github_read` result without error; one successful `emit_research_artifact` with `actors_count` above zero; and
  its path on the synthesize loop. The requested spec keeps its routing checks and then calls it. No page is opened.
- **B: copy the assertions into both specs.** No helper, but two copies to keep in step.
- The `jq` command becomes part of the `status-scheduled` task, as `clarification-autonomous` already does, writing
  `configs/e2e-status-scheduled.gen.json` (git-ignored, removed when the task ends).
- **Adopter seam:** a change to the research flow that stops reports from finishing turns both red.

### D5. Failure evidence and retries

- **A (recommended): `retries: 0` and `trace: "retain-on-failure"` in `playwright.config.ts`,** and `KEEP_STACK_UP=1` on
  the CI step so the failed stack is still there. A failure step writes each container's log beside the traces and uploads
  them. Cost: a one-off network failure is red until someone re-runs it.
- **B: keep two retries.** The second attempt meets used mock replies and an extra run, so its result means little.
- The journey step times out at 25 minutes and the job at 30, so a hang still uploads logs. Both are guesses until
  measured.
- **Adopter seam:** local runs already had no retries. They now also keep a trace when a test fails.

### D6. An unreliable journey before the job is required

- **A (recommended): file it as an ordinary issue naming the job, without `class:flake`,** until the job joins `Required`.
  `AGENTS.md` § 5 already limits the rule to required jobs; one sentence in `.agents/protocol.md` § 4 says it there too.
- **B: label it as today.** One unreliable journey then blocks every merge, as if the job were required.
- **Adopter seam:** do nothing and the protocol as written tells you to add the label, which blocks everyone.

## Proposed condition for joining Required

For the owner to rule on later: the `Journeys` job succeeds on attempt 1 in 20 consecutive completed `Repository CI` runs
on `main`, and its median time over those runs is at most the Go job's. A failure or a re-run restarts the count; a
cancelled run is not counted. Joining needs its own approved gate-file change.

## Risks / Trade-offs

- **Hosted Linux is untried.** The sandbox container needs the Docker socket to exist, not to be writable, to start
  (`cmd/semteams/sandbox/main.go:42-50`), so it should start there. Task 3.1 is the proof.
- **Downloads during the build** (Gradle, Node, Go, Docker CLI) can fail. That is a red check, not a blocked merge.
- **#517 overlap.** #517 may have to edit text inside the two report specs, whose file names this change owns. This branch
  merges `main` after #517 lands and before implementing, so git meets the rename once.
- **Public logs.** The repository is public, so uploaded traces and logs are too. They hold fixture data only.

## Migration Plan

Merge after #517. To roll back, delete the job and its entry in `TestCIWorkflowGate`.

## Open Questions

None beyond the decisions above.
