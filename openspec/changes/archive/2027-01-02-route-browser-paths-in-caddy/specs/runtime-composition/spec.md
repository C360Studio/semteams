## ADDED Requirements

### Requirement: The proxy files route every backend path the browser calls

Each Caddyfile in `ui/` SHALL send every backend path that the browser code calls to the backend, with the caller's cookie.
`ui/Caddyfile` and `ui/Caddyfile.dev` SHALL open no message-log address other than `/message-logger/entries`. A UI test SHALL
fail when browser code names an address that a Caddyfile does not route and that is not known to be something else.

#### Scenario: Runs behind the production-like proxy

- **GIVEN** SemTeams served through `ui/Caddyfile`
- **WHEN** the page asks for graph facts, a loop's timeline, a GraphQL query or the message list
- **THEN** each request reaches the backend with the caller's cookie, GraphQL at `/graph-gateway/graphql`
- **AND** the page at `/graph` still comes from the UI server

#### Scenario: Reading the message log

- **GIVEN** SemTeams served through `ui/Caddyfile` with sign-in on
- **WHEN** a person without the read role on all programs asks for the message list
- **THEN** the backend answers 403
- **AND** a request for any other message-log address never reaches the backend through that proxy

#### Scenario: A new path nobody routed

- **GIVEN** browser code that calls a backend path which one Caddyfile does not route
- **WHEN** the UI tests run
- **THEN** they fail and name the file, the path and that Caddyfile
