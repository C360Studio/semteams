## ADDED Requirements

### Requirement: Repository CI runs the mock-LLM journeys outside Required

`Repository CI` SHALL run a `Journeys` job on every push to `main` and every non-draft pull request targeting `main`. The
job SHALL run `task ui:test:e2e:ci` against the mock-LLM Docker stack, without automatic retries and without a paid
model or live provider call. `Required` SHALL NOT depend on `Journeys`.

#### Scenario: The four journeys run

- **GIVEN** a non-draft pull request targets `main`
- **WHEN** the `Journeys` job runs
- **THEN** the work table loads and lists the items the work board lists
- **AND** the work board loads and a card opens the item panel
- **AND** a requested status report finishes as a completed run whose report cites at least one source
- **AND** a scheduled status report does the same, started by the schedule alone

#### Scenario: A failed journey is visible and does not block

- **GIVEN** a journey fails
- **WHEN** the run completes
- **THEN** `Journeys` fails and uploads the Playwright trace and the container logs
- **AND** `Required` reports the result of the Go, UI and Governance jobs only

#### Scenario: A draft skips the journeys

- **GIVEN** a draft pull request targets `main`
- **WHEN** `Repository CI` runs on it
- **THEN** the `Journeys` job is skipped, and its name marks it as skipped
