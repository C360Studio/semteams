## ADDED Requirements

### Requirement: A stop signal bounds startup only

The product SHALL start its services under a context that ends on SIGINT or SIGTERM, and SHALL then stop the rule
manager and the services under separate fresh bounded contexts. Each absorbed agent-runtime component and the milestone
service SHALL do its setup under the context given to `Start`, and SHALL run its continuing work under its own context,
which only a failed start's rollback or `Stop` ends.

#### Scenario: A stop signal arrives while a component is starting

- **GIVEN** a boot in which one component's `Start` waits until its context ends
- **WHEN** the stop signal arrives
- **THEN** startup fails, and its rollback may stop started services before the start call returns
- **AND** the product then stops the rule manager and after it the services, each under a fresh bounded context
- **AND** the process reports the startup error and does not exit with success

#### Scenario: The start context ends after a completed start

- **GIVEN** a started `agentic-loop`, `agentic-dispatch`, `agentic-model`, `agentic-tools` or milestone service
- **WHEN** the context given to its `Start` ends
- **THEN** its consumers' handler contexts stay live and its background work continues
- **AND** `Stop` ends them after asking its consumers to drain

#### Scenario: The start context ends during a start

- **GIVEN** one of those components acquiring its resources
- **WHEN** the context given to its `Start` ends, even as the last acquisition succeeds
- **THEN** `Start` returns that context's own error, a deadline as a deadline, and its rollback releases what it acquired
- **AND** each rollback has one fresh five-second budget shared by its cleanup steps, with no such time guaranteed to an individual delivery
- **AND** a handle the rollback could not release within its budget is kept for a later `Stop`
- **AND** the component does not report itself running
- **AND** a delivery already being handled is not cancelled before the rollback begins
