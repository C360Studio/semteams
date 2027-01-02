## ADDED Requirements

### Requirement: A person can keep a task that has no GitHub issue

`POST /work-graph/tasks` SHALL store a task as one `work.item` with authority `native` and source kind `semteams`, and `PATCH
/work-graph/tasks/{id}` SHALL change the fields it names and no others. A task SHALL have a title and at least one project of the
portfolio, and at most one parent and one assignee. SemTeams SHALL NOT write to GitHub for a task.

#### Scenario: A parts purchase from start to end

- **GIVEN** a portfolio with a project that has no repository, and a person who may write to its program
- **WHEN** they create a task there with a title, description, assignee, priority, start and due day, and later set its status to Done
- **THEN** the stored task has those values, with the days as `xsd:date`, and its state goes from `open` to `closed`
- **AND** it is the same after a restart

#### Scenario: The answer to a create is lost

- **GIVEN** a task that was stored, and whose answer never arrived
- **WHEN** the same request is sent again
- **THEN** it succeeds with the stored task, and there is one task
- **AND** the same ID with other values is refused

#### Scenario: Links to other work

- **GIVEN** a task, another task and a stored GitHub issue
- **WHEN** a person makes the issue a blocker by `owner/repo#number`, and the other task the parent, and later another person removes the blocker
- **THEN** both links are stored, and after the removal only the parent is left

#### Scenario: Sub-items

- **GIVEN** two tasks, and a third whose parent is the first
- **WHEN** a person opens the first, then gives the third the second as its parent, and opens both again
- **THEN** the first lists the third as a sub-item before the change and not after it, and the second lists it only after it
- **AND** the third shows its parent each time

#### Scenario: Values that are refused

- **GIVEN** a stored task and a request for it with one wrong value
- **WHEN** the value is an empty title, no project, a project outside the portfolio, an unknown status, priority or field, a day that does not exist, or a due day before the start day
- **OR** an assignee who may not read the task, the task itself as parent or blocker, a parent that is not stored, or an `owner/repo#number` that two items have
- **THEN** it is refused with a reason that names the field, and nothing is stored

#### Scenario: A GitHub issue is not a task

- **GIVEN** a stored GitHub issue
- **WHEN** a person sends a change for it
- **THEN** it is refused with the reason that GitHub holds its record

#### Scenario: A cost is refused

- **GIVEN** a request with an estimated or actual cost
- **WHEN** it is sent
- **THEN** it is refused, and no `work.cost.` value is stored

### Requirement: Every save of a task records who, when and what

Each stored change of any field SHALL add one `work.item.change` record in the same write, with the signed-in person, the time and each
changed field: its old and new value, for a list what was added and removed, and for the description no text. No later save SHALL
change or remove a record. A save that changes nothing SHALL add none. An open task SHALL always have room
for one save that sets it to Done, by any permitted writer.

#### Scenario: Status changes

- **GIVEN** a task that one person created and another set to In Progress and then to Done
- **WHEN** its history is read
- **THEN** it has three records in order, each with the right person and time, and the last two give the old and new status

#### Scenario: A claimed name

- **GIVEN** a signed-in person who sends another name in `X-User-Id`
- **WHEN** they save a task
- **THEN** the record names the signed-in person

#### Scenario: A save that fails

- **GIVEN** a save that the graph refuses
- **WHEN** the task is read
- **THEN** neither its values nor its history changed

#### Scenario: Every other field changes

- **GIVEN** a task with 200 blockers
- **WHEN** a person saves a new title, assignee, priority, both days and parent, then one more blocker and one fewer, another project, and a new description
- **THEN** the records hold the old and new value of each single field, and only the added or removed blocker and project
- **AND** the last says that the description changed, without its old or new text

#### Scenario: Many edits before a status change

- **GIVEN** a task with a long list of blockers, edited until a further edit is refused because the task is too large
- **WHEN** a person sets its status to Done, and later to Todo and to Done again
- **THEN** each is stored with its record, the task is closed, and every earlier record is still there
- **AND** an edit of another field, alone or together with the status, is refused with that reason and stores nothing

#### Scenario: The last reopen

- **GIVEN** a closed task with long valid IDs, close to the size limit for status changes, and two writers, one with a short ID and one with the longest valid ID
- **WHEN** the first reopens it and the second sets it to Done, again and again, until a reopen is refused
- **THEN** after every accepted reopen, Done is stored with its record
- **AND** the refused reopen gives the size as the reason, and the task is still closed with its history unchanged

#### Scenario: Making room

- **GIVEN** a task that refuses edits because it is too large, with a long description
- **WHEN** a person saves a much shorter description, and then a new title
- **THEN** both are stored with their records

#### Scenario: Backup, restore and export

- **GIVEN** tasks with history
- **WHEN** they are backed up and restored, and also exported
- **THEN** the restored records equal the originals, and the export holds each record as JSON

### Requirement: Two people never overwrite each other unseen

A change SHALL name the revision of the task it was made from. When the task has changed since, the change SHALL be refused with the
current task, unless every value it names is stored already.

#### Scenario: Two edits at once

- **GIVEN** two people who opened the same task
- **WHEN** both save, one the title and the other the status
- **THEN** one save is stored, and the other is refused with the current task and who changed it
- **AND** the second person's form still holds what they typed, and they can save it on the new version

#### Scenario: The answer to a change is lost

- **GIVEN** a change that was stored, and whose answer never arrived
- **WHEN** it is sent again
- **THEN** it succeeds, and there is one record of it

#### Scenario: The graph does not answer

- **GIVEN** a graph that does not answer
- **WHEN** a person saves a task
- **THEN** the answer says that it may not be saved and can be sent again, and the form keeps the text

### Requirement: A role on a program decides who sees and changes its tasks

Reading a task SHALL need the read role on a program of one of its projects. Creating or changing one SHALL need the write role on the
programs of all its projects, before and after the change. The backend SHALL check this, whatever the page shows.

#### Scenario: A role on one program of two

- **GIVEN** a task in each of two programs, and a person with the write role on the first program only
- **WHEN** they list tasks, change the first, ask for the second, change the second, and move the first to the second program
- **THEN** the list has the first only, the change is stored, the second answers as a task that does not exist, and the move is refused

#### Scenario: The read role

- **GIVEN** a person with the read role on a program
- **WHEN** they create or change a task in it
- **THEN** the answer is 403, nothing is stored, and the page offers them no form

#### Scenario: A link to something hidden

- **GIVEN** a task that is blocked by a task in a program that the reader may not see
- **WHEN** they read the first task
- **THEN** it says that it is blocked by an item they cannot see, without its title or ID
- **AND** when they save another field, that link stays

#### Scenario: A project that left the portfolio

- **GIVEN** a task whose only project is no longer in the portfolio
- **WHEN** Work is read
- **THEN** a person with a role on all programs sees it apart from the projects, and one with the write role can give it another project

### Requirement: Tasks and GitHub issues are in one table and one board

The Work page SHALL show the tasks and the GitHub issues of a project in one table and on one board. A failed read of tasks SHALL be
shown as failed, never as no tasks, and SHALL NOT hide the issues; the same holds the other way round.

#### Scenario: A project with both

- **GIVEN** a project with a repository and a task that is In Progress
- **WHEN** the table and the board are shown
- **THEN** both kinds are rows of one table and cards on one board, and each says which it is
- **AND** the task is in the repository's In Progress column, whatever its capitals

#### Scenario: Only a task can be edited

- **GIVEN** a person with the write role
- **WHEN** they open a task, and then a GitHub issue
- **THEN** the task has a form and a button to complete it, and the issue has no control that edits it

#### Scenario: One source fails

- **GIVEN** a backend that does not answer for tasks, or a GitHub read that fails
- **WHEN** Work is shown
- **THEN** the other source's items are shown, and a notice names what could not be read and why

#### Scenario: Assigned to me

- **GIVEN** tasks and GitHub issues assigned to two people in several projects, and only the first has entered a GitHub handle
- **WHEN** each chooses the filter for their own work
- **THEN** the first sees their tasks and their issues
- **AND** the second sees their tasks, and a note that issues need their GitHub handle

#### Scenario: Keyboard and screen reader

- **GIVEN** a person who uses only a keyboard
- **WHEN** they create a task, get a refusal, correct the field and save
- **THEN** focus goes to the refused field and then to the saved task, and each result is announced

### Requirement: A GitHub assignee is matched to a person by the handle they entered

Only the person SHALL be able to set their GitHub handle. They, and a person with the admin role on all programs, SHALL be able to clear it. An observed
item SHALL keep every assignee as GitHub names them, and SHALL be `work.relation.assigned-to` each person whose handle is that name,
capitals ignored. A name that fits no person, or more than one, SHALL be shown as GitHub gives it and never as unassigned. A handle
SHALL NOT affect sign-in or any role.

#### Scenario: A handle added later

- **GIVEN** an open issue assigned to `Ada-L` and to `someone-else`, and a person Ada without a handle
- **WHEN** Ada enters `ada-l`, and the repository is observed again
- **THEN** the issue is assigned to Ada, and still has both names as GitHub gives them
- **AND** the Work page shows Ada and `someone-else`

#### Scenario: A restart

- **GIVEN** a person with a handle
- **WHEN** SemTeams restarts, also with a new name for them in the sign-in file
- **THEN** the handle is still there

#### Scenario: A renamed or cleared handle

- **GIVEN** an issue that is assigned to a person by their handle
- **WHEN** the account is renamed on GitHub or the person clears the handle, and the repository is observed again
- **THEN** the issue shows the name GitHub gives and is not linked to the person, until they enter the new handle

#### Scenario: Two people and one handle

- **GIVEN** a person with the handle `ada-l`
- **WHEN** another person enters `Ada-L`
- **THEN** it is refused with the reason that someone has it
- **AND** if two people have it all the same, an issue assigned to it is linked to neither

#### Scenario: A handle whose holder left

- **GIVEN** a person who is no longer in the sign-in file and whose entity still has the handle `ada-l`
- **WHEN** an admin on all programs clears it, and another person then enters `ada-l`
- **THEN** both succeed, and after the next observation issues assigned to `ada-l` are linked to the second person only

#### Scenario: Entering a handle for somebody else

- **GIVEN** a person with the admin role on all programs
- **WHEN** they send a handle for another person, who has one or has none
- **THEN** the answer is 403, and that person's handle does not change

#### Scenario: A handle gives no access

- **GIVEN** a person with the read role who enters the handle of someone with the admin role
- **WHEN** they try to change a task, or to clear the handle of another person
- **THEN** the answer is 403

#### Scenario: An issue without an assignee

- **GIVEN** an issue that GitHub gives no assignee, and one whose repository could not be read
- **WHEN** Work is shown
- **THEN** only the first is shown as unassigned

#### Scenario: A list of assignees that is not whole

- **GIVEN** an item with a stored assignee, and an answer that counts more assignees than it lists and does not list the stored one
- **WHEN** it is observed
- **THEN** the stored one stays, the listed ones are added, and the repository's state is `partial` and names the issue
