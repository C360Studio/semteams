# Design: work vocabulary pack (#490)

## Context

SemTeams read at `3102e441`, SemEngine at the pin `v0.1.0-beta.1`, SemVocab at `v0.2.2`. #490 cited SemEngine `main`; the
facts below were read again at the pin.

- **Where names are declared:** `cmd/semteams/vocab/vocab.go:36-44` registers 38 predicates from a table, and
  `cmd/semteams/main.go:87-88` calls it before configuration is checked. It registers no entity type and no IRI.
  `vocab_test.go:226` pins the count.
- **What SemEngine offers:** `RegisterPack` checks a whole pack and changes nothing if one entry is refused
  (`vocabulary/pack.go:240`). Repeating a registration is allowed; changing a set detail is refused (`amend.go`). There are
  seven datatypes, with no decimal and no date (`predicates.go:154-183`). Nothing marks a predicate as required.
- **Statements carry their origin:** a triple has `Source`, `Timestamp` and `Confidence` (`message/triple.go:58-74`). A
  replace affects only the statements of the same source (`graph/helpers.go:26-37`). RDF export drops all three.
- **Aliases:** a string held by two entities is refused as ambiguous, and matching ignores case (SemEngine ADR-114).
- **No past values:** the entity bucket keeps one revision (`graph/kvcatalog/kvcatalog.go:85`). This answers #490's second
  *Not verified* item.
- **Export:** a predicate with no IRI is exported under SemEngine's own address (`vocabulary/export/export.go:230`). Entity
  class IRIs are stored but `vocabulary/export` never reads them, so no class appears in exported RDF.
- **SemVocab:** `catalog/cco` has Plan, Objective, Person, Information Content Entity and `is about`. It has no class for a
  document's content, only Material Copy of a Document, which is a physical object. This answers the first item. BFO's
  "continuant part of" is not admitted. Importing the catalog registers nothing (`catalog/cco/cco.go:23-24`).
- **Agents read whole entities:** `query_entity` returns the stored JSON as it is
  (`internal/agentic/tools/executors/graph_query.go:250-262`).
- **`run.issue.ref`:** `/work` asks for an exact string match on `owner/repo#number`
  (`ui/src/lib/server/work/overlays.ts:422-426`), on a run or a loop entity (`:461-467`).
- **Probe** (`go test -overlay`, nothing committed): a pack with six of these names and one entity type registers twice
  without error; `run.issue.ref` passes `RequireDeclaredPredicate` afterwards and fails it before; a day stored with the
  `xsd:date` hint and a cost stored as `float64` export as `xsd:date` and `xsd:integer`; the entity passes
  `graph.MarshalEntityState`. `go.mod` gains one line.

**Framework alignment** (`cmd/semteams/tools/README.md`): neither SemEngine nor SemVocab ships a work pack, and SemEngine tells
products to declare their own (`vocabulary/predicates.go`, closing note). This is a pack on `RegisterPack`, in SemTeams by the
owner's ruling of 2027-01-01. It adds no tool, payload, bucket or stream. No open PR is about the vocabulary.

## Goals / Non-Goals

Goal: both reference programs in #492 can be written down with one set of names and no special case. Non-goals are in the
proposal.

## Decisions

### D1. Entity types and hierarchy

- **A (recommended): `work.item`, `work.project`, `work.program`, `work.goal`, `work.person`, `work.document`.** Membership is
  `work.relation.part-of` (item to project, project to program, several allowed). Nesting inside one type is
  `work.relation.parent` (sub-item, sub-goal). `work.relation.serves` goes from any level to a goal.
- **B: one type with a level field.** Fewer names, but every query must filter on the field, and a goal becomes a level.
- **Adopter seam:** every link starts `work.relation.` except cost evidence (D4). Nothing checks the types at the two ends.

### D2. Source of authority and second names

- **A (recommended): four predicates on every work entity.** `work.source.authority` is `observed` or `native`;
  `work.source.kind` names the system; `work.source.key` is the record's own key; `work.source.url` opens it. The key is an
  external alias, and another source's key for the same thing goes in SemEngine's `core.identity.alias`. A GitHub item's key
  is the `run.issue.ref` text, so a run's reference finds its item through the alias index.
- **B: two entities joined by a same-as link.** Each source keeps its own record, but every reader must merge them, and
  totals count twice.
- **Adopter seam:** before creating an entity, look its key up as an alias. Do nothing and two entities hold one alias, which
  SemEngine refuses as ambiguous. Keys other than GitHub items start with a prefix (`project:semteams`, `github:login`).

### D3. Status and dates

- **A (recommended): `work.item.state` is `open` or `closed`; `work.item.status` and `work.item.priority` keep the source's
  text.** It matches what `/work` has (`state` and `pm_status`, `ui/src/lib/types/work.ts:165-170`), and #488 needs open or
  closed. **B: one fixed status list** needs a mapping per board and loses the board's words.
- **Dates, A (recommended):** `work.item.start-date` and `work.item.due-date` are strings `YYYY-MM-DD`, written with the
  `xsd:date` hint. **B: `datetime`** needs an invented time of day and zone, which can move the day.
- **Adopter seam:** without the hint a date still sorts correctly but exports as plain text.

### D4. Money

- **A (recommended): fields on the item.** `work.cost.estimated-minor` and `work.cost.actual-minor` are `int`,
  `work.cost.currency` is the ISO 4217 code for both, and `work.cost.supported-by` links to documents. Cost: an item with
  several receipts has one total and no amount per receipt.
- **B: an entity per cost line.** Each amount has its own document and the lines form a history, but every item total becomes
  a sum and the writer has a second thing to create. It can be added after A with new names only.
- **Agent reads:** everything about money is under `work.cost.`, so one prefix filters it, and a document that a
  `supported-by` link points at is a pricing document. Registration cannot enforce the filter, so the spec puts it on the
  first writer. **Alternative:** add the filter now, with nothing to filter and no way to see it work.
- **Adopter seam:** amounts are whole minor units, exact up to 2^53. "One currency for the MVP" is the writer's check.

### D5. Who asserted a link

- **A (recommended): the triple's own `Source` and `Timestamp`.** Sources are `operator:<person>`, `rule:<id>` or
  `observed:<kind>`. Two people can assert one link, and removing one leaves the other. Cost: RDF export drops both.
- **B: an entity per link,** with its own fields. It survives export, but every traversal takes two steps.
- **Adopter seam:** a triple has no place for a derivation reference, so links from a model wait for #353. Use a person as the source only on links. On a single-valued field, such as status, a second person's value
  would sit beside the first instead of replacing it; use one fixed source per writer there.

### D6. Standard terms

- **A (recommended): import `semvocab/catalog/cco` at `v0.2.2`.** Item, project and program get local classes under
  `cco.Plan` (a plan prescribes intended acts; the act itself may never happen), goal is `cco.Objective`, person is
  `cco.Person`, document is a local class under `cco.InformationContentEntity`. `about` is `cco.IsAbout`, `work.source.key`
  is `dcterms:identifier`, and titles use SemEngine's `dc.terms.title`. Every other predicate gets a local IRI.
- **B: copy the five IRIs with a citation.** No dependency, but a mistyped IRI compiles.
- **Local namespace, A (recommended):** `https://semteams.semanticstream.ing/vocab/work#`, next to SemEngine's own base.
  **B:** leave the IRI out, which exports our terms under SemEngine's address.
- **Adopter seam:** two predicates never share an IRI. Turtle output shows full IRIs, since no prefix is registered.

### D7. `run.issue.ref`

- **A (recommended): declare it here,** as a string. #464 then adds only the writer. **B: leave it to #464,** which would
  reopen the same table. **C: replace it with a link to the item entity,** which cannot be written until items are entities.
- **Adopter seam:** `/work` matches the exact text, so the writer must keep GitHub's spelling of owner and repository.

## Risks / Trade-offs

- **Nothing uses the names yet,** so the two fixtures are the only check on them before the next step.
- **Required fields are a rule in words** until the first writer enforces it.

## Migration Plan

None: nothing is stored under these names. Rollback is a revert.

## Open Questions

None beyond the decisions above. The web address in D6 needs the owner's ruling; A is recommended.
