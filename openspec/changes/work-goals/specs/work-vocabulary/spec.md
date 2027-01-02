## MODIFIED Requirements

### Requirement: Work entity types and predicates are declared at boot

SemTeams SHALL declare the entity types `work.item`, `work.project`, `work.program`, `work.goal`, `work.person`,
`work.document` and `work.comment`, and exactly the predicates in the scenario below, through `vocab.Register` before configuration is
checked. A refused declaration SHALL stop startup.

#### Scenario: The declared names

- **GIVEN** an empty vocabulary registry
- **WHEN** `vocab.Register` runs, once or twice
- **THEN** the seven entity types are registered, and the `work.` predicates are exactly:
  - string: `work.source.authority`, `work.source.kind`, `work.source.key`, `work.source.url`, `work.item.state`, `work.item.status`, `work.item.priority`, `work.item.start-date`, `work.item.due-date`, `work.item.body`, `work.item.assignee`, `work.goal.state`, `work.goal.body`, `work.cost.currency`, `work.comment.text`, `work.person.github-handle`
  - JSON: `work.item.change`, `work.cost.change`, `work.goal.change`, `work.relation.change`
  - date and time: `work.comment.posted-at`, `work.comment.edited-at`
  - int: `work.cost.estimated-minor`, `work.cost.actual-minor`
  - entity reference: `work.cost.estimate-supported-by`, `work.cost.actual-supported-by`, `work.relation.part-of`, `work.relation.parent`, `work.relation.blocked-by`, `work.relation.assigned-to`, `work.relation.serves`, `work.relation.about`, `work.relation.evidenced-by`, `work.comment.on`, `work.comment.author`

#### Scenario: A conflicting declaration

- **GIVEN** a registry that already holds one of these names with a different datatype
- **WHEN** `vocab.Register` runs
- **THEN** it panics with a message that names the predicate

### Requirement: Every work term has an export address

Each work entity type and predicate SHALL carry an IRI: a term that SemEngine exports, a CCO term that SemVocab admits, or one
under the declared SemTeams namespace, which is local and not registered. No two predicates SHALL share an IRI.

#### Scenario: Standard and local terms

- **GIVEN** the registered vocabulary
- **WHEN** the IRIs of the seven entity types and 35 `work.` predicates are read
- **THEN** goal is CCO Objective, person is CCO Person, `work.relation.about` is CCO "is about", and `work.source.key` is the Dublin Core identifier
- **AND** every other one is under the SemTeams namespace, with CCO Plan as a superclass of item, project and program, and CCO Information Content Entity as a superclass of document and comment
