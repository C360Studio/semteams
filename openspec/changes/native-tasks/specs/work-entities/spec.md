## MODIFIED Requirements

### Requirement: A person can link two work entities

`POST /work-graph/links` SHALL store a link between two stored work entities as that person's statement on the first, with source
`operator:<person>` and the time. `DELETE` on the same path SHALL remove only the caller's own. Each end SHALL be the ID of a
stored entity. Only the links in the scenario below SHALL be accepted. The first SHALL be an observed entity: a task's
links are fields of the task (`native-tasks`).

#### Scenario: The links that are accepted

- **GIVEN** stored items, projects, programs and people
- **WHEN** a person sends each relation between each pair of types
- **THEN** exactly these are stored, each from an observed item: item `part-of` project, item `parent` item, and item `blocked-by` item

#### Scenario: Finding the ID of an end

- **GIVEN** an observed item
- **WHEN** a person with the read role on all programs asks `GET /graph/triples` for `work.source.key` with `owner/repo#number` in lower case
- **THEN** the subject of the answer is the ID that the link takes

#### Scenario: One link among several

- **GIVEN** an item that one person marked as blocked by two others
- **WHEN** that person adds a third blocker and removes the first
- **THEN** the second keeps its person and original time, and the third is stored

#### Scenario: A link outlives the next observation

- **GIVEN** an item that a signed-in person linked to an item in another repository with `blocked-by`
- **WHEN** both repositories are observed again and the first item has changed
- **THEN** the link is still there with that person and the original time

#### Scenario: Two people state one link

- **GIVEN** a link that two people made
- **WHEN** one of them removes it
- **THEN** the other's statement stays
- **AND** a statement of the observation is never removed this way

#### Scenario: The same request again

- **GIVEN** a stored link
- **WHEN** the same person sends it again, or removes it twice
- **THEN** the answer is a success, and the stored link keeps its first time

#### Scenario: A link that is refused

- **GIVEN** a link with an end that is not stored or is a source key, with both ends the same, with `assigned-to`, a `work.cost.` name or an unknown relation, or with a wrong type at either end
- **WHEN** it is sent
- **THEN** it is refused with a reason that names the problem, and nothing is stored

#### Scenario: A link and an observation at the same moment

- **GIVEN** an item that the observation is updating
- **WHEN** a person links it
- **THEN** both the new values and the link are stored

#### Scenario: The graph cannot be read

- **GIVEN** a graph that does not answer
- **WHEN** a link is sent
- **THEN** the answer says that the link may not be stored and can be sent again, and not that an end is missing

#### Scenario: Through the proxy

- **GIVEN** SemTeams behind any of the three Caddyfiles
- **WHEN** a request for `/work-graph/links` arrives
- **THEN** it reaches the backend with the caller's cookie

#### Scenario: A link that starts at a task

- **GIVEN** a task and a stored GitHub issue
- **WHEN** a person sends a link from the task to the issue, and one from the issue to the task
- **THEN** the first is refused with a reason that names the task route, and the second is stored
