## MODIFIED Requirements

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
