## MODIFIED Requirements

### Requirement: Every backend request has a verified person and role

Every route on the backend's main port except the health checks and the sign-in routes SHALL need a session. Every route SHALL need the
role on all programs in the scenario *Which role a route needs*, except the task and handle routes, whose checks are in `native-tasks`. A
role on a named program SHALL NOT count as a role on all programs. The server SHALL set the identity from the session and ignore one sent
by the caller.

#### Scenario: Which role a route needs

- **GIVEN** the health checks `/health`, `/healthz` and `/readyz`, which need no session, and every other route
- **WHEN** a person calls one
- **THEN** reading runs, the graph, the state of the work observation and goals needs read
- **AND** chat, approvals, chain decisions, links between work entities, goals and goal links need write, and every route that is not listed needs admin

#### Scenario: No session

- **GIVEN** sign-in is on
- **WHEN** a request without a valid session reaches any other route, including while services are starting
- **THEN** the answer is 401 and the route does not run

#### Scenario: A claimed name

- **GIVEN** a signed-in person with the write role on all programs
- **WHEN** they approve a tool call with another name in `X-User-Id` and in the request body
- **THEN** the approval is recorded against the signed-in person

#### Scenario: Too low a role

- **GIVEN** a person with the read role on all programs, and a person with a role on one program only
- **WHEN** the first sends a chat message and the second lists runs
- **THEN** both answers are 403

#### Scenario: A program with a confusing id

- **GIVEN** a portfolio with a program whose id is `*`, and a person who is admin on that program only
- **WHEN** they list runs, and open Work
- **THEN** the first answer is 403, and Work shows that one program

#### Scenario: A route nobody listed

- **GIVEN** a backend route that is missing from the role table
- **WHEN** a person with the write role on all programs calls it
- **THEN** the answer is 403

#### Scenario: A change sent from another site

- **GIVEN** a signed-in person whose browser is on another site
- **WHEN** that site sends a chat message to SemTeams
- **THEN** it is refused

#### Scenario: Linking work

- **GIVEN** a person with the read role on all programs, a person with the write role on one program only, and a person with the write role on all programs
- **WHEN** each sends the same link between two work entities, with another name in `X-User-Id`
- **THEN** the first two answers are 403, and the third link is recorded against the signed-in person

#### Scenario: The task routes

- **GIVEN** a request without a session, and a person with the write role on one program only
- **WHEN** the first lists tasks, and the second creates a task in that program and then sends a chat message
- **THEN** the answers are 401, a stored task, and 403
