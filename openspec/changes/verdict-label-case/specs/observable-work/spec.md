## MODIFIED Requirements

### Requirement: Structured builder claim, review parity, and decision/hold gate overlays

SemTeams SHALL derive `claim`, `review` and `gate` overlays on each work item from repository-protocol records, as the
scenarios below define, without introducing a separate agent message bus or mutating GitHub state. None of them SHALL
alter the item's board column (`column`) or Project status (`pm_status`). The `review` overlay SHALL read an ATeam
record's `Verdict:` label as ATeam's merge gate does: the label is case-sensitive and the value is not.

#### Scenario: Builder claim sources

- **GIVEN** a work item with an active claiming pull request or an issue assignee
- **WHEN** the source derives the builder claim baton (`claim`)
- **THEN** it SHALL be `agent-pr` when the branch prefix is `claude/`, `codex/`, or `gemini/` or `implemented-by` names an
  agent persona, `human-pr` for any other claiming pull request, and `assignee` for an issue assignee
- **AND** it SHALL include the pull request reference, draft status, `implemented-by` attribution, and declared
  stop-point when present

#### Scenario: Agent draft pull request claim with declared stop-point

- **GIVEN** a work item linked to an open draft pull request on branch `claude/gh312-mqtt-nats-research` declaring a
  stop-point
- **WHEN** the work item renders on the board, table, and overview panel
- **THEN** the builder claim baton SHALL render as `known` with vendor `claude`, the pull request reference, draft
  status, and the declared stop-point
- **AND** the work item's column SHALL remain determined solely by its GitHub Project status or GitHub field fallback

#### Scenario: Review status values

- **GIVEN** an active pull request with a `HEAD` commit SHA
- **WHEN** the source compares `HEAD` against the latest structured `Review request` and the effective `Review record`
- **THEN** the review baton (`review`) SHALL report `not_requested`, `requested`, `current`, `stale`, or
  `changes_requested`, along with `reviewed-by` and reviewer-lane attribution
- **AND** `current` SHALL mean the effective `Review record` passes at `HEAD`
- **AND** `stale` SHALL mean commits landed after the latest `Review record` without a newer request at `HEAD`
- **AND** `changes_requested` SHALL mean the effective `Review record` at `HEAD` reports blocking findings or `REQUEST
  CHANGES`

#### Scenario: Stale cross-agent review record after follow-up commit

- **GIVEN** a work item whose active pull request has `head_sha` `a1b2c3d` and whose latest `Review record` comment was
  recorded at commit `9988776`
- **WHEN** the work item renders on the board, table, and overview panel
- **THEN** the review baton SHALL render as `known` with status `stale`
- **AND** the overview panel SHALL display both the `HEAD` SHA and the stale `Review record` SHA

#### Scenario: Accepted review record formats

- **GIVEN** pull request comments read outside CommonMark `0..3`-space fenced code blocks and `>` blockquotes
- **WHEN** the source looks for review records and requests
- **THEN** it SHALL accept ATeam's canonical record: `reviewed-by:`, `(Re-)Reviewed at <sha>`, and `Verdict:`
- **AND** in place of `reviewed-by:` it SHALL accept an `Independent Cross-Agent Review` markdown heading naming a single
  agent vendor `claude`, `codex`, or `gemini`
- **AND** it SHALL accept historical `<!-- semteams-review-request -->` and `<!-- semteams-review-record -->` markers

#### Scenario: ATeam upstream review record and historical SemTeams marker compatibility

- **GIVEN** a pull request carrying an ATeam review record comment with vendor-identifying `reviewed-by: codex (gpt-6-astra, high)`
  (or an `Independent Cross-Agent Review` heading naming `<vendor>`), `(Re-)Reviewed at <sha>`, and `Verdict: APPROVE` or
  `Verdict: REQUEST CHANGES` outside `0..3`-space code fences and `>` blockquotes
- **WHEN** `parseReviewComments` inspects the pull request's comments alongside historical `<!-- semteams-review-* -->`
  comments
- **THEN** ATeam's `APPROVE` and `REQUEST CHANGES` verdicts SHALL map to `pass` and `blocking` respectively at the
  single designated `<sha>` (ignoring fenced examples and quoted replies, and rejecting vendor-less headings,
  non-`Reviewed at` SHA lines, or ambiguous multi-commit comments)
- **AND** valid historical `<!-- semteams-review-request -->` and `<!-- semteams-review-record -->` comments outside
  code and blockquotes SHALL continue to parse to the same result

#### Scenario: Exact approval, as ATeam's merge gate reads it

- **GIVEN** an ATeam record and the pinned merge gate (`C360Studio/ateam` `v0.7.2` `internal/review/gate.go`
  `gateVerdict()` and `recordVerdicts()`)
- **WHEN** the source maps the record's verdict
- **THEN** it SHALL map to `pass` only when the original comment body carries exactly one `Verdict:` line outside code
  fences (ATeam `unfencedLines()` fence rule) and the parser's own scan also finds exactly one
- **AND** that line, trimmed of Go `strings.TrimSpace` whitespace (including U+00A0 and other Unicode spaces), SHALL be
  `Verdict:` followed by exactly `APPROVE` (value case-insensitive), with inline code and emphasis counted as part of
  the value

#### Scenario: Blocking and unparsed verdict values

- **GIVEN** an ATeam record that is not an exact approval
- **WHEN** the source maps the record's verdict
- **THEN** a value led by `REQUEST CHANGES`, `CHANGES REQUESTED`, `BLOCKING`, or `FAIL` SHALL map to `blocking`
- **AND** any other value SHALL leave the comment unparsed, including conditional or decorated approvals such as `APPROVE
  pending H1`, `APPROVE, but REQUEST CHANGES on H1`, or `APPROVE with nits`
- **AND** more than one `Verdict:` line SHALL leave the comment unparsed

#### Scenario: Lowercase verdict label is not a verdict

- **GIVEN** an ATeam review record at `HEAD` whose only verdict label is `verdict:` or `VERDICT:` (`verdict: approve`)
- **WHEN** the GitHub work source derives the `review` overlay
- **THEN** the record SHALL NOT map to `pass` and the `review` overlay SHALL render as `unknown`, not `current`
- **AND** such a line SHALL count neither as a `Verdict:` line nor as a review-record signal
- **AND** a `Verdict: APPROVE` record at `HEAD` SHALL stay `current` when an unfenced `verdict: detection (...)` line
  stands beside its verdict or is the only review-record signal of a later comment

#### Scenario: Historical marker verdict values

- **GIVEN** a historical `<!-- semteams-review-record -->` marker record
- **WHEN** the source maps its own `verdict:` field
- **THEN** `pass` or `approved` SHALL map to `pass`
- **AND** `blocking`, `changes_requested`, or `fail` SHALL map to `blocking`

#### Scenario: Conditional APPROVE verdict does not pass

- **GIVEN** an ATeam review record at `HEAD` whose only `Verdict:` line is `Verdict: APPROVE pending H1 fix`,
  `Verdict: APPROVE, but REQUEST CHANGES on H1`, ``Verdict: APPROVE `pending verdict tests` ``, ``Verdict: `APPROVE` ``,
  or another value that is not exactly `APPROVE`, or whose body has a second `Verdict:` line indented with U+00A0 or
  another Unicode space
- **WHEN** the GitHub work source derives the `review` overlay
- **THEN** the record SHALL NOT map to `pass` and the `review` overlay SHALL render as `unknown`, not `current`

#### Scenario: Effective record across reviewer lanes

- **GIVEN** valid records at any SHA, each naming lanes (`<name>-reviewer` tokens of its lane line; any other lane text is
  one opaque lane) or, without a lane line, covering all lanes
- **WHEN** the source replays them in comment order, matching ATeam `record()`, which keeps the latest valid record
  whatever commit it names
- **THEN** each lane SHALL keep its latest record, and an all-lanes record SHALL reset every lane
- **AND** the newest surviving blocking record SHALL be effective if any surviving lane record is blocking
- **AND** otherwise the newest surviving record not at `HEAD` SHALL be effective (so the overlay reports `stale`), and
  otherwise the latest record
- **AND** a blocking all-lanes record SHALL remain effective until a newer all-lanes record supersedes it, even after
  every named lane approves

#### Scenario: Blocking reviewer lane survives another lane's approval

- **GIVEN** an open pull request with a `svelte-reviewer` `REQUEST CHANGES` record followed by a `go-reviewer`
  `APPROVE` record, both at `HEAD`
- **WHEN** the GitHub work source derives the `review` overlay
- **THEN** the `review` overlay SHALL render `changes_requested` with reviewer lane `svelte-reviewer`
- **AND** a later `svelte-reviewer` `APPROVE` or all-lanes `APPROVE` record at `HEAD` SHALL make it `current`
- **AND** a later record for the same lane (or an all-lanes record) at an older SHA SHALL make it `stale` or
  `changes_requested`, never `current`
- **AND** an all-lanes `REQUEST CHANGES` record SHALL stay `changes_requested` after both `go-reviewer` and
  `svelte-reviewer` approve at `HEAD`, until a newer all-lanes record supersedes it

#### Scenario: Unparseable review record fails closed to unknown

- **GIVEN** an open pull request whose comments include a valid `APPROVE` record at `HEAD` followed by a comment
  carrying `<!-- semteams-review-record -->` or unquoted ATeam review-record signals whose reviewer identity,
  `Reviewed at <sha>`, or `Verdict:` cannot be parsed unambiguously
- **WHEN** the GitHub work source enriches the pull request and derives baton overlays
- **THEN** `parseReviewComments` SHALL set `review_unparsed: true`
- **AND** the work item lookup SHALL report `partial` with `review_inspected: false` and render the `review` overlay as
  `unknown` rather than retaining an earlier `current` or `known` state

#### Scenario: Which later record clears an unparseable comment

- **GIVEN** a comment carrying `<!-- semteams-review-record -->` or unquoted ATeam review-record signals that fails to
  parse unambiguously
- **WHEN** the source decides whether to set `review_unparsed`
- **THEN** it SHALL set it unless surviving lane state newer than the comment covers it
- **AND** a comment naming lanes SHALL be covered only when every lane it names is
- **AND** a comment naming no lane but carrying a reviewer identity (`reviewed-by:` or an `Independent Cross-Agent
  Review` heading) SHALL be covered only by a newer all-lanes record
- **AND** a comment carrying neither (for example an implementer reply) SHALL be covered by any newer surviving record

#### Scenario: Later valid review record clears an earlier unparseable comment

- **GIVEN** an open pull request whose comments include an unparseable record-shaped comment (for example an
  implementer reply quoting a verdict and commit SHA) followed by a valid `Review record` at `HEAD`
- **WHEN** `parseReviewComments` inspects the comments
- **THEN** it SHALL NOT set `review_unparsed` when the earlier comment carries no reviewer identity and no lane, or
  names only lanes that newer surviving records cover
- **AND** it SHALL keep `review_unparsed: true` when the earlier comment names a reviewer lane (for example
  `svelte-reviewer`) that no newer record covers, or carries a reviewer identity but no lane and no newer all-lanes
  record follows it

#### Scenario: Comment read bounds

- **GIVEN** an open pull request with comments
- **WHEN** the source reads them
- **THEN** it SHALL read sequentially page by page (`page=N`) up to `MAX_PR_COMMENT_PAGES`, so one pull request costs at
  most `MAX_PR_COMMENT_PAGES` x `READ_TIMEOUT_MS`
- **AND** because page-number pagination is not snapshot-consistent, a comment deleted between page reads MAY cause one
  comment to be skipped, while comments added between reads land on later pages and are still read
- **AND** when the last page read is full or `review_unparsed` is set, the source SHALL mark `review_inspected: false`
  (`lookup: "partial"`) and render the `review` overlay as `unknown`

#### Scenario: Review comments span more than one page

- **GIVEN** an open pull request whose first comment page holds `GITHUB_PAGE_LIMIT` comments including an `APPROVE` at
  `HEAD` and whose second page holds a `REQUEST CHANGES` at `HEAD` for the same lane
- **WHEN** the GitHub work source enriches the pull request
- **THEN** it SHALL read the second page and render the `review` overlay as `changes_requested`
- **AND** when every page up to `MAX_PR_COMMENT_PAGES` is full it SHALL mark `review_inspected: false` and render the
  `review` overlay as `unknown`

#### Scenario: Gate overlay sources

- **GIVEN** a work item with labels, dependencies, linked pull requests, or a linked OpenSpec change
- **WHEN** the source derives the decision and hold gate (`gate`)
- **THEN** it SHALL surface `status:needs-decision` owner-docket labels, `status:blocked` labels and `blocked-by`
  dependencies
- **AND** it SHALL surface repository-wide open `class:flake` merge holds on active pull requests
- **AND** it SHALL surface unticked OpenSpec `tasks.md` caveats (`HALT`, `RED`, `BLOCKED`, `WONTDO`, `OPEN-Q`)

#### Scenario: Decision docket and OpenSpec hold gates

- **GIVEN** a work item carrying `status:needs-decision` or linked to an OpenSpec change with an unticked `Hold:` task
  line
- **WHEN** the work item renders on the board, table, and overview panel
- **THEN** the gate overlay SHALL render as `known` with the corresponding `needs-decision` or `openspec-hold` entry and
  reference
