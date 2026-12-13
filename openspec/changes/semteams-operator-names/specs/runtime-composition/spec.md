## ADDED Requirements

### Requirement: Operator-facing names carry the SemTeams identity

The product SHALL read its environment overrides under `SEMTEAMS_`, expect its container config at `/etc/semteams`,
and move each metric family formerly registered under `semstreams` to `semteams` with the same subsystem and name.
Before loading configuration it SHALL reject any of the eleven retired runtime keys present in the process
environment, naming each and its replacement, and SHALL ignore other keys, preserve help and version, and accept no
legacy aliases.

#### Scenario: A retired variable is still set

- **GIVEN** a valid configuration file and an environment that sets `SEMSTREAMS_NATS_URLS`
- **WHEN** startup validation runs
- **THEN** it fails before configuration loads, naming `SEMSTREAMS_NATS_URLS` and its replacement `SEMTEAMS_NATS_URLS`

#### Scenario: An unrelated or help-only start is not blocked

- **GIVEN** an environment that sets `SEMSTREAMS_ROOT` and none of the eleven retired runtime keys, or a start with `--help` while a retired key is set
- **WHEN** startup validation runs
- **THEN** it does not fail on account of those keys

#### Scenario: Only SemTeams variables are set

- **GIVEN** an environment that sets `SEMTEAMS_LOG_LEVEL=debug` and no `SEMSTREAMS_` variable
- **WHEN** flags are parsed with no `--log-level` argument
- **THEN** the effective log level is `debug`

#### Scenario: An agent-runtime metric is registered

- **GIVEN** the agent runtime's metrics registered on a Prometheus registry
- **WHEN** the registry is gathered
- **THEN** each family formerly registered under `semstreams` is gathered as `semteams_` with the same subsystem and name
