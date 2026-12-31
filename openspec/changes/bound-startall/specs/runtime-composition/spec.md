## ADDED Requirements

### Requirement: A stop signal bounds startup only

The product SHALL start its services under a context that ends on SIGINT or SIGTERM, and SHALL stop the rule manager
and the services under fresh bounded contexts whether startup completed or was interrupted. Each absorbed agent-runtime
component and the milestone service SHALL do its startup work within the context given to `Start` and SHALL run its
continuing work until `Stop`, so ending that context after `Start` returned stops nothing.

#### Scenario: A stop signal arrives while a component is starting

- **GIVEN** a boot in which one component's `Start` waits until its context ends
- **WHEN** the stop signal arrives
- **THEN** startup ends, the rule manager is stopped and then the services, each under a fresh bounded context
- **AND** the process reports the startup error and does not exit with success

#### Scenario: The start context ends after a completed start

- **GIVEN** a started `agentic-loop`, `agentic-dispatch`, `agentic-model`, `agentic-tools` or milestone service
- **WHEN** the context given to its `Start` ends
- **THEN** its consumers' handler contexts stay live and its background work continues
- **AND** `Stop` ends them after draining its consumers

#### Scenario: The start context ends during a start

- **GIVEN** one of those components acquiring its resources
- **WHEN** the context given to its `Start` ends, even as the last acquisition succeeds
- **THEN** `Start` returns that context's error and releases what it acquired
