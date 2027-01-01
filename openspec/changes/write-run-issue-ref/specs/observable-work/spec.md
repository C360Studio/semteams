## ADDED Requirements

### Requirement: A run started for a work item records the item

When a message starts an agent for a GitHub work item, the run it leads to SHALL carry `run.issue.ref` with that item's
`owner/repo#number`, written in the same operation that creates the run. `ChatBar` SHALL send the reference as
`issue_ref` whenever it sends the `[Work item: ...]` header, and dispatch SHALL NOT read it from the message text. A run
that restarts the same work SHALL carry the same reference. A run started for no work item SHALL carry none.

#### Scenario: A work-scoped prompt starts a run

- **GIVEN** an operator with `C360Studio/semteams#464` open on `/work`
- **WHEN** they send a research request from `ChatBar` and the coordinator decides `research`
- **THEN** the message SHALL carry `issue_ref` `C360Studio/semteams#464` beside its `[Work item: ...]` header
- **AND** the coordinator's loop and the run SHALL each carry `run.issue.ref` with that text

#### Scenario: The work starts again in another run

- **GIVEN** a run that carries `run.issue.ref`
- **WHEN** an operator retries its failed loop, or a coordinator inside it decides `research` again
- **THEN** the new run SHALL carry the same `run.issue.ref`

#### Scenario: A malformed reference

- **GIVEN** a message whose `issue_ref` is not `owner/repo#number`
- **WHEN** it reaches dispatch over HTTP or a channel
- **THEN** dispatch SHALL refuse it with an answer that names `issue_ref`, and no agent loop SHALL start

#### Scenario: The earlier run cannot be read

- **GIVEN** a coordinator inside a run, with no reference of its own, whose run cannot be read
- **WHEN** it decides `research` again
- **THEN** the new run SHALL start without a reference and the failure SHALL be logged as an error

## MODIFIED Requirements

### Requirement: Explicit unknown overlays over scoped reads

Each graph-derived overlay (linked runs, execution stage, needs-you) and each protocol-derived one (builder claim,
cross-agent review, decision/hold gate) SHALL carry an explicit `known`, `none` or `unknown` state. An absence ("no
linked run", "unclaimed", "no review", "no hold gate") SHALL be shown only after a complete, successful,
repository-scoped lookup that inspected the underlying records; a failed, partial or uninspected source SHALL render
`unknown` with its reason.

#### Scenario: Where graph-derived overlays come from

- **GIVEN** a live work item
- **WHEN** its graph-derived overlays are resolved
- **THEN** linked runs SHALL come from `run.issue.ref` graph facts matched on the exact text, and not from the text of any
  prompt
- **AND** the execution stage SHALL come from `agent.run.phase`, and needs-you from `ask_user`, an approval or a park

#### Scenario: Attention is not simulated

- **GIVEN** a work item for which the status report supplies no attention or at-risk finding
- **WHEN** the card and overview render
- **THEN** no attention or at-risk finding SHALL be shown or simulated

#### Scenario: Partial lookup

- **GIVEN** a run lookup that fails or returns a partial result for a work item
- **WHEN** the card and overview render
- **THEN** the linked-run overlay SHALL show unknown
- **AND** it SHALL NOT show "no linked run"

#### Scenario: Uninspected pull request review records

- **GIVEN** a work item whose source does not supply linked pull requests or pull request review records
- **WHEN** the card, table row, and overview render
- **THEN** the review baton overlay SHALL show `unknown` with its reason
- **AND** it SHALL NOT show "no review" or "not requested"

#### Scenario: Live work item run linkage via work-scoped prompt or `run.issue.ref`

- **GIVEN** a work item `owner/repo#number` whose run bindings declare `{ by: "work_item_ref", ref: "owner/repo#number" }`
- **WHEN** `/api/work/items/owner/repo/number/runs` resolves against `/graph/triples`
- **THEN** any run or coordinator entity carrying `run.issue.ref = "owner/repo#number"`, which a run started by a
  work-scoped prompt does, SHALL resolve to a `LinkedRun` with its execution stage and needs-you state
- **AND** a loop that has only the `[Work item: owner/repo#number ...]` prefix on `agent.loop.description` SHALL NOT
- **AND** when nothing matches, the lookup SHALL report `partial` with its reason rather than fabricating
  "no linked run"

#### Scenario: Other items' runs do not make a lookup incomplete

- **GIVEN** more than 50 loops in the deployment, and a work item with one run that carries its `run.issue.ref`
- **WHEN** the item's runs are resolved
- **THEN** that run SHALL be found and the lookup SHALL be `complete`
