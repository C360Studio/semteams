## MODIFIED Requirements

### Requirement: Work entity types and predicates are declared at boot

SemTeams SHALL declare the entity types `work.item`, `work.project`, `work.program`, `work.goal`, `work.person`,
`work.document` and `work.comment`, and exactly the predicates in the scenario below, through `vocab.Register` before configuration is
checked. A refused declaration SHALL stop startup.

#### Scenario: The declared names

- **GIVEN** an empty vocabulary registry
- **WHEN** `vocab.Register` runs, once or twice
- **THEN** the seven entity types are registered, and the `work.` predicates are exactly:
  - string: `work.source.authority`, `work.source.kind`, `work.source.key`, `work.source.url`, `work.item.state`, `work.item.status`, `work.item.priority`, `work.item.start-date`, `work.item.due-date`, `work.item.body`, `work.item.assignee`, `work.cost.currency`, `work.comment.text`, `work.person.github-handle`
  - JSON: `work.item.change`, `work.cost.change`
  - date and time: `work.comment.posted-at`, `work.comment.edited-at`
  - int: `work.cost.estimated-minor`, `work.cost.actual-minor`
  - entity reference: `work.cost.estimate-supported-by`, `work.cost.actual-supported-by`, `work.relation.part-of`, `work.relation.parent`, `work.relation.blocked-by`, `work.relation.assigned-to`, `work.relation.serves`, `work.relation.about`, `work.relation.evidenced-by`, `work.comment.on`, `work.comment.author`

#### Scenario: A conflicting declaration

- **GIVEN** a registry that already holds one of these names with a different datatype
- **WHEN** `vocab.Register` runs
- **THEN** it panics with a message that names the predicate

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
- **WHEN** the IRIs of the seven entity types and 31 `work.` predicates are read
- **THEN** goal is CCO Objective, person is CCO Person, `work.relation.about` is CCO "is about", and `work.source.key` is the Dublin Core identifier
- **AND** every other one is under the SemTeams namespace, with CCO Plan as a superclass of item, project and program, and CCO Information Content Entity as a superclass of document and comment

## ADDED Requirements

### Requirement: Changes and comments have one stored form

A change record SHALL be a JSON object with `at`, `by` (a person's entity ID) and `set`, a list of changed fields. Each SHALL have `field`, and `from`
and `to` for a single value, `added` and `removed` for a list, or neither for a description. A change of a `work.cost.` value SHALL be recorded in `work.cost.change` and never in
`work.item.change`. A comment SHALL be one `work.comment` entity with the item it is on, its author, its text and the time it was posted.

#### Scenario: The hardware-plus-software program with comments and a changed cost

- **GIVEN** the reference program of #490, with two comments on the parts purchase and an actual cost that changed once
- **WHEN** it goes through the check for both reference programs, the stored form and the export
- **THEN** the comments are found from the item in the order they were posted, each with its author
- **AND** the cost's old and new value, person and time are found, and every name that holds an amount starts with `work.cost.`
