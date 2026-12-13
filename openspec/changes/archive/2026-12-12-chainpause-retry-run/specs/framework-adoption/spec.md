## MODIFIED Requirements

### Requirement: Autoresearch returns use the run's authoritative origin

SemTeams SHALL deliver approved results, descended clarification and non-budgeted failure reports through the
existing run origin using native typed coordinator ancestry, without moving iteration-state ownership or requiring
SemStreams changes. An operator retry run SHALL be its own origin, and a parent link alone SHALL never authorize
forwarding.

#### Scenario: Approved result preserves current run association

- **GIVEN** an autoresearch run completed after reviewer approval
- **AND** its origin coordinator also carries an older inherited run anchor
- **WHEN** the category return rules publish the result coordinator
- **THEN** native parent and run identifiers name the current run's origin loop
- **AND** the run's existing origin and terminal phase remain unchanged
- **AND** typed dispatch delivers the reply to that origin's user channel

#### Scenario: Return authorization and failure accounting

- **GIVEN** a category source emits a return fact
- **WHEN** the run is evaluated for forwarding
- **THEN** exactly one source and one canonical same-authority, same-instance origin are required
- **AND** approved, clarification and failure facts require completed, executing and failed phases respectively
- **AND** a cancelled run does not qualify
- **AND** a budgeted execute failure consumes its existing iteration budget without producing a run-failure reply

#### Scenario: Existing state and replay semantics remain explicit

- **GIVEN** the run owns its cap, journal, empirical best and stop state
- **WHEN** result handoff or persisted rule-state replay occurs
- **THEN** it does not rearm the iteration driver or duplicate a persisted return action
- **AND** configured caps above three remain governed by the run cap
- **AND** no transactional publication guarantee is asserted across a publication/state-persistence crash


#### Scenario: Linked retry run returns through its own entry step

- **GIVEN** an operator retry run R whose origin is its own self-rooted `autoresearch-baseline` loop
  (`agent.loop.run` equals R, parent loop is the original coordinator C, `agent.run.parent-entity-id` names the failed run)
- **WHEN** R reaches an approved result, a descended clarification or a non-budgeted failure
- **THEN** the unchanged same-instance return rules stamp the reply on R's origin loop
- **AND** a result, clarification or failure coordinator is published with parent and run identifiers naming R
- **AND** typed dispatch delivers the reply to C's user channel
- **AND** no return fact is written on C or on the failed run
