## ADDED Requirements

### Requirement: Operator-facing names carry the SemTeams identity

The product SHALL read its environment overrides under the `SEMTEAMS_` prefix, SHALL expect its container config at
`/etc/semteams`, and SHALL register the agent runtime's Prometheus metrics under the `semteams` namespace. It SHALL NOT
read any `SEMSTREAMS_` variable as configuration, and SHALL refuse to start while one is set. Metrics owned by SemEngine
keep SemEngine's names.

#### Scenario: A retired variable is still set

- **GIVEN** an environment that sets `SEMSTREAMS_CONFIG`
- **WHEN** the product starts
- **THEN** it exits non-zero before loading configuration, naming `SEMSTREAMS_CONFIG` and its replacement `SEMTEAMS_CONFIG`

#### Scenario: Only SemTeams variables are set

- **GIVEN** an environment that sets `SEMTEAMS_LOG_LEVEL=debug` and no `SEMSTREAMS_` variable
- **WHEN** flags are parsed with no `--log-level` argument
- **THEN** the effective log level is `debug`

#### Scenario: An agent-runtime metric is registered

- **GIVEN** the agent runtime's metrics registered on a Prometheus registry
- **WHEN** the registry is gathered
- **THEN** each agent-runtime family name starts with `semteams_`, and no production source declares the `semstreams` namespace
