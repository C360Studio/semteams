## MODIFIED Requirements

### Requirement: Read-only boundary

The work lens SHALL NOT change GitHub or the portfolio, and `/api/work/*` SHALL NOT expose any write verb. The only records it writes are
tasks, GitHub handles (`native-tasks`), goals and links to goals (`work-goals`), which SemTeams itself holds, through the backend's routes. The browser SHALL read work only
through the product read API, which enforces repository and run scoping, and SHALL NOT connect to NATS or hold admin credentials.

#### Scenario: What the lens offers on a GitHub item

- **GIVEN** an open GitHub item with a linked run, from the fixture or the live source
- **WHEN** a person uses every control the lens offers on it
- **THEN** no issue, pull request, label, milestone or Project field changes
- **AND** reading a run's evidence, answering an approval or a question, and a work-scoped prompt go through the runtime's own routes, and move no card

#### Scenario: Card drag

- **GIVEN** a card on the work board
- **WHEN** the operator drags it to another column
- **THEN** no run, issue or Project field SHALL change
- **AND** the card SHALL return to the column its source status places it in

#### Scenario: A write to the work API

- **GIVEN** a person with the admin role on all programs
- **WHEN** they send `POST`, `PUT`, `PATCH` or `DELETE` to any `/api/work/*` address
- **THEN** the answer is 405 and nothing changes
