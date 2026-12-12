## ADDED Requirements

### Requirement: Operator retry continues in a linked run

An operator `retry` decision on a paused failed loop SHALL spawn the retried loop inside a new run, keyed by the
failed loop's ID and linked to the failed run by `agent.run.parent-entity-id`. The new run SHALL move to `executing`
only after the retry task is published. The failed run SHALL stay `failed`, and a retry whose run cannot be minted SHALL
publish no task.

#### Scenario: Retried research chain completes its own run

- **WHEN** a research planner loop fails, its run moves to `failed`, and the operator posts `verb: "retry"` for that loop
- **THEN** the retried planner carries `agent.run.entity-id` naming the run keyed by the failed loop's ID
- **AND** that run carries `agent.run.parent-entity-id` naming the failed run
- **AND** once the reviewer approves and the coordinator answers, that run reaches `completed` and a `user.response`
  with the answer is delivered, while the failed run stays `failed`

#### Scenario: Retry that cannot mint its run spawns nothing

- **WHEN** minting the retry's run fails
- **THEN** the decision returns an error and no task is published on `agent.task.*`
