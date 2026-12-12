## ADDED Requirements

### Requirement: Composed stack restart keeps state on the same store

The product SHALL, when stopped and booted as a fresh composition on the same JetStream store, read back the loop and
run facts and the stored rule set the previous boot persisted, SHALL start without a stream or consumer conflict, and
SHALL complete new work successfully after the restart.

#### Scenario: State written before a restart reads back after it

- **GIVEN** a booted product that completed a loop and its run, and a stored rule that differs from its file default
- **WHEN** the product is stopped and a fresh composition boots on the same broker store
- **THEN** the first loop's persisted record and the loop and run facts read back unchanged, and the stored rule, not the file default, is in effect
- **AND** startup succeeds with no stream or consumer conflict

#### Scenario: The restarted product completes new work

- **GIVEN** a product restarted on the same store
- **WHEN** a new loop is submitted
- **THEN** the loop's own state is `complete`; a failed or cancelled loop does not satisfy this scenario
