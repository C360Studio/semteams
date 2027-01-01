# Name the things work is made of (#490)

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:12dd8ab8f19d

Track: `design`: it adds spec Requirements. Closes #490 (PR #528), part of #492. It changes no gate file (protocol § 2
*Gate files*), and `tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Six kinds of thing get a name:** task, project, program, goal, person and document. Programs, projects and tasks nest;
  goals nest separately, and any of the three can serve one. A task can be in several projects.
- **Every one of them says who is in charge of it:** the source it was read from, or SemTeams itself. The same thing seen in
  a second source is one record with two names, not two records linked together.
- **A task keeps the status wording its source uses, and separately whether it is open or closed.** The other option is one
  fixed list of statuses, which needs a translation table for every board.
- **Start and due dates are calendar days, not moments in time,** so a due date never shifts by a day for someone in another
  time zone.
- **A task has one estimated cost, one actual cost and one currency. Each cost links to its own documents,** so you can tell
  the quote from the receipt. Three receipts share one total. The other option is a separate record for each cost line; it
  can be added later without renaming anything.
- **A link between two things records who made it and when.** Links suggested by a model are not stored until #353 settles
  how they show their evidence.
- **Nothing may store a cost until agents are stopped from reading it.** Today an agent that looks up a record gets all of
  it, so the first change that writes costs must add that filter first.
- **We copy five standard terms from SemVocab's checked list, each with its source,** and a test checks every address. The
  other option adds SemVocab as a dependency for those five.
- **Names with no standard equivalent are exported under a SemTeams web address** that is ours by declaration and not
  registered anywhere. Nobody has checked that you own it; it can change later without touching stored data.

## Why

Tasks, projects and goals are not in the graph today, so there is nothing to attach a document, a cost or a goal to.
Renaming after the first write means converting stored data, so the names come first and everything else in #492 waits for
them. Adding a name later is cheap, so this change declares only what #490 lists.

## What changes

- **Six entity types and 21 predicates** in `cmd/semteams/vocab`, registered at boot with the existing ones. The full list
  is in the spec delta.
- **`run.issue.ref` is in:** this change declares it, as the text `owner/repo#number` that `/work` already looks for. The
  writer stays in #464, so `/work` still shows no explicit run links until then.
- **Two test fixtures:** the C360 program from `configs/portfolio-c360.json`, and an invented hardware-plus-software program
  with parts, a launch document and costs. Both go through the same checks.
- **A new spec capability,** `work-vocabulary`.

Nothing visible changes for an operator, and nothing writes these names yet.

## Non-goals

- Reading GitHub into the graph, writing tasks, or any UI. These are later steps of #492.
- Task descriptions, comments, custom fields, and separate cost or parts-list lines.
- Change history. SemEngine keeps only the current value, so the step that adds native tasks must record past ones.
- Renaming or re-mapping the agent runtime's own predicates (#427).
- Checks that refuse an incomplete record. The first writer adds them; until then only the fixtures are checked.
