# Tasks: read the `Verdict:` label as the merge gate does (#448)

## 1. Approval

- [ ] 1.1 Approve `proposal.md` by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` with the digest `task spec:queue` prints, removing this hold in the same edit. Touches no gate file, so a judge may rule it under hold-my-beer. Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 In `ui/src/lib/server/work/githubSource.test.ts`, add or change tests, expected values taken from ateam `v0.7.2` `internal/review/gate_test.go:930-945,1058-1060`: a record whose only label is `verdict:` or `VERDICT:` is `review_unparsed`; `Verdict: approve` passes; an approval and a `REQUEST CHANGES` record each beside an unfenced `verdict: detection (...)` line keep their verdict; an approval followed by a comment whose only signal is a lowercase `verdict:` line stays `current`; an approval followed by a reviewer-named comment with only a lowercase label is `unknown`; legacy marker records still parse. Each changed test cites the Requirement. Acceptance: the new cases fail on the unchanged source, with the output quoted in the PR.
- [ ] 2.2 In `ui/src/lib/server/work/githubSource.ts`, match the label `Verdict` case-sensitively in `ateamGateApproves` and `VERDICT_LINE_RE`, and update the comments that cite the old gate commit for this rule. Acceptance: 2.1 passes; restoring either old match alone (a `cp` copy checked with `shasum -a 256`) makes a 2.1 case fail.

## 3. Gates, review and archive

- [ ] 3.1 Run `task validate` on a clean tree. Acceptance: result quoted in the PR's `Review request`; request a cross-agent `svelte-reviewer` review.
- [ ] 3.2 After the approving review record, archive this change (`openspec archive verdict-label-case`) in one documents-only commit that ticks every task above. Acceptance: `task spec:check` passes with `archived tasks: ok`.
