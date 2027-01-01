## MODIFIED Requirements

### Requirement: Status report execution via the research pack and `/status` operator command

SemTeams SHALL expose `/status` as an operator slash command and UI action chip alongside `/research`. Dispatch SHALL
republish it as an `@status` message that the coordinator routes into the `research` pack, with no separate
`program-report` rule pack or role set. With no request it SHALL ask for the status of every configured project. No
built-in dispatch command SHALL be named `status`; the agent-loop lookup SHALL be `/loop [loop_id]`.

#### Scenario: `/status` hint routes through dispatch and coordinator to the research pack

- **GIVEN** an operator submits `/status summarize portfolio activity across semteams and semengine` from the UI chat bar or dispatch API
- **WHEN** `teamhint` processes the command and the coordinator evaluates the `@status` hint
- **THEN** `teamhint` SHALL rewrite and republish the message as `@status summarize portfolio activity across semteams and semengine`
- **AND** the coordinator persona SHALL classify the portfolio status request as `decide(action="research")`, spawning `researcher-research-plan`

#### Scenario: `/status` with no request, or with one word, starts the report

- **GIVEN** the shipped dispatch component with the SemTeams product commands loaded
- **WHEN** an operator submits `/status` alone, or `/status semteams`
- **THEN** dispatch SHALL run the status report command, not the agent-loop lookup, and SHALL NOT answer "Unknown command"
- **AND** the republished message SHALL start with `@status` and, when the operator gave no request, SHALL ask for every configured project

#### Scenario: `/loop` shows one agent loop

- **GIVEN** an operator submits `/loop`, or `/loop <loop_id>`
- **WHEN** dispatch matches the command
- **THEN** it SHALL answer with the current or named loop's state
- **AND** `/loops` SHALL still list the operator's active loops

#### Scenario: Research gather rule permits `github_read`

- **GIVEN** `configs/rules/research/02-plan-to-gather.json` spawns `researcher-research-gather` for each planned subtopic
- **WHEN** the rule's `publish_agent` action is inspected or executed
- **THEN** its `tools` allowlist SHALL include `"github_read"` alongside `"read_loop_result"`, `"web_search"`, `"bash"`, `"scratchpad"`, and `"decide"`
