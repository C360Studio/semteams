## ADDED Requirements

### Requirement: Engine-portable loaded rule corpus

Every entity rule the product bootstraps load SHALL name the configured organisation as the first segment of its
`entity.pattern`, and every loaded rule action SHALL carry an explicit `max_iterations`. A rule-level
`max_iterations` SHALL NOT be the only statement of a bound: the rule's existing action SHALL carry the same value.
Each condition SHALL be accepted by the frozen engine. An explicit value equal to the default or to the rule's own
bound SHALL leave frozen behaviour unchanged; an explicit 0 SHALL lift the frozen engine's per-entity limit of three
firings, so the action keeps firing on every entry.

#### Scenario: A loaded rule omits the organisation

- **GIVEN** a loaded entity rule whose pattern's first segment is `*` or differs from `platform.org`
- **WHEN** the rule-corpus contract tests run
- **THEN** they fail and name the file and the expected pattern

#### Scenario: A loaded action has no explicit cap

- **GIVEN** a loaded rule action without `max_iterations`
- **WHEN** the rule-corpus contract tests run
- **THEN** they fail and name the file and the action

#### Scenario: A fourth pause/resume round on one run proceeds

- **GIVEN** one run entity that enters and leaves a clarification or tool-approval pause/resume rule five times
- **WHEN** the frozen evaluator runs those rules with their explicit `max_iterations: 0`
- **THEN** every action of those rules fires on all five entries
- **AND** an action with an explicit `max_iterations: 3` still stops after three

#### Scenario: A rule-level bound is stated on its action

- **GIVEN** a loaded rule with a rule-level `max_iterations`
- **WHEN** the rule-corpus contract tests run
- **THEN** its existing action carries the same value as an action `max_iterations`
