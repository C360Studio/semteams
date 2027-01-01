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
