## ADDED Requirements

### Requirement: Engine-portable loaded rule corpus

Every entity rule the product bootstraps load SHALL name the configured organisation as the first segment of its
`entity.pattern`, and every loaded rule action SHALL carry a recorded firing-cap decision: an explicit action
`max_iterations` when the rule can re-enter for one entity, or a stated single-entry reason otherwise. A rule-level
`max_iterations` SHALL NOT be the only statement of a bound. Each condition SHALL hold on the frozen engine without
changing its behaviour.

#### Scenario: A loaded rule omits the organisation

- **GIVEN** a loaded entity rule whose pattern's first segment is `*` or differs from `platform.org`
- **WHEN** the rule-corpus contract tests run
- **THEN** they fail and name the file and the expected pattern

#### Scenario: A re-entering action has no cap decision

- **GIVEN** a loaded rule that can re-enter for one entity and an action without `max_iterations`
- **AND** the rule is not recorded as single-entry with a reason
- **WHEN** the rule-corpus contract tests run
- **THEN** they fail and name the rule and both remedies

#### Scenario: A rule-level bound is stated on its action

- **GIVEN** a loaded rule with a rule-level `max_iterations`
- **WHEN** the rule-corpus contract tests run
- **THEN** its spawning action carries the same bound as an action `max_iterations`
