## ADDED Requirements

### Requirement: A backup holds all stored state or fails

`semteams backup <dir>` SHALL copy every JetStream stream in the account, with its consumers, except `LOGS`, `METRICS`, `HEALTH`,
`FLOWS` and `KV_GRAPH_STATUS`. It SHALL exit with an error, and leave no manifest, unless every copy finished and no copied stream
was written to in between. It SHALL refuse a directory that exists and is not empty, and an account with no SemTeams configuration.

#### Scenario: A bucket nobody listed

- **GIVEN** a deployment with a KV bucket that SemTeams' backup code does not name
- **WHEN** a backup is taken
- **THEN** the bucket is in the backup

#### Scenario: SemTeams is busy

- **GIVEN** a stream that is written to during every one of three tries
- **WHEN** a backup is taken
- **THEN** it exits with an error that names the stream and says to stop SemTeams, and the directory has no manifest

#### Scenario: NATS goes away

- **GIVEN** a backup in progress
- **WHEN** the NATS server stops
- **THEN** the command exits with an error and the directory has no manifest

#### Scenario: The wrong server

- **GIVEN** a NATS server that SemTeams never used, or no `SEMTEAMS_NATS_URLS`
- **WHEN** a backup is taken
- **THEN** it exits with an error and writes nothing

### Requirement: A backup is private and says what it leaves out

The backup directory SHALL be readable only by the user who made it. When a backup finishes, the command SHALL print the platform ID
and name what is not in it: the configuration, portfolio and sign-in files, secrets, and report files.

#### Scenario: After a backup

- **GIVEN** a finished backup
- **WHEN** its permissions and the command's output are read
- **THEN** no other user can read a file in it, and the output names each kind of file that is left out

### Requirement: Restore checks the backup before it writes

`semteams restore <dir>` SHALL compare the directory with its manifest before it writes, and SHALL refuse a backup with no manifest,
or with a missing, extra or changed file.

#### Scenario: A store is missing

- **GIVEN** a backup whose entity store was deleted
- **WHEN** it is restored
- **THEN** the command exits with an error that names the store, and the target has no streams

#### Scenario: A damaged or unfinished backup

- **GIVEN** a backup with one changed byte, one with a truncated file, and one with no manifest
- **WHEN** each is restored
- **THEN** each is refused, and the target has no streams

### Requirement: Restore fills an empty deployment and checks the result

Restore SHALL refuse an account that has any stream. Afterwards it SHALL compare every stream with the manifest and exit with an
error on a difference, or when it stops part-way, saying to delete the NATS storage before another try.

#### Scenario: Work comes back

- **GIVEN** a stack with work entities, a link that a person made, a setting changed twice and a finished run
- **WHEN** it is backed up, restored into an empty stack, and SemTeams starts there with the same configuration
- **THEN** every stored record, its version, its time and every earlier version that was kept are equal to the original
- **AND** the platform ID is the same, and the graph answers with the same entities

#### Scenario: The target is in use

- **GIVEN** a NATS server with one stream
- **WHEN** a restore is tried
- **THEN** it exits with an error and that stream is unchanged

### Requirement: Work can be exported as JSON-LD

`semteams export <file>` SHALL write every entity whose type starts `work.` to one JSON-LD file that only its user can read, with
the entity's type and the addresses of the `work-vocabulary` capability. It SHALL exit with an error and leave no file when an entity
cannot be read or a statement would be left out. It SHALL refuse a file that exists.

#### Scenario: A mixed program

- **GIVEN** the hardware-plus-software reference program, stored as entities
- **WHEN** it is exported and the file is read as plain JSON
- **THEN** its items, goals, links, dates and costs equal the values written out in the test, with costs as whole numbers

#### Scenario: An entity that cannot be read

- **GIVEN** a stored work entity whose record is not valid
- **WHEN** work is exported
- **THEN** the command exits with an error that names the entity, and there is no file
