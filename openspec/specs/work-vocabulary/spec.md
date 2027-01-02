# work-vocabulary Specification

## Purpose
Name the things work is made of, and their sources, fields, costs and links, so that later steps can store them in the graph under names that do not change.
## Requirements
### Requirement: Work entity types and predicates are declared at boot

SemTeams SHALL declare the entity types `work.item`, `work.project`, `work.program`, `work.goal`, `work.person` and
`work.document`, and exactly the predicates in the scenario below, through `vocab.Register` before configuration is
checked. A refused declaration SHALL stop startup.

#### Scenario: The declared names

- **GIVEN** an empty vocabulary registry
- **WHEN** `vocab.Register` runs, once or twice
- **THEN** the six entity types are registered, and the `work.` predicates are exactly:
  - string: `work.source.authority`, `work.source.kind`, `work.source.key`, `work.source.url`, `work.item.state`, `work.item.status`, `work.item.priority`, `work.item.start-date`, `work.item.due-date`, `work.cost.currency`
  - int: `work.cost.estimated-minor`, `work.cost.actual-minor`
  - entity reference: `work.cost.estimate-supported-by`, `work.cost.actual-supported-by`, `work.relation.part-of`, `work.relation.parent`, `work.relation.blocked-by`, `work.relation.assigned-to`, `work.relation.serves`, `work.relation.about`, `work.relation.evidenced-by`

#### Scenario: A conflicting declaration

- **GIVEN** a registry that already holds one of these names with a different datatype
- **WHEN** `vocab.Register` runs
- **THEN** it panics with a message that names the predicate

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

### Requirement: One vocabulary expresses both reference programs

The declared names SHALL express programs, projects and work items as three levels, and goals as a separate hierarchy that
any level can serve, for a software-only program and for a program that mixes hardware and software work.

#### Scenario: Both programs pass the same checks

- **GIVEN** the program in `configs/portfolio-c360.json`, and a hardware-plus-software program with a parts purchase, a launch document, nested goals and an item in two projects
- **WHEN** both are written as statements and go through one check with no branch on which program it is
- **THEN** every predicate is declared, every value fits its datatype, and every entity passes SemEngine's state validation
- **AND** following the links gives the expected projects, sub-items, blockers, goals and documents for each

### Requirement: Money and calendar days keep their exact value

The two minor-unit amounts and one ISO 4217 currency code SHALL be on the item, the same code for every cost in the
deployment. A start or due date SHALL be a `YYYY-MM-DD` string.

#### Scenario: Values survive storage and export

- **GIVEN** an item with an estimated cost of 124050 minor units and a due date of 2027-03-01 written with the `xsd:date` hint
- **WHEN** the entity goes through the stored JSON form and is exported as RDF
- **THEN** the cost is the `xsd:integer` 124050 and the date is the `xsd:date` 2027-03-01

### Requirement: Each cost links to its own documents

The estimate SHALL link to its documents with `work.cost.estimate-supported-by` and the actual to its documents with
`work.cost.actual-supported-by`. No writer SHALL store a `work.cost.` predicate until the graph read tools keep those
values, and the documents that either link points at, out of model requests by default.

#### Scenario: A quote and a receipt are not interchangeable

- **GIVEN** a parts purchase whose estimate comes from a quote and whose actual cost comes from a receipt
- **WHEN** the documents behind each cost are read
- **THEN** the estimate gives only the quote and the actual gives only the receipt
- **AND** swapping the two documents fails the check

### Requirement: Every work term has an export address

Each work entity type and predicate SHALL carry an IRI: a term that SemEngine exports, a CCO term that SemVocab admits, or one
under the declared SemTeams namespace, which is local and not registered. No two predicates SHALL share an IRI.

#### Scenario: Standard and local terms

- **GIVEN** the registered vocabulary
- **WHEN** the IRIs of the six entity types and 21 `work.` predicates are read
- **THEN** goal is CCO Objective, person is CCO Person, `work.relation.about` is CCO "is about", and `work.source.key` is the Dublin Core identifier
- **AND** every other one is under the SemTeams namespace, with CCO Plan as a superclass of item, project and program, and CCO Information Content Entity as a superclass of document

### Requirement: The run-to-issue reference is declared

SemTeams SHALL declare `run.issue.ref` as a string holding `owner/repo#number` in lower case. It SHALL be on a run, or on
the coordinator loop that a work-scoped message started, and name the one GitHub issue the work was started for.

#### Scenario: A rule may name it

- **GIVEN** the registered vocabulary
- **WHEN** SemEngine checks whether a rule may use `run.issue.ref`
- **THEN** the check passes

