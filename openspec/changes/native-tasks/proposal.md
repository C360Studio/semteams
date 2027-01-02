# Create, edit, assign and complete tasks that live in SemTeams

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:6fd9335cb09c

Track: `design`. It adds a capability (`native-tasks`) and changes Requirements in four others. Closes #533 (PR #539), part of #492.
It merges after #531 (PR #537) and #532 (PR #538). It changes no gate file (protocol § 2 *Gate files*), and `tasks.md` names none.

**Owner ruling on scope, 2027-01-02** ([recorded on the PR](https://github.com/C360Studio/semteams/pull/539#issuecomment-8309394572)):
"i can already answer - i think we get the data shape as complete as we can based on what we know now or we are going to regret it".
So this change settles how everything #492 names is stored, and builds the screens for tasks only. **Second ruling, same day**
([recorded](https://github.com/C360Studio/semteams/pull/539#issuecomment-8309483945)): "agree to your recommendation - and i think users will need to add there github
handle as a profile field?  if the user is not in semteams then we just leave it as it comes form github?" **Third ruling, same day, on what history keeps**
([recorded](https://github.com/C360Studio/semteams/pull/539#issuecomment-8311315737)): "keep history for all changes". So history is not narrowed to status.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **You can create, edit, assign and complete a task on the Work page.** A task has a title, description, one or more projects, one
  assignee, status, priority, start and due day, a parent, and the things that block it. GitHub issues stay read-only (D1).
- **The stored form of comments and of changes to costs is fixed now, without a screen.** Comments and costs each get their own later
  step. Nothing can store a cost until agents are kept from reading costs, as you ruled for #490 (D2).
- **Every save keeps a record of who changed what, and when,** as you ruled, with the old and new values. For a list it holds what was
  added and removed, and for a description only that it changed, not the old text. It is stored in the same write as the change (D3).
- **An open task can always be completed.** A task that reaches a set size, after about 1,200 small edits, refuses other edits. The space
  above it is for status changes only, and a task is not reopened unless it can still be set to Done afterwards (D3).
- **Status is Todo, In Progress, Done or Cancelled; priority is Urgent, High, Medium or Low.** Done and Cancelled close a task. There
  is no delete: a task made by mistake is cancelled (D4).
- **If someone else saved first, your save is refused.** You see their version, your text stays in the form, and you choose (D5).
- **The write role on a program lets a person change the tasks of its projects.** Nobody gets a separate role on a single project yet.
  Roles are in the sign-in file and not in stored data, so adding that later changes no task (D6).
- **Each person can enter their GitHub handle,** in the menu under their name. Issues assigned to that handle then count as theirs, also
  ones assigned earlier. Anyone else stays as GitHub names them. Nobody checks that a handle is really yours, so it gives no access.
  Nobody can enter one for somebody else; an admin on all programs can only clear it, for example when a person has left (D9).
- **Tasks and GitHub issues share one table and one board for each project,** instead of one for each repository. A filter shows what
  is assigned to you, GitHub issues included once you have entered your handle (D7).
- **Agents can read tasks, descriptions and history included,** and so can send them to the model provider. Do not type prices or
  secrets into a task (D8).
- **An export also holds each task's history.** #532 said that an export has current values only; for tasks it will have more (D3).

## Why

Both operators of the first deployment have daily work that is in no repository, such as a parts purchase. Today it needs a second
tool, and you ruled that SemTeams is then not adopted (#492).

## What changes

- `cmd/semteams/vocab/work.go`: one entity type and ten names, for descriptions, change records, comments and GitHub handles.
- `cmd/semteams/workgraph/`: tasks and their routes, beside the code of #531. #531's refresh also stores assignees.
- `cmd/semteams/signin/`: routes that check a person's role on a program.
- `ui/`: a read route for tasks, one table and board per project, a task panel with a form, the handle, and the filter.
- `docs/getting-started.md`, `docs/backup.md`: tasks, roles, and what an agent can read.
- Review: a cross-agent review in the `go-reviewer` and `svelte-reviewer` lanes.

## Non-goals

- Screens or routes for comments and costs; goals (#488); documents; creating programs or projects on the page.
- Custom fields, timeline, workload, forms, labels, dragging cards, notifications, and any write to GitHub.
- Starting agents from a task, or linking a run to one.
