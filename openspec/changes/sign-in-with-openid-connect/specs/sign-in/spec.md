# sign-in Specification

## ADDED Requirements

### Requirement: Sign-in is set up or switched off on purpose

SemTeams SHALL start only when `SEMTEAMS_SIGN_IN` is `off` or names a valid sign-in file. The client secret SHALL be read only
from `SEMTEAMS_OIDC_CLIENT_SECRET`. A refusal SHALL name the setting to fix and SHALL NOT print the secret. Starting SHALL NOT
need the provider to be reachable.

#### Scenario: Nothing is set

- **GIVEN** `SEMTEAMS_SIGN_IN` is not set
- **WHEN** SemTeams starts
- **THEN** it exits with an error that names the variable and both choices, before it connects to NATS

#### Scenario: A file that cannot be trusted

- **GIVEN** a sign-in file with an unknown field, two people with one id or one account, an unknown role, a program that is not in the configured portfolio, a public address that is neither HTTPS nor `localhost`, or no client secret in the environment
- **WHEN** SemTeams starts
- **THEN** it exits with an error that names the problem

#### Scenario: Sign-in is off

- **GIVEN** `SEMTEAMS_SIGN_IN` is `off`
- **WHEN** a request arrives with `X-User-Id: someone`
- **THEN** it runs as the built-in person `local-operator` with the admin role on all programs, and the UI says that sign-in is off

### Requirement: Only a listed account gets a session

Sign-in SHALL use the OpenID Connect authorization code flow with PKCE `S256`, state and nonce, and SHALL accept only a valid ID
token from the configured issuer for the configured client. It SHALL find the person by issuer and subject, never by email. A
session SHALL last at most 24 hours and SHALL end at sign-out or restart.

#### Scenario: A listed person signs in

- **GIVEN** a person in the sign-in file
- **WHEN** they finish the provider's sign-in
- **THEN** they return to the page on this site that they asked for, with a session cookie that scripts in the page cannot read
- **AND** the session answer gives their name and roles

#### Scenario: An account that is not listed

- **GIVEN** a valid account whose issuer and subject are not in the file, whatever its name or email
- **WHEN** it finishes the provider's sign-in
- **THEN** no session starts, and the page shows the issuer and subject to give to the operator

#### Scenario: A reply that cannot be trusted

- **GIVEN** a reply with the wrong state, nonce, issuer, audience or signature, or an expired token
- **WHEN** it reaches the callback
- **THEN** no session starts

#### Scenario: Signing out

- **GIVEN** a signed-in person
- **WHEN** they sign out and the old cookie is sent again
- **THEN** the request is refused

#### Scenario: The return address

- **GIVEN** a sign-in link whose return address is on another site
- **WHEN** sign-in finishes
- **THEN** the person lands on this site's home page

### Requirement: Every backend request has a verified person and role

Every route on the backend's main port except `/health`, `/healthz`, `/readyz` and the sign-in routes SHALL need a session and a
role on all programs: read for reading runs and the graph, write for chat, approvals and chain decisions, and admin for every
route that is not listed. The server SHALL set the identity from the session and ignore one sent by the caller.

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

#### Scenario: A route nobody listed

- **GIVEN** a backend route that is missing from the role table
- **WHEN** a person with the write role on all programs calls it
- **THEN** the answer is 403

#### Scenario: A change sent from another site

- **GIVEN** a signed-in person whose browser is on another site
- **WHEN** that site sends a chat message to SemTeams
- **THEN** it is refused

### Requirement: Work shows only the programs a person may read

Every SvelteKit `/api/*` route SHALL check the caller's session with the backend, and refuse when it cannot. `/api/work/*` SHALL
return only programs the person may read, and SHALL read run data as that person.

#### Scenario: One program of two

- **GIVEN** a portfolio with two programs and a person who may read the first
- **WHEN** they open Work and then ask for an item in a repository that only the second program has
- **THEN** they see the first program only, and the item answers as an unknown repository does

#### Scenario: Run overlays without access to runs

- **GIVEN** the same person
- **WHEN** an item's linked runs are read
- **THEN** the overlay is unknown with a reason, never "no runs"

#### Scenario: The backend does not answer

- **GIVEN** the session check fails for a reason other than a missing session
- **WHEN** a work route is called
- **THEN** the answer is 503 and carries no work data

### Requirement: A signed-in person is one graph entity

Startup SHALL write one `work.person` entity for each listed person, with the operator's id as its last segment, their name, and
their GitHub login as an alias when given. That entity's ID SHALL be the identity on their runs and approvals. The
provider's subject and the email SHALL NOT be written to the graph.

#### Scenario: Restarting with a changed name

- **GIVEN** a listed person whose entity exists
- **WHEN** their name changes in the file and SemTeams restarts
- **THEN** there is still one entity for them, with the new name

#### Scenario: Two accounts, one person

- **GIVEN** a person listed with an account at each of two issuers
- **WHEN** the configured issuer changes from the first to the second and they sign in again
- **THEN** their identity is the same entity ID

#### Scenario: The GitHub login finds the person

- **GIVEN** a person listed with a GitHub login
- **WHEN** the graph is asked which entity has the alias `github:<login>`
- **THEN** it answers with that person's entity
