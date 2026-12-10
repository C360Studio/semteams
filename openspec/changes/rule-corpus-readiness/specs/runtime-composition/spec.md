## ADDED Requirements

### Requirement: Engine-portable loaded rule corpus

Every entity rule the product bootstraps load SHALL name the configured organisation as the first segment of its
`entity.pattern`, and every loaded rule action SHALL carry an explicit `max_iterations`. A rule-level
`max_iterations` SHALL NOT be the only statement of a bound: the rule's existing action SHALL carry the same value.
Each condition SHALL hold on the frozen engine without changing its behaviour.

#### Scenario: A loaded rule omits the organisation

- **GIVEN** a loaded entity rule whose pattern's first segment is `*` or differs from `platform.org`
- **WHEN** the rule-corpus contract tests run
- **THEN** they fail and name the file and the expected pattern

#### Scenario: A loaded action has no explicit cap

- **GIVEN** a loaded rule action without `max_iterations`
- **WHEN** the rule-corpus contract tests run
- **THEN** they fail and name the file and the action

#### Scenario: A rule-level bound is stated on its action

- **GIVEN** a loaded rule with a rule-level `max_iterations`
- **WHEN** the rule-corpus contract tests run
- **THEN** its existing action carries the same value as an action `max_iterations`
