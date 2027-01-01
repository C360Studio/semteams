## ADDED Requirements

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

#### Scenario: The work starts again in another run

- **GIVEN** a run that carries `run.issue.ref`
- **WHEN** an operator retries its failed loop, or a coordinator inside it decides `research` again
- **THEN** the new run SHALL carry the same `run.issue.ref`

#### Scenario: The earlier run cannot be read

- **GIVEN** a coordinator inside a run, with no reference of its own, whose run cannot be read
- **WHEN** it decides `research` again
- **THEN** the new run SHALL start without a reference and the failure SHALL be logged as an error

### Requirement: Linked runs are the runs recorded for the item

`/work` SHALL resolve a live item's linked runs through `run.issue.ref` facts only, in lower case. A `complete` lookup
means that every run recorded for the item was read. Only then SHALL the page state a count, worded as runs recorded for
the item. Any other lookup SHALL keep the rows it read and its reason, and SHALL state neither a total nor an absence.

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

#### Scenario: The listing is cut short or matches nothing

- **GIVEN** a reference listing that reaches its limit, or that returns no match
- **WHEN** the operator loads the item's linked runs
- **THEN** a listing cut short SHALL keep its rows and say that it was truncated, with no total
- **AND** one with no match SHALL stay unknown and say "No matching run reference was found."

## MODIFIED Requirements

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
- **THEN** any run or coordinator entity carrying that reference in `run.issue.ref`, as a work-scoped prompt records it,
  SHALL resolve to a `LinkedRun` with its execution stage and needs-you state
- **AND** when none matches, the lookup SHALL report `partial` with its reason rather than fabricating "no linked run"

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
