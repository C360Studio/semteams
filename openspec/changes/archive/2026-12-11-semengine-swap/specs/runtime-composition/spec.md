## ADDED Requirements

### Requirement: Stored rules apply before components start

The product SHALL apply the stored rule set to its one rule processor after the service manager builds the components
and before any component starts, and SHALL stop applying stored rules before it stops the services. A boot whose
stored rules cannot be read completely or are refused SHALL fail before any component starts.

#### Scenario: A rule disabled in storage does not fire after a restart

- **GIVEN** a rule enabled in the rule files and stored as disabled in the configuration bucket
- **WHEN** the product restarts and the rule's trigger is written after the rule processor starts
- **THEN** the rule's action does not run
- **AND** the stored disabled state is in effect before the rule processor binds its inputs

#### Scenario: A refused stored rule fails the boot

- **GIVEN** a stored rule the rule processor refuses
- **WHEN** the product boots
- **THEN** boot fails naming the rule, and no component has started

#### Scenario: Shutdown stops the services even when the rule manager's stop fails

- **GIVEN** a booted product, or a boot whose `StartAll` failed, and a rule manager whose `Stop` returns an error
- **WHEN** the product shuts down
- **THEN** it stops the rule manager first and still attempts to stop the services, each under a fresh bounded context, and reports both errors

### Requirement: SemEngine-only module graph

The product module SHALL depend on SemEngine and SHALL NOT import or require `github.com/c360studio/semstreams`.
Code absorbed from the frozen SemStreams pin SHALL keep its verified provenance against that pin.

#### Scenario: A SemStreams import is reintroduced

- **GIVEN** a Go import declaration importing `github.com/c360studio/semstreams` or a subpackage, in any `.go` file including test and build-tagged files, or a `go.mod` dependency directive reintroducing that module
- **WHEN** the contract tests run
- **THEN** the guard fails with the offending file named

#### Scenario: Provenance text naming SemStreams is allowed

- **GIVEN** a provenance constant, comment or fixture string naming `github.com/c360studio/semstreams` and no import or dependency directive of it
- **WHEN** the contract tests run
- **THEN** the guard passes, with no exemption list

#### Scenario: Absorbed provenance after the swap

- **GIVEN** `go.mod` no longer requires SemStreams
- **WHEN** the port manifest test runs
- **THEN** it obtains the frozen pin by version, verifies its `h1:` sum and MIT notice, and checks every recorded digest
