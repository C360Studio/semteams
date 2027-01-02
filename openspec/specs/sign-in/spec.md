# sign-in Specification

## Purpose
Let only listed people use SemTeams, each through their own account at an OpenID Connect provider, and record on every run, chat message and approval who it was.
## Requirements
### Requirement: Sign-in is set up or switched off on purpose

SemTeams SHALL start only when `SEMTEAMS_SIGN_IN` is `off` or names a valid sign-in file. The client secret SHALL be read only
from `SEMTEAMS_OIDC_CLIENT_SECRET`. A refusal SHALL name the setting to fix and SHALL NOT print the secret. Starting SHALL NOT
need the provider to be reachable.

#### Scenario: Nothing is set

- **GIVEN** `SEMTEAMS_SIGN_IN` is not set
- **WHEN** SemTeams starts
- **THEN** it exits with an error that names the variable and both choices, before it connects to NATS

#### Scenario: A file that cannot be trusted

- **GIVEN** a sign-in file with an unknown field, two people with one id or one account, a person whose issuer is not the configured one, an unknown role, a program that is not in the configured portfolio, an issuer that is not HTTPS, a public address that is neither HTTPS nor `localhost`, or no client secret in the environment
- **WHEN** SemTeams starts
- **THEN** it exits with an error that names the problem

#### Scenario: Sign-in is off

- **GIVEN** `SEMTEAMS_SIGN_IN` is `off`
- **WHEN** a request arrives with `X-User-Id: someone`
- **THEN** it runs as the built-in person `local-operator` with the admin role on all programs, and the UI says that sign-in is off

### Requirement: Only a listed account gets a session

Sign-in SHALL use the OpenID Connect authorization code flow with PKCE `S256`. It SHALL find the person by issuer and subject,
never by email. A session SHALL last at most 24 hours and SHALL end at sign-out or restart.

#### Scenario: A listed person signs in

- **GIVEN** a person in the sign-in file
- **WHEN** they finish the provider's sign-in
- **THEN** they return to the page on this site that they asked for, with a session cookie that scripts in the page cannot read
- **AND** the session answer gives their name and roles

#### Scenario: An account that is not listed

- **GIVEN** a valid account whose issuer and subject are not in the file, whatever its name or email
- **WHEN** it finishes the provider's sign-in
- **THEN** no session starts, and the page shows the issuer and subject to give to the operator

#### Scenario: Signing out

- **GIVEN** a signed-in person
- **WHEN** they sign out and the old cookie is sent again
- **THEN** the request is refused
- **AND** a sign-out sent as a `GET`, or from another site, does not end the session

#### Scenario: The return address

- **GIVEN** a sign-in link whose return address is on another site
- **WHEN** sign-in finishes
- **THEN** the person lands on this site's home page

### Requirement: Sign-in trusts only a verified reply to this browser

Each attempt SHALL have a new state, nonce and verifier, tied to the browser that started it. Provider addresses SHALL be HTTPS.
An ID token SHALL be accepted only when its signature, expiry and nonce are valid, its issuer is the configured one, its subject
is not empty, the configured client is its only audience, and its authorized party, when present, is that client.

#### Scenario: A token that cannot be trusted

- **GIVEN** a token with the wrong nonce, issuer or signature, an empty subject, an expired time, another client as audience, our client beside a second audience, or an authorized party that is not our client
- **WHEN** it comes back from the provider
- **THEN** no session starts

#### Scenario: An insecure provider address

- **GIVEN** a provider whose discovery document gives an authorization, token or key address that is not HTTPS, `localhost` included
- **WHEN** someone starts to sign in
- **THEN** sign-in is refused, and nothing is sent to that address

#### Scenario: A callback that this browser did not start

- **GIVEN** a callback whose attempt cookie is missing, changed, older than ten minutes, or for another state
- **WHEN** it arrives, even with a valid code
- **THEN** no session starts, the code is not exchanged, and the attempt cookie is cleared

#### Scenario: The proxy logs

- **GIVEN** each of the three Caddyfiles
- **WHEN** a callback succeeds, is refused, or finds the backend down
- **THEN** neither the code nor the state is in Caddy's output

### Requirement: Every backend request has a verified person and role

Every route on the backend's main port except `/health`, `/healthz`, `/readyz` and the sign-in routes SHALL need a session and a
role on all programs: read for reading runs, the graph and the state of the work observation, write for chat, approvals, chain
decisions and links between work entities, and admin for every route that is not listed. A role on a named program SHALL NOT
count as a role on all programs. The server SHALL set the identity from the session and ignore one sent by the caller.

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

### Requirement: A live stream does not outlive its session

A live stream from the backend SHALL end at session expiry or 120 seconds after it was admitted, whichever is earlier, whatever the
server's write timeout is. Connecting again SHALL check the session again.

#### Scenario: Signing out with a stream open

- **GIVEN** a server write timeout longer than 120 seconds, and a person with an open activity stream
- **WHEN** they sign out
- **THEN** the stream ends at most 120 seconds after it was admitted, and connecting again is refused

#### Scenario: The session expires with a stream open

- **GIVEN** the same server, and a session that expires 30 seconds after the stream was admitted
- **WHEN** it expires
- **THEN** the stream ends then, and connecting again is refused

### Requirement: Work shows only the programs a person may read

Every SvelteKit `/api/*` route SHALL check the caller's session with the backend, and refuse when it cannot. `/api/work/*` SHALL
return only programs the person may read, SHALL remove the others before any lookup, and SHALL read run data as that person. Details
of a portfolio problem SHALL go only to a person with a role on all programs, and to the server log.

#### Scenario: One program of two

- **GIVEN** a portfolio with two programs and a person who may read the first
- **WHEN** they open Work and then ask for an item in a repository that only the second program has
- **THEN** they see the first program only, and the item answers as an unknown repository does

#### Scenario: A mistake in a hidden program

- **GIVEN** the same person, and a portfolio whose second program is invalid
- **WHEN** they open Work
- **THEN** the answer is 503 with the problem's code and a general message, and names no project or repository

#### Scenario: Run overlays without access to runs

- **GIVEN** the same person
- **WHEN** an item's linked runs are read
- **THEN** the overlay is unknown with a reason, never "no runs"

#### Scenario: The backend does not answer

- **GIVEN** the session check fails for a reason other than a missing session
- **WHEN** a work route is called
- **THEN** the answer is 503 and carries no work data

### Requirement: A signed-in person is one graph entity

Startup SHALL write one `work.person` entity for each listed person, with the operator's id as its last segment, their name,
authority `native` and source kind `semteams`. Each person SHALL have exactly one issuer and subject pair. The entity's ID SHALL
be the identity on their runs and approvals. The issuer, subject, email and roles SHALL NOT be written to the graph.

#### Scenario: Restarting with a changed name

- **GIVEN** a listed person whose entity exists
- **WHEN** their name changes in the file and SemTeams restarts
- **THEN** there is still one entity for them, with the new name

#### Scenario: Switching provider

- **GIVEN** a listed person who signed in under one issuer
- **WHEN** the configured issuer and that person's issuer and subject are replaced, their id is kept, and SemTeams restarts
- **THEN** signing in at the new provider gives the same entity ID, and the old account is refused

