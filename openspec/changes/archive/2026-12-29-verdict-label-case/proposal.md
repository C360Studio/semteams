# Read the review overlay's `Verdict:` label as the merge gate does

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:566d7eb38a8d

Track: quick. It edits one parser, `ui/src/lib/server/work/githubSource.ts`, its Vitest file, and the text of one
existing Requirement in one capability (`observable-work`): no new Requirement, no gate file (protocol § 2 *Gate
files*), no exported surface, and no boot-path, durability or ack behavior.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Only the exact spelling `Verdict:` counts as the label (recommended).** `verdict:` and `VERDICT:` lines are ignored
  everywhere the `/work` review overlay looks for a verdict; the value stays case-insensitive (`Verdict: approve`
  passes). You will see two changes. A review whose only label is lowercase shows `unknown` instead of `current`. A
  review that approves and also has `ateam mutate`'s output line (`verdict: detection (...)`) pasted outside a code
  fence shows `current` instead of `unknown`. Changing only the approval check would fix the first case and leave the
  second disagreeing with `Merge check`.
- **A later comment that names a reviewer but has only a lowercase label still shows `unknown` (recommended).** The gate
  skips such a comment and keeps the earlier approval; the overlay already treats any reviewer-named comment it
  cannot parse as `unknown`. Keeping that errs toward "look at the pull request", never toward a false approval.
- **Old `<!-- semteams-review-record -->` comments keep their lowercase `verdict:` field (recommended).** They are a
  SemTeams format the gate never read, and existing pull requests carry them.
- **The Requirement's rules move into scenarios (recommended).** `task spec:check` refuses a changed Requirement whose
  text is over 500 characters, and this one is about 5,000. Its text shrinks to a summary and its other rules move into
  ten new scenarios with their meaning unchanged, beside one new scenario for the label; all existing scenarios stay.
  The label rule is the only change of behavior. The alternative is several new Requirements: the same text to
  re-read, plus a `design.md`.

## Why

Since ateam `v0.4.17` (ateam#677) the merge gate counts only a capitalised label: the pinned `v0.7.2` uses
`strings.CutPrefix(strings.TrimSpace(l), "Verdict:")` (`internal/review/gate.go:1228-1236`, `recordVerdicts`) and
compares the value with `strings.EqualFold` (`:1219`). The overlay compares the label case-insensitively in
`ateamGateApproves` (`githubSource.ts:817`) and `VERDICT_LINE_RE` (`:649-650`), so `/work` can show a review as `current`
that `Merge check` fails, and the reverse. #448 says no routine trigger is known; `ateam mutate` prints one
(`internal/mutate/mutate.go:529`), and developers paste that output into pull request comments (for example, inside a
fence, on PR #471).

## What changes

- `ateamGateApproves` and `VERDICT_LINE_RE` match `Verdict` exactly. The second also decides which comments look like a
  review record, so a comment whose only such signal is a lowercase `verdict:` line no longer makes the review `unknown`.
- The `observable-work` Requirement states the label rule and cites the pinned gate, in the shape described above.

## Non-goals

- Any other difference between the overlay and the gate, the run-verdict parser (`ui/src/lib/utils/verdict.ts`), or any
  ateam change.

## Impact

- `/work` agrees with `Merge check` on which lines are verdicts. No API, type or stored-data change.

Closes #448.
