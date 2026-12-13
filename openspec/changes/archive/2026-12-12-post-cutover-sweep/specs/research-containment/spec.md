## MODIFIED Requirements

### Requirement: Explicit live-pack loop ceilings

Every `publish_agent` action in the live research and autoresearch packs SHALL declare a positive literal
`loop_max_iterations` and document its role budget. The SemTeams `publish_agent` executor SHALL carry the value in the
canonical task; the loop SHALL enforce the smaller of this value and the component ceiling. Budget exhaustion SHALL NOT
be reported as successful research.

#### Scenario: Authored role budget reaches loop intake

- **GIVEN** a live-pack spawn action with an explicit positive ceiling
- **WHEN** the SemTeams `publish_agent` executor publishes its task and public loop intake admits it
- **THEN** the task carries the authored ceiling and the effective loop budget reflects it
- **AND** a lower component ceiling narrows the budget

#### Scenario: A loop exhausts its allowed iterations

- **GIVEN** a loop whose allowed iterations are exhausted without a successful terminal action
- **WHEN** the runtime evaluates the next iteration boundary
- **THEN** it rejects the response at the exhausted boundary and records the existing failed/`max_iterations` outcome
- **AND** a terminal action within the budget retains its existing successful semantics
- **AND** qualification records that the loop may publish a further request before that response-side guard; the configured ceiling is not an exact provider-call limit

#### Scenario: Qualification finds an omitted or invalid budget

- **GIVEN** a live-pack agent spawn whose budget is absent, zero, negative or malformed
- **WHEN** the live-pack qualification runs
- **THEN** it rejects that configuration instead of accepting an implicit component default

### Requirement: Containment claims match enforcement scope

Research guidance SHALL identify clarification as coordinator recovery and SHALL NOT describe per-entity rule counters
as a whole-run ceiling. Containment qualification SHALL verify per-spawn `loop_max_iterations`, schema and pre-mutation
planner fan-out bounds (`1..4` subtopics), and scheduled cron inflight/cooldown/kill-switch behavior,
while recording that cross-loop run-wide retry and cost ceilings remain tracked upstream (`semstreams#383`,
`semstreams#1005`, `semengine#24`).

#### Scenario: Rejection creates a fresh loop identity

- **GIVEN** reviewer rejection spawns another planner and subsequent review passes run under fresh reviewer loop entity IDs
- **WHEN** rule `05-reviewer-rejected-retry` evaluates `max_iterations: 3` across distinct reviewer loop entities
- **THEN** its per-entity counter applies per reviewer entity rather than enforcing a run-wide retry cap across fresh loop identities
- **AND** total-run recovery enforcement remains explicitly documented as an upstream runtime/SemEngine contract
