## MODIFIED Requirements

### Requirement: Work entities name their source of authority

A work entity SHALL carry one `work.source.authority`, `observed` or `native`, and a `work.source.kind`. An observed entity
SHALL also carry `work.source.key`, and `work.source.url` when its source gives the record a web address. The same thing in a second source SHALL be a
`core.identity.alias` on the one entity, not a second entity.

#### Scenario: A key resolves to its entity

- **GIVEN** the registered vocabulary
- **WHEN** SemEngine asks which predicates are aliases that identify an entity
- **THEN** `work.source.key` and `core.identity.alias` are both in the answer

#### Scenario: An observed and a native item

- **GIVEN** a fixture program with an item read from GitHub and an item created in SemTeams
- **WHEN** its statements are checked
- **THEN** the first has authority `observed` with a key and a URL, and the second has authority `native`

#### Scenario: A project from the portfolio document

- **GIVEN** a project read from the portfolio document, which is a file on the server
- **WHEN** its statements are checked
- **THEN** it has authority `observed`, kind `portfolio` and a key, and no URL
