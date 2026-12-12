## ADDED Requirements

### Requirement: Composed stack restart keeps state on the same store

The product SHALL, when stopped and booted as a fresh process on the same JetStream store, read back the loop, run
and rule state the previous boot wrote, without a stream or consumer collision, and SHALL accept new work after the
restart.

#### Scenario: State written before a restart reads back after it

- **GIVEN** a booted product that ran a loop and a run to a terminal state and holds a stored rule set
- **WHEN** the product is stopped with `StopAll` and a fresh composition boots on the same broker store
- **THEN** the loop and run entities read back with the same triples, and the stored rule set is in effect
- **AND** no boot error names an existing stream or consumer

#### Scenario: The restarted product accepts new work

- **GIVEN** a product restarted on the same store
- **WHEN** a new loop is submitted
- **THEN** it runs to a terminal state

### Requirement: One broker image across tests and stacks

The Docker stacks (`ui/docker-compose.dev.yml`, `ui/docker-compose.agentic-e2e.yml`) SHALL run the NATS image named,
with its digest, in `internal/natstest/nats-image`.

#### Scenario: A stack pin drifts from the test pin

- **GIVEN** a compose file whose `nats` service image differs from the `internal/natstest/nats-image` line
- **WHEN** the contract tests run
- **THEN** a test fails naming the file and both images
