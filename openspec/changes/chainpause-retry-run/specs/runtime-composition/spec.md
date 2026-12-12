## ADDED Requirements

### Requirement: Operator retry continues in a linked run

An operator `retry` decision SHALL start the retry in a new run, linked by `agent.run.parent-entity-id`, at a step
that can finish the chain there: planning for research, the baseline for autoresearch. Nothing SHALL be published
before the retry run is minted and linked, the handoff SHALL be stamped only after publish, and a repeated decision
SHALL never publish into a retry run that has left `dispatched`. The failed run SHALL stay `failed`.

#### Scenario: Retried research planner completes its own run

- **WHEN** a research planner fails, its run is `failed`, and the operator posts `verb: "retry"` for it
- **THEN** a retry run with `agent.run.parent-entity-id` naming the failed run reaches `completed`
- **AND** the coordinator's answer is delivered on the original request's channel, and the failed run stays `failed`

#### Scenario: Retried research gather restarts from planning

- **WHEN** a research gather fails and the operator retries it
- **THEN** a planner is spawned in the retry run, the fan-out and join run under that planner, and the retry run
  reaches `completed`
- **AND** the coordinator's answer is delivered on the original channel, and the failed run stays `failed`

#### Scenario: Retried autoresearch answers through the original coordinator

- **WHEN** an autoresearch step fails and the operator retries it
- **THEN** a baseline is spawned in the retry run, its cap and baseline land on the retry run, and the iterations are
  seeded and dispatched there
- **AND** the retry run reaches `completed`, its approval reaches the original coordinator, and the coordinator's
  answer is delivered on the original channel

#### Scenario: Failed setup spawns nothing

- **WHEN** minting the retry run or writing its parent link fails
- **THEN** the decision returns an error and no task is published

#### Scenario: Repeated decision never publishes into a started run

- **WHEN** the operator repeats `retry` for the same failed loop after its retry run has left `dispatched`
- **THEN** the decision is refused and no task is published
