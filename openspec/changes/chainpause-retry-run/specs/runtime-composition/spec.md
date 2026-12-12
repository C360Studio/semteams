## ADDED Requirements

### Requirement: Operator retry continues in a linked run

An operator `retry` SHALL start a new run R, keyed by a UUIDv5 of the failed loop, whose origin is `loop(R)` and whose
`agent.run.parent-entity-id` names the failed run. R SHALL start at planning (research) or the baseline (autoresearch)
with parent loop C, the root coordinator, and SHALL be stamped handed off only after publish. Invalid input or a failed
mint or link SHALL publish nothing. A repeat SHALL never publish into an R that left `dispatched`.

#### Scenario: Retried research planner completes its own run

- **WHEN** a research planner fails, its run is `failed`, and the operator posts `verb: "retry"` for it
- **THEN** a retry run whose origin is its own entry loop and whose parent link names the failed run reaches `completed`
- **AND** the coordinator's answer is delivered on the original request's channel, and the failed run stays `failed`

#### Scenario: Retried research gather restarts from planning

- **WHEN** a research gather fails and the operator retries it
- **THEN** a planner is spawned in the retry run, the fan-out and join run under that planner, and the retry run
  reaches `completed`
- **AND** the coordinator's answer is delivered on the original channel, and the failed run stays `failed`

#### Scenario: Retried autoresearch keeps its state and replies on the retry run

- **WHEN** an autoresearch baseline or a lineage-only step fails and the operator retries it
- **THEN** a baseline is spawned in the retry run, its cap and baseline land on the retry run, and the iterations are
  seeded and dispatched there
- **AND** an approved result, a mid-run clarification or a second failure is delivered on the original channel

#### Scenario: Root coordinator resolved through the parent-run chain

- **WHEN** the failed loop belongs to an earlier retry run
- **THEN** the handler follows `agent.run.parent-entity-id` for at most 32 hops to the root run whose single
  same-authority origin is a coordinator that decided the matching pack, and refuses otherwise

#### Scenario: Invalid input or failed setup spawns nothing

- **WHEN** the failed loop has no single live retryable role, a failed outcome or a single anchor, or minting the retry
  run or writing its parent link fails
- **THEN** the decision returns an error (HTTP 400 for invalid input) and no task is published

#### Scenario: Repeated decision never publishes into a started run

- **WHEN** the operator repeats `retry` for the same failed loop after its retry run has left `dispatched`
- **THEN** the decision is refused with HTTP 409 and no task is published
