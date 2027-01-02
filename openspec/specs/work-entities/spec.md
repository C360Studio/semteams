# work-entities Specification

## Purpose
Keep one entity in the graph for each program, project and GitHub issue of the portfolio, with the relations that GitHub reports and the links that people make, so that goals, documents and costs have something to link to.
## Requirements
### Requirement: Observed work has one entity for each thing

With a portfolio document, SemTeams SHALL store one `work.program` and one `work.project` entity for each entry in it, and with a
GitHub token also one `work.item` entity for every issue, open or closed, of each configured repository. An item's ID SHALL
come from GitHub's stable ID of the issue and its host, and the other two from their portfolio ID. SemTeams SHALL NOT write to GitHub.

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

#### Scenario: Portfolio IDs that look alike

- **GIVEN** project IDs that differ only in punctuation or capitals, or that have no ASCII letters
- **WHEN** they are observed
- **THEN** each project has its own valid entity ID

#### Scenario: A repository that was renamed

- **GIVEN** a portfolio that lists a repository under its old name
- **WHEN** GitHub answers with another repository's name
- **THEN** no entity is added or changed, and the repository's state is `failed` with both names in the reason

#### Scenario: The portfolio gets the new name

- **GIVEN** an observed item that a person linked to a blocker, and its repository renamed since
- **WHEN** the portfolio lists the new name, SemTeams restarts, and the repository is observed
- **THEN** the item is the same entity, with the new key and address and no old ones
- **AND** the link is still there with that person and the original time

#### Scenario: Another issue at an old address

- **GIVEN** a linked item whose repository was renamed, and a new repository under the old name
- **WHEN** an issue with the same number in the new repository is observed
- **THEN** it is another entity, and it has none of the first item's links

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

#### Scenario: An answer with an error in it

- **GIVEN** a GitHub answer that holds issues and also an error
- **WHEN** the repository is observed
- **THEN** nothing from that answer is stored, no stored value or relation changes, and the state has GitHub's message

#### Scenario: Stopping while observing

- **GIVEN** an observation that waits for GitHub
- **WHEN** SemTeams gets its stop signal
- **THEN** the observation ends before the services stop, within the shutdown limit

### Requirement: An item has the parent and blockers that GitHub reports

An observed item SHALL have a `work.relation.parent` and `work.relation.blocked-by` statement, with the observation's source, for each
parent and blocker that GitHub reports for its issue, in any repository. A target SHALL be named by its entity ID, stored or not. A
relation SHALL be removed only after GitHub gave that issue's relations in full and without it.

#### Scenario: A parent and blockers across repositories

- **GIVEN** an issue with a parent in another repository of the portfolio and two blockers, one of them in its own repository
- **WHEN** the portfolio is observed once
- **THEN** the item points at the three stored items, whichever repository was read first

#### Scenario: A target outside the portfolio

- **GIVEN** an issue blocked by an issue of a repository that the portfolio does not list
- **WHEN** it is observed
- **THEN** the item is `blocked-by` the other issue's entity ID, and no entity is stored for that issue
- **AND** when the portfolio lists that repository and it is observed, the same ID is a stored item

#### Scenario: A relation that is removed on GitHub

- **GIVEN** an item with a parent and two blockers from GitHub
- **WHEN** the parent and one blocker are removed on GitHub and the repository is observed
- **THEN** the item has the other blocker only

#### Scenario: A read that fails part of the way

- **GIVEN** stored items with relations from GitHub
- **WHEN** the page that holds their issues fails
- **THEN** their relations stay as they were

#### Scenario: A list of blockers that is not whole

- **GIVEN** an item with a stored blocker, and an answer that counts more blockers than it lists and does not list the stored one
- **WHEN** it is observed
- **THEN** the stored blocker stays, the listed ones are added, and the state is `partial` and names the issue

#### Scenario: GitHub and a person state one relation

- **GIVEN** a blocker that GitHub reports and that a person also linked
- **WHEN** it is removed on GitHub and the repository is observed
- **THEN** the person's statement stays, with its original time
- **AND** when the person removes theirs instead, the observation's statement stays

### Requirement: A person can link two work entities

`POST /work-graph/links` SHALL store a link between two stored work entities as that person's statement on the first, with source
`operator:<person>` and the time. `DELETE` on the same path SHALL remove only the caller's own. Each end SHALL be the ID of a
stored entity. Only the links in the scenario below SHALL be accepted.

#### Scenario: The links that are accepted

- **GIVEN** stored items, projects, programs and people
- **WHEN** a person sends each relation between each pair of types
- **THEN** exactly these are stored: item `part-of` project, item `parent` item, and item `blocked-by` item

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

