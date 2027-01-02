## ADDED Requirements

### Requirement: Observed work has one entity for each thing

With a portfolio document, SemTeams SHALL store one `work.program` and one `work.project` entity for each entry in it, and with a
GitHub token also one `work.item` entity for every issue, open or closed, of each configured repository. The entity ID SHALL be
computed from the source key alone. SemTeams SHALL NOT write to GitHub.

#### Scenario: What is stored

- **GIVEN** a program with one project that lists one repository
- **WHEN** it is observed
- **THEN** the keys are `program:<id>`, `project:<id>` and, in lower case, `owner/repo#number`
- **AND** each entity has its title, authority `observed`, source kind and key, and an item also its address and its state
- **AND** the project is `work.relation.part-of` the program, and each item is part of the project
- **AND** pull requests are not stored

#### Scenario: The same issue seen twice

- **GIVEN** a repository that two projects list, one of them with other capitals
- **WHEN** it is observed twice, with a restart between
- **THEN** each of its issues is one entity, part of both projects
- **AND** an entity whose values did not change is not written again

#### Scenario: An issue changes on GitHub

- **GIVEN** a stored item
- **WHEN** its issue gets a new title and is closed, and the repository is observed again
- **THEN** the entity has the new title and the state `closed`, and not the old values

#### Scenario: Keys that look alike

- **GIVEN** the repositories `a-b/c` and `a/b-c`, and project IDs with spaces, punctuation or no ASCII letters
- **WHEN** they are observed
- **THEN** each thing has its own valid entity ID

#### Scenario: A repository that was renamed

- **GIVEN** a portfolio that lists a repository under its old name
- **WHEN** GitHub answers with issues whose address names another repository
- **THEN** none of them is stored under either name, and the repository's state is `failed` with both names in the reason

#### Scenario: An empty graph

- **GIVEN** a graph that was lost
- **WHEN** SemTeams starts and the first observation ends
- **THEN** the programs, projects and items are stored again with the same entity IDs

#### Scenario: Costs

- **GIVEN** the contracts that work entities are written through
- **WHEN** a writer asks to store a `work.cost.` value through one
- **THEN** the write is refused

### Requirement: A failed observation is never shown as no work

An observation SHALL NOT remove an entity. `GET /work-graph/observation` SHALL give the portfolio document and each repository the state
`pending`, `complete`, `partial` or `failed`, a reason for the last two, and the time of its last complete observation since the
start. `complete` SHALL mean that everything was read and stored. A failure SHALL NOT stop SemTeams or the
observation of other repositories.

#### Scenario: GitHub fails part of the way

- **GIVEN** a repository with stored items
- **WHEN** the second page of its issues answers 500, is cut short, or never arrives
- **THEN** every stored item is still there, those on the first page are updated, and the state is `partial` with the reason
- **AND** the time of the last complete observation does not change

#### Scenario: GitHub answers nothing usable

- **GIVEN** one repository that answers 403 and one that answers normally
- **WHEN** both are observed
- **THEN** the first is `failed` and the second is `complete`

#### Scenario: One entity cannot be stored

- **GIVEN** an issue that lacks a required field, or a graph write that fails
- **WHEN** its repository is observed
- **THEN** the other issues are stored, and the state is `partial` and names the issue
- **AND** the same holds for a program or project and the state of the portfolio document

#### Scenario: No token

- **GIVEN** a portfolio and no GitHub token
- **WHEN** SemTeams starts
- **THEN** programs and projects are stored, GitHub is not asked, and every repository is `failed` with the missing setting as the reason

#### Scenario: No portfolio

- **GIVEN** no portfolio document
- **WHEN** the state is asked for
- **THEN** the answer says that observation is off and names the setting, and not that there are no repositories

#### Scenario: A next-page link to another host

- **GIVEN** a GitHub answer whose next-page link names another host
- **WHEN** the repository is observed
- **THEN** nothing is sent to that host, and the state is `partial`

#### Scenario: Stopping while observing

- **GIVEN** an observation that waits for GitHub
- **WHEN** SemTeams gets its stop signal
- **THEN** the observation ends before the services stop, within the shutdown limit

### Requirement: A person can link two work entities

`POST /work-graph/links` SHALL store a link between two stored work entities as that person's statement on the first, with source
`operator:<person>` and the time. `DELETE` on the same path SHALL remove only the caller's own. An end SHALL be a source key or an
entity ID. Only the links in the scenario below SHALL be accepted.

#### Scenario: The links that are accepted

- **GIVEN** stored entities of every work type
- **WHEN** a person sends each relation between each pair of types
- **THEN** exactly these are stored: item `part-of` project; item `parent` item; item `blocked-by` item; item, project or program `serves` goal; item `about` document; item `evidenced-by` document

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

- **GIVEN** a link with an end that is not stored, with both ends the same, with `assigned-to`, a `work.cost.` name or an unknown relation, or with a wrong type at either end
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
