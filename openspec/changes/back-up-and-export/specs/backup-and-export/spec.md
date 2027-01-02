## ADDED Requirements

### Requirement: A backup holds all stored state or fails

`semteams backup <dir>` SHALL copy, in one pass, every JetStream stream in the account with its consumers, except `LOGS`, `METRICS`,
`HEALTH`, `FLOWS` and `KV_GRAPH_STATUS`. It SHALL compare the list and state of those streams before and after. On any difference, or a
read that did not finish, it SHALL exit with an error that names it, and leave no manifest.

#### Scenario: A bucket nobody listed

- **GIVEN** a deployment with a KV bucket that SemTeams' backup code does not name
- **WHEN** a backup is taken
- **THEN** the bucket is in the backup

#### Scenario: Something changes during the copy

- **GIVEN** a backup in progress, and one of these: a record written, a key deleted, an object deleted, a consumer that moves on, or a bucket added
- **WHEN** the copy finishes
- **THEN** the command exits with an error that names the stream and says to stop SemTeams, and the directory has no manifest

#### Scenario: NATS goes away

- **GIVEN** a backup in progress
- **WHEN** the NATS server stops
- **THEN** the command exits with an error and the directory has no manifest

### Requirement: A backup starts only from a SemTeams server

Backup SHALL refuse a directory that exists and is not empty, and an account with no SemTeams configuration. The command's help and
the guide SHALL say to stop SemTeams first, and that the command cannot prove that it is stopped.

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

Restore SHALL refuse an account that has any stream. It SHALL keep stored messages and consumers with their retention limits. Afterwards
it SHALL compare the list of streams and their last sequences with the manifest, and the message counts of streams that do not
expire. It SHALL exit with an error on a difference, or when it stops part-way, saying to delete the NATS storage before another
try. It SHALL name the streams that expire, and warn that interrupted work can repeat or need the operator.

#### Scenario: Work comes back at once

- **GIVEN** a stack with work entities, a link that a person made, a setting changed twice and a finished run, and then stopped
- **WHEN** it is backed up, restored at once into an empty stack, and SemTeams starts there with the same configuration
- **THEN** before the start, every record in a stream that does not expire equals the original, with its version, its time and every earlier version that was kept
- **AND** after the start, the platform ID is the same, and the graph answers with the same work entities and links

#### Scenario: Work comes back after short-lived data has expired

- **GIVEN** the same backup, restored when every message in the streams that expire is past its limit
- **WHEN** SemTeams starts there
- **THEN** the work entities, links, settings and platform ID equal the original, and the restore named the streams that expire

#### Scenario: A late restore of an expiring stream

- **GIVEN** a backup with a stream whose limit is a few seconds
- **WHEN** it is restored after that limit
- **THEN** the restore succeeds, and the stream has its original last sequence and consumers

#### Scenario: The target is in use

- **GIVEN** a NATS server with one stream
- **WHEN** a restore is tried
- **THEN** it exits with an error and that stream is unchanged

### Requirement: Work can be exported as JSON-LD

`semteams export <file>` SHALL write every entity whose type starts `work.` to one JSON-LD file that only its user can read, with
the entity's type and the addresses of the `work-vocabulary` capability. Text SHALL stay text, whatever it looks like. It SHALL exit with an error and leave no file when an entity
cannot be read or a statement would be left out. It SHALL refuse a file that exists.

#### Scenario: A mixed program

- **GIVEN** the hardware-plus-software reference program, stored as entities
- **WHEN** it is exported and the file is read as plain JSON
- **THEN** its items, goals, links, dates and costs equal the values written out in the test, with costs as whole numbers

#### Scenario: A title that is only a web address

- **GIVEN** an item titled `https://example.com/spec` that serves a goal
- **WHEN** work is exported
- **THEN** the title is that text, and the goal is a link to the goal's entity

#### Scenario: An entity that cannot be read

- **GIVEN** a stored work entity whose record is not valid
- **WHEN** work is exported
- **THEN** the command exits with an error that names the entity, and there is no file
