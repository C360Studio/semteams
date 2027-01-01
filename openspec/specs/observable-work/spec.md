# Observable Work Specification

## Purpose

Define the read-only work lens over GitHub issue-backed work items. GitHub owns work-item identity and fields; the
portfolio document scopes repositories and Project status columns; every overlay read from the runtime carries an
explicit known, none or unknown state; and rule-fired controls on the runs lens render as explained events. The lens
asserts no write path and derives no status from another.
## Requirements
### Requirement: Work lens over GitHub issue-backed work items

SemTeams SHALL present the work items of the configured portfolio as GitHub issue-backed work items on a board and
a table grouped by project, before and independent of any run. GitHub SHALL own work-item identity, body, assignees,
labels and milestone. Both fixture-backed (`WORK_SOURCE=fixture`) and live GitHub (`WORK_SOURCE=github` with
`SEMTEAMS_PORTFOLIO_PATH`) work sources SHALL be served behind `/api/work/*`, and a failed or truncated GitHub read
SHALL answer `failed` or `partial` with a reason and SHALL NOT render an empty board as "no work". Columns SHALL
follow the configured GitHub Projects status field; without a Project the columns SHALL be Todo, In Progress and Done
with unknown metadata left unset. PM status, execution stage and verification SHALL be displayed as separate values and
SHALL NOT be derived from one another.

#### Scenario: Repository without a configured Project

- **GIVEN** a configured repository that has no GitHub Project
- **WHEN** its issues are rendered on the board
- **THEN** cards SHALL be placed in Todo, In Progress or Done from the documented fallback mapping
- **AND** priority and PM status fields with no source SHALL be left unset, not defaulted

#### Scenario: Work item without a run

- **GIVEN** a work item that has never had a linked run
- **WHEN** its overview is opened
- **THEN** purpose, owner, priority, milestone, dependencies and delivery context SHALL render from the issue
- **AND** the execution stage SHALL render as no run or unknown, never as a stage

#### Scenario: Live GitHub enumeration derives baton, review, and gate overlays

- **GIVEN** `WORK_SOURCE=github` and a valid `SEMTEAMS_PORTFOLIO_PATH`
- **WHEN** `/api/work/items?repository=owner/name` or `/api/work/items/owner/name/number` is requested
- **THEN** the server SHALL read issues, linked pull requests, and PR review comments from GitHub and derive `claim`,
  `review`, and `gate` overlays without altering GitHub-owned columns
- **AND** any failed or truncated GitHub read SHALL report `lookup: "failed"` or `"partial"` with its reason rather than
  an empty `complete` result

#### Scenario: Live GitHub Projects v2 status and priority hydration with honest fallback

- **GIVEN** `WORK_SOURCE=github` and a repository in `SEMTEAMS_PORTFOLIO_PATH` declaring `project_board` (`owner`, `number`, `status_field`, and optional `priority_field`)
- **WHEN** `/api/work/items?repository=owner/name` or `/api/work/items/owner/name/number` is requested
- **THEN** the server SHALL read the configured GitHub ProjectV2 single-select `status_field` options and item field values via a bounded read-only GraphQL query and populate ordered board columns, `pm_status`, and `priority`
- **AND** if the Projects v2 GraphQL read fails or the configured status field cannot be resolved, the response SHALL report `lookup: "partial"` with the failure reason, leave `pm_status` and `priority` unset, and fall back to the issue-state columns (`Todo`, `In Progress`, `Done`)

### Requirement: Explicit unknown overlays over scoped reads

Each graph-derived overlay (linked runs, stage, needs-you) and coordination overlay (builder claim, review, hold gate) SHALL
carry `known`, `none` or `unknown`. "No linked run", "unclaimed", "no review" or "no hold gate" SHALL be shown only after
a complete, successful, repository-scoped lookup that inspected the records; a failed, partial or uninspected source SHALL
render `unknown` with its reason. Attention and at-risk findings SHALL be absent until the status report supplies them.

#### Scenario: Partial lookup

- **GIVEN** a run lookup that fails or returns a partial result for a work item
- **WHEN** the card and overview render
- **THEN** the linked-run overlay SHALL show unknown
- **AND** it SHALL NOT show "no linked run"

#### Scenario: Where graph-derived overlays come from

- **GIVEN** a linked run
- **WHEN** its overlays are read
- **THEN** its execution stage SHALL come from `agent.run.phase`, and needs-you from `ask_user`, approval or park
- **AND** attention and at-risk findings SHALL NOT be simulated

#### Scenario: Uninspected pull request review records

- **GIVEN** a work item whose source does not supply linked pull requests or pull request review records
- **WHEN** the card, table row, and overview render
- **THEN** the review baton overlay SHALL show `unknown` with its reason
- **AND** it SHALL NOT show "no review" or "not requested"

#### Scenario: Live work item run linkage via work-scoped prompt or `run.issue.ref`

- **GIVEN** a work item `owner/repo#number` whose run bindings declare `{ by: "work_item_ref", ref: "owner/repo#number" }`
- **WHEN** `/api/work/items/owner/repo/number/runs` resolves against `/graph/triples`
- **THEN** each run entity carrying that reference in `run.issue.ref` SHALL resolve to a `LinkedRun` with its execution stage
  and needs-you state
- **AND** each coordinator loop carrying it, as a work-scoped prompt records it, SHALL resolve to a `LinkedRun` with no run
  entity, unless a listed run has the same instance: then it SHALL be that run's coordinator
- **AND** when none matches, the lookup SHALL report `partial` with its reason rather than fabricating "no linked run"

### Requirement: Read-only boundary

The work lens SHALL NOT mutate GitHub or portfolio work-source state: no drag changes a column, and `/api/work/*` SHALL NOT expose any write verb to create or edit an issue, pull request, label, milestone or Project field. The browser SHALL read work-source records only through the product read API that enforces repository and run scoping, and SHALL NOT connect to NATS or hold admin credentials. Fixture-backed enumeration is served behind that API, and live enumeration (#273) SHALL be served behind the same API when it lands. Inline agentic runtime interactions (inspecting a linked run's trajectory or evidence, resolving a runtime approval/clarification, or sending a work-scoped prompt to the coordinator) SHALL route through the runtime dispatch/loop APIs without altering any work item's GitHub-owned column or Project status.

#### Scenario: Card drag

- **GIVEN** a card on the work board
- **WHEN** the operator drags it to another column
- **THEN** no run, issue or Project field SHALL change
- **AND** the card SHALL return to the column its source status places it in

### Requirement: Rule-fired controls render as explained events

When the runs lens reached from a work item shows a control fired by a rule, it SHALL show the control identity, the
firing entity, the firing fact and its value at spawn, the control's outcome, and the rule identity when the runtime
records it, otherwise an explicit unknown with its reason, so the story answers why the control happened without the
trajectory.

#### Scenario: Ops observer firing

- **GIVEN** a fixture run whose `agent.run.phase` reached a terminal value and fired the ops observer rule
- **WHEN** the operator drills into that run from its work item
- **THEN** the story SHALL show `agent.run.phase` and its value at spawn, the fired control's identity and its outcome
  as one explained event
- **AND** the rule identity SHALL render as unknown with its reason while the runtime does not record it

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

### Requirement: Baton lens filtering on the work view

The `/work` route SHALL provide a URL-backed baton filter (`?baton=all|needs-decision|claimed|review|blocked|ready-to-land`)
that slices visible work items across both board and table views by their coordination state (`Needs decision`, `Active
baton`, `Review queue`, `Held / blocked`, `Ready to land`) while preserving each repository's ordered columns and
keeping empty columns visible.

#### Scenario: Filtering the work board by review queue or ready-to-land

- **GIVEN** a portfolio on `/work` with items across multiple baton states
- **WHEN** the operator selects the `Review queue` (`?baton=review`) or `Ready to land` (`?baton=ready-to-land`) filter
- **THEN** only work items matching that baton state SHALL render inside their GitHub-owned columns
- **AND** switching between `Board` and `Table` views SHALL preserve the active `?baton=` filter in the URL

### Requirement: Inline agentic run workbench in the work item drawer

Once an item's linked runs are loaded and one resolves a `coordinator_loop_id`, `WorkItemOverview` SHALL render a
workbench for the chosen run inside the `/work` drawer: an `Activity | Evidence` tab bar with `TaskStory` and
`RunEvidencePanel`, plus `RunHealthPanel`, `PendingApprovalSection` and `RunWaitingSection` while `taskStore` holds live
state for it. Each such run SHALL be its own option, also when runs share a coordinator. The link to the Runs lens
(`/?task=<loopId>`) SHALL stay.

#### Scenario: Inspecting a linked run's story and evidence inline on `/work`

- **GIVEN** a work item on `/work` whose loaded linked run resolves `coordinator_loop_id`
- **WHEN** the operator loads the item's linked runs in the `/work` drawer
- **THEN** the inline run workbench SHALL render `TaskStory` under the `Activity` tab inside the `/work` drawer, including
  rule-fired control explanations and sub-loop focus navigation
- **AND** selecting the `Evidence` tab SHALL render `RunEvidencePanel` for that run inline, with its raw trajectory, message
  log and run entity graph triples, without leaving `/work`

#### Scenario: A failed run and its retry share a coordinator

- **GIVEN** a failed run and its retry, both recorded for the item, with one `coordinator_loop_id`
- **WHEN** the operator chooses either option
- **THEN** exactly that option SHALL be pressed, and the graph triples SHALL be those of its run entity
- **AND** the failed run's health and waiting panels SHALL NOT show while the retry is chosen

### Requirement: Work-scoped prompt and context chip in ChatBar

When a work item is selected on `/work`, `ChatBar` SHALL display a work-item context chip identifying the selected item's portfolio scope (`Program / Project`) and reference (`owner/repo#number` and title), and submitting a prompt from `ChatBar` while that scope is active SHALL include the work item reference and title in the outbound coordinator message. `/loop`, `/loops` and `/help` are lookups, not prompts, and SHALL be sent as the bare command.

#### Scenario: Sending a work-scoped prompt from `/work`

- **GIVEN** an operator viewing `/work?item=c360studio%2Fsemteams%23312`
- **WHEN** the operator enters a prompt in `ChatBar` and submits it
- **THEN** `ChatBar` SHALL display the `c360studio/semteams#312` context chip before submission
- **AND** the outbound coordinator message SHALL carry the `[Work item: c360studio/semteams#312 — ...]` context header

#### Scenario: A lookup command starts no agent

- **GIVEN** an operator with a work item selected, with an artifact attached, or with neither
- **WHEN** they submit `/loop`, `/loop <loop_id>`, `/loops` or `/help` from `ChatBar`
- **THEN** the sent message SHALL be that command with no `[Work item: ...]` header and no artifact text
- **AND** no agent loop SHALL start
- **AND** `ChatBar` SHALL show the text of the answer until the operator closes it or sends another message
- **AND** an attached artifact SHALL stay attached

#### Scenario: Team commands keep the work item

- **GIVEN** an operator with a work item selected
- **WHEN** they submit `/status`, `/research` or `/optimize` from `ChatBar`
- **THEN** the sent message SHALL keep the leading `[Work item: ...]` header, with the command after it

### Requirement: A run started for a work item records the item

When a message that opens with a valid `[Work item: owner/repo#number ...]` header creates a coordinator loop, the loop
and the run it leads to SHALL each carry `run.issue.ref` with that reference in lower case, written in the operation that
creates them. A run that restarts the same work SHALL carry the same reference. Other text, and loops of other roles,
SHALL record none.

#### Scenario: A work-scoped prompt starts a run

- **GIVEN** a research request that opens with `[Work item: C360Studio/semteams#464 — ...]`, sent from `ChatBar` or as an
  HTTP message with only that text
- **WHEN** the coordinator decides `research`
- **THEN** the coordinator's loop and the run SHALL each carry `run.issue.ref` `c360studio/semteams#464`
- **AND** `/work` SHALL resolve that run for the item, whichever case its repository is spelled in

#### Scenario: Which headers count

- **GIVEN** a header with a program and project, with a title only, or with neither
- **WHEN** it opens the prompt of a coordinator loop
- **THEN** its reference SHALL be recorded
- **AND** a header that is malformed, or that follows other text, SHALL record nothing

#### Scenario: A message continues a loop that is still working

- **GIVEN** a coordinator loop that is still working, with a reference or with none
- **WHEN** a message that opens with another item's header is sent to it with `reply_to`
- **THEN** the loop's `run.issue.ref` SHALL stay as it was

#### Scenario: The work starts again in another run

- **GIVEN** a run that carries `run.issue.ref`
- **WHEN** an operator retries its failed loop, or a coordinator inside it decides `research` again
- **THEN** the new run SHALL carry the same `run.issue.ref`

#### Scenario: The earlier run cannot be read

- **GIVEN** a coordinator inside a run, with no reference of its own, whose run cannot be read
- **WHEN** it decides `research` again
- **THEN** the new run SHALL start without a reference and the failure SHALL be logged as an error

### Requirement: Linked runs are the runs recorded for the item

`/work` SHALL resolve a live item's linked runs through `run.issue.ref` facts only, in lower case. A coordinator SHALL be
paired with the run that has its own loop ID, never with a run it only belongs to. A `complete` lookup means that every
recorded run was read. Only then SHALL the page state a count, of runs recorded for the item. Any other lookup SHALL keep
its rows and reason, and state neither a total nor an absence.

#### Scenario: One run is recorded and an older one is not

- **GIVEN** an item with run A, whose loop only opens with its Work item header, and run B, which carries its `run.issue.ref`
- **WHEN** the operator loads the item's linked runs
- **THEN** only B SHALL be listed
- **AND** the page SHALL say "1 run recorded for this item."

#### Scenario: A coordinator that started no run

- **GIVEN** a coordinator loop that carries the item's reference and answered directly
- **WHEN** the operator loads the item's linked runs
- **THEN** its row SHALL be listed with its reason, and the lookup SHALL be `partial`
- **AND** neither the page nor the board SHALL count it as a run

#### Scenario: A reply names the item inside a run recorded for no item

- **GIVEN** a run with no reference, and a clarification reply to it that opens with the item's header and is answered directly
- **WHEN** the operator loads the item's linked runs
- **THEN** the reply's coordinator SHALL be listed with no run and not counted, and the lookup SHALL be `partial`
- **AND** the run it answered SHALL NOT be listed

#### Scenario: A reply names the item inside a run of the same item

- **GIVEN** a run recorded for the item, and such a reply to it that the listing returns first
- **WHEN** the operator loads the item's linked runs
- **THEN** the run SHALL keep its own coordinator, evidence and link
- **AND** the reply's coordinator SHALL be a second row with no run

#### Scenario: The listing is cut short or matches nothing

- **GIVEN** a reference listing that reaches its limit, or that returns no match
- **WHEN** the operator loads the item's linked runs
- **THEN** a listing cut short SHALL keep its rows and say that it was truncated, with no total,
  and a row with no run SHALL say that none was read
- **AND** one with no match SHALL stay unknown and say "No matching run reference was found."

