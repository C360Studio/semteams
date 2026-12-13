## MODIFIED Requirements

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
