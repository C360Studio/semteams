## ADDED Requirements

### Requirement: A person can keep goals in SemTeams

`POST /work-graph/goals` SHALL store a goal as one `work.goal` with authority `native` and source kind `semteams`, and `PATCH
/work-graph/goals/{id}` SHALL change the fields it names and no others. A goal SHALL have a title, one state of `open`, `reached` and
`dropped`, and at most one goal above it. SemTeams SHALL NOT remove a goal, derive its state from work, or create one by itself.

#### Scenario: A goal from start to end

- **GIVEN** a person with the write role on all programs
- **WHEN** they create a goal with a title and description, a second goal below it, and later set the second to Reached
- **THEN** both are stored with those values and the link between them, and only the second has the state `reached`
- **AND** it is the same after a restart, and after a backup and restore

#### Scenario: The answer to a create is lost

- **GIVEN** a goal that was stored, and whose answer never arrived
- **WHEN** the same request is sent again
- **THEN** it succeeds and there is one goal
- **AND** the same ID with other values is refused

#### Scenario: Values that are refused

- **GIVEN** stored goals, one below the other, and a request with one wrong value
- **WHEN** the value is an empty title, an unknown state or field, a parent that is not a stored goal, the goal itself as parent, or a parent that is below it
- **THEN** it is refused with a reason that names the field, and nothing is stored

#### Scenario: A circle that two saves made

- **GIVEN** two goals that are each above the other
- **WHEN** goals are read
- **THEN** the answer arrives, both goals are in it, and the page shows both

### Requirement: Every save of a goal records who, when and what

Each stored change of a goal SHALL add one `work.goal.change` record in the same write, in the form, and under the limits, that
`native-tasks` sets for a task, with the goal's state in place of the task's status. A change SHALL name the revision it was made from, and SHALL be
refused with the current goal when the goal has changed since, unless every value it names is stored already.

#### Scenario: The history of a goal

- **GIVEN** a goal that one person created, and another renamed, moved below another goal and set to Dropped, in three saves
- **WHEN** its history is read
- **THEN** it has four records in order with the right person and time, and the last three hold the old and new title, parent and state

#### Scenario: Two edits at once

- **GIVEN** two people who opened the same goal
- **WHEN** both save, one the title and the other the state
- **THEN** one save is stored, and the other is refused with the current goal, and that person's form keeps what they typed

#### Scenario: A full goal can still be closed

- **GIVEN** an open goal that refuses other edits because it is too large
- **WHEN** a person sets it to Reached
- **THEN** it is stored with its record

### Requirement: Work is linked to the goals it serves

A task, a stored GitHub issue, a project and a program SHALL be able to serve any number of goals, as `work.relation.serves` from it to the goal. Each
link added or removed SHALL be recorded in the same write on the entity that serves, with the person and the time. Any person with the
write role on all programs SHALL be able to remove any such link. SemTeams SHALL NOT infer a link or write one to GitHub.

#### Scenario: Each kind of work

- **GIVEN** a goal, and a stored program, project, GitHub issue and task
- **WHEN** a person links the first three with `POST /work-graph/goal-links`, the issue by `owner/repo#number`, and sets the goal on the task
- **THEN** all four serve the goal, and each has one record that names the goal and the person

#### Scenario: One item and several goals

- **GIVEN** an issue that serves two goals
- **WHEN** a third is added and the first is removed by another person
- **THEN** it serves the second and the third, and its records name who added and who removed each

#### Scenario: The next observation

- **GIVEN** an issue that serves a goal
- **WHEN** its title changes on GitHub and its repository is observed again
- **THEN** it has the new title and still serves the goal, with its records

#### Scenario: The same request again

- **GIVEN** a stored link
- **WHEN** it is sent again, or removed twice
- **THEN** each answer is a success, and there is one record for the link and one for its removal

#### Scenario: Two links at the same moment

- **GIVEN** an issue that serves nothing
- **WHEN** two people link it to two goals at once, while its repository is observed
- **THEN** both links are stored with their records

#### Scenario: A link that is refused

- **GIVEN** a link whose goal is not a stored goal, whose start is not stored, or is a person or a goal, or is an `owner/repo#number` that two items have
- **WHEN** it is sent
- **THEN** it is refused with a reason that names the end, and nothing is stored
- **AND** a start that is a task is refused with a reason that names the task's form

#### Scenario: The graph does not answer

- **GIVEN** a graph that does not answer
- **WHEN** a goal or a link is saved
- **THEN** the answer says that it may not be saved and can be sent again

### Requirement: Work under something that serves a goal serves it too

An item SHALL count as work for a goal when it serves it, or when one of these does: an item above it, a project it is part of, the program of that
project, or an open goal below that goal. A goal that is not open SHALL pass nothing to the goal above it. Only the present portfolio SHALL count: its
programs and projects, the issues that the last complete read of their repository listed, and every task.

#### Scenario: Through each level

- **GIVEN** a goal with a goal below it, which a program serves, and that program has a project with an issue that has a sub-item in a second program
- **WHEN** the work of the upper goal is read
- **THEN** it includes the issue and the sub-item, each once

#### Scenario: A closed goal between

- **GIVEN** an open goal whose only work serves a goal below it
- **WHEN** the lower goal is set to Dropped
- **THEN** the upper goal has no open work, and that work serves no open goal

#### Scenario: Work that is gone

- **GIVEN** an open issue that serves a goal and was deleted on GitHub, and one whose repository left the portfolio
- **WHEN** everything else was read completely
- **THEN** neither counts as open work

#### Scenario: Items in a circle

- **GIVEN** two items that are each the parent of the other
- **WHEN** goals are read
- **THEN** the answer arrives, and each counts once

### Requirement: Work reports the gaps between goals and open work

`GET /work-graph/goals` SHALL give, for each open goal, whether it has no open work and whether all its open work is waiting, and SHALL list the open items
that serve no open goal. All open work is waiting when at least one open item has an open blocker and every other one has open sub-items. The
result SHALL be computed from stored links without a model, and SHALL NOT be stored. Without an open goal there SHALL be no finding.

#### Scenario: The three gaps

- **GIVEN** everything read completely, and three open goals: one without work, one whose two open items each have an open blocker, and one with a free item and a blocked one
- **WHEN** goals are read
- **THEN** the first has no open work, the second is all waiting, and the third has neither gap

#### Scenario: Only closed work is left

- **GIVEN** a goal whose items are all closed
- **WHEN** goals are read
- **THEN** it has no open work, and its state is still `open`

#### Scenario: A blocker that is finished

- **GIVEN** a goal whose one open item is blocked by a task
- **WHEN** the task is set to Done
- **THEN** the goal is no longer all waiting

#### Scenario: An epic whose parts are blocked

- **GIVEN** a goal served by an open issue that has no blocker and two open sub-items, each blocked
- **WHEN** goals are read
- **THEN** the goal is all waiting
- **AND** when one sub-item loses its blocker, it is not

#### Scenario: Open work without a goal

- **GIVEN** an open goal served by one project of two, and open items in both
- **WHEN** goals are read
- **THEN** the items of the other project are listed under that project, and no item of the first

#### Scenario: No goals

- **GIVEN** a portfolio and no goal
- **WHEN** Work is shown
- **THEN** the board and the table are as without this capability, and the Goals view says that there are no goals and reports no gap

### Requirement: A gap is never claimed from an incomplete read

A gap SHALL be `known` only when the evidence for it was read completely, and otherwise `unknown` with the sources that were not and their reasons. A
failed read of the graph SHALL be an error, never an empty list of goals.

#### Scenario: One repository fails

- **GIVEN** a failed repository, a goal with no open work elsewhere, and a goal with a free open item in a complete repository
- **WHEN** goals are read
- **THEN** the first goal's work is `unknown` with the repository and its reason, and the second has no gap
- **AND** the failed repository's items are not listed as work without a goal, and the page says so

#### Scenario: A blocker that is not in the portfolio

- **GIVEN** a goal whose one open item is blocked only by an issue of a repository that the portfolio does not list
- **WHEN** goals are read
- **THEN** whether its work is all waiting is `unknown`, and the reason names the item

#### Scenario: Right after a start

- **GIVEN** stored goals and links, and a first observation that has not ended
- **WHEN** goals are read
- **THEN** the goals and links are there, no absent work is `known`, and the reason is that reading is not finished

#### Scenario: Only tasks

- **GIVEN** a portfolio without repositories, a goal, and no task that serves it
- **WHEN** goals are read
- **THEN** that it has no open work is `known`

#### Scenario: The graph stops part of the way

- **GIVEN** a graph that answers the first page of items and not the second
- **WHEN** goals are read
- **THEN** the answer is an error, and the page says that goals could not be read and not that there are none

### Requirement: Goals need a role on all programs

Reading goals SHALL need the read role on all programs, and changing a goal or a goal link the write role on all programs. Changing the goals of a task SHALL
need the right to change the task and to read goals. The backend SHALL check this, whatever the page shows.

#### Scenario: A role on one program

- **GIVEN** a person with the write role on one program only, and a task there that serves a goal
- **WHEN** they read goals, open the task, change its title, and try to change its goals
- **THEN** the first answer is 403, the task says that it serves a goal they cannot see, the title is stored and the goal kept, and the last is refused

#### Scenario: The read role

- **GIVEN** a person with the read role on all programs
- **WHEN** they open the Goals view, and send a new goal and a link to the backend
- **THEN** they see goals and gaps and no form, and both requests are answered 403

### Requirement: Work has a Goals view

The Work page SHALL offer goals as a third view beside board and table, kept in the URL. It SHALL show goals nested, each with its state, its number of open
items and its gaps, the open work without a goal by project, and the time of the oldest complete read behind it. An opened item SHALL show the goals it serves
itself and those it serves through something else, named apart.

#### Scenario: From a gap to the work

- **GIVEN** open work without a goal, in a repository with more items than the table shows
- **WHEN** a person opens an issue from that list and links it to a goal in its panel
- **THEN** the panel shows the goal, and the issue is no longer in the list

#### Scenario: A goal through a project

- **GIVEN** an issue in a project that serves a goal
- **WHEN** it is opened
- **THEN** its panel names the goal and the project it comes through, and offers no control that removes it there

#### Scenario: Keyboard and screen reader

- **GIVEN** a person who uses only a keyboard
- **WHEN** they open the view, create a goal, get a refusal, correct the field, save and close the panel
- **THEN** focus goes to the refused field, then to the saved goal, then to its entry in the list, and each result is announced
