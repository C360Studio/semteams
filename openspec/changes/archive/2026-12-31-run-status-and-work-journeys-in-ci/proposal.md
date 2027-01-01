# Run four browser journeys in CI, outside Required

Approved-by: Coby Leuschke (2026-12-31) sha256:cc313f9b8f33

Track: `design`: the change adds a Requirement and edits `.github/workflows/ci.yml`, a gate file, so the owner approves
it, not a judge. Closes #507 (PR #518). Scope is the owner decisions of 2026-12-31 on #507.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Every ready pull request and every merge to main also runs four journeys in a real browser against the fake model. A
  failure shows as a red check but does not stop a merge, and auto-merge does not wait for it. The other option is a
  separate workflow: a release tag would not wait for it, but requiring it later means a second required check to maintain.
- Each of the three groups (work pages, requested report, scheduled report) gets its own fresh set of containers. Two
  groups could share one and save a start-up, but a failure in one could then disturb the other.
- The work pages are checked on loading, switching to the table, and opening an item from a card. The longer existing
  work journey, which also walks the run board you are replacing, stays out of this check.
- The requested-report journey today stops once planning starts. It will now wait for the finished report and check that
  the report cites evidence, the same as the scheduled one. Neither looks at page layout.
- A failed journey is no longer retried automatically. A retry would reuse containers the first attempt already changed,
  and would hide an unreliable test. This applies to every browser journey run in CI.
- While the check is not required, an unreliable journey gets an ordinary issue, without the label that stops all merges.
  Without this rule, one unreliable journey would block every pull request through a check that is meant not to block.
- Proposed condition for making the check required, for you to rule on later: 20 merges to main in a row pass it on the
  first try, and its typical time is no longer than the Go check's. Approving this records the condition only. I
  have filed no issue to track it.

## Why

No browser journey runs in any gate, so a change that breaks the work pages or the status report can merge with every
check green. It is then found by hand, with every merge since the last manual run as a suspect.

## What changes

- `.github/workflows/ci.yml`: a `Journeys` job beside Go, UI and Governance. On failure it uploads the browser trace and
  the container logs.
- `ui/Taskfile.yml`: one task per status report journey, both added to the full sweep, and one task that runs the CI set.
- `ui/e2e/agentic/`: `qualify-interactive-pulse` becomes `status-requested`, `qualify-scheduled-pulse` becomes
  `status-scheduled`, and they share one report check. Small edits to two existing work page tests.
- `ui/playwright.config.ts`: no retries, and a trace kept for every failure.
- `test/contract/workflow_gate_test.go` and the documents that list the CI jobs.

Merge order: #494, #467, #517, then this. #517 renames the command, rule, fixture and prompts, and the journeys are
written against what it lands.

**Time:** not measured. The Go job, the longest today, took 7m00s on 2026-12-31 (run 53015124004). The new job builds
four images with no cache, so it may be longer. That would delay a release tag, which waits for the whole run, but not a
merge. The pull request will carry the measured time.

## Non-goals

- Joining `Required`, which is a later owner decision and a separate change.
- The layout of Runs and Chat, item goals, documents and cost, the Status page, `/graph` and `/admin/flows`.
- The product rename (#517), and tasks for the other specs that have none.
- Runtime, pack or `configs/` changes, real-model calls, and image caching.
