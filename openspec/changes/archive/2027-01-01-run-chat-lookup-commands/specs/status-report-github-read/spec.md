## MODIFIED Requirements

### Requirement: Status report execution via the research pack and `/status` operator command

SemTeams SHALL expose `/status` as an operator slash command and UI action chip alongside `/research`. Dispatch SHALL
republish it as an `@status` message that the coordinator routes into the `research` pack, with no separate
`program-report` rule pack or role set. A bare `/status` command SHALL ask for the status of every configured project. No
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
- **AND** for `/status` alone the republished message SHALL be an explicit `@status` request for all configured projects
- **AND** a supplied request SHALL be preserved after `@status`
- **AND** the command's help SHALL say that it starts research across all configured projects by default and that `/loop [loop_id]` is the free lookup

#### Scenario: `/status` with a Work item selected is scoped to that item

- **GIVEN** an operator has selected a Work item in the UI
- **WHEN** they submit `/status` from the chat bar
- **THEN** the sent message SHALL keep the leading `[Work item: ...]` header, with `/status` after it
- **AND** the coordinator persona SHALL treat it as a status request scoped to that item, not to every configured project

#### Scenario: The plain word "status" adds no trigger

- **GIVEN** an operator sends the chat message `status` with no leading slash
- **WHEN** the coordinator evaluates it
- **THEN** its ordinary intent and clarification rules SHALL apply, with no rule that the word alone starts a report

#### Scenario: `/loop` shows one agent loop

- **GIVEN** an operator submits `/loop`, or `/loop <loop_id>`
- **WHEN** dispatch matches the command
- **THEN** it SHALL answer with the current or named loop's state
- **AND** `/loops` SHALL still list the operator's active loops, each with an id that `/loop <loop_id>` accepts

#### Scenario: `/loop` with no id finds the operator's latest active run

- **GIVEN** an operator submits `/loop` with no id, on a channel with no unfinished loop of theirs
- **WHEN** one or more runs they started still have an unfinished loop, including a loop that a rule started
- **THEN** dispatch SHALL answer with the state of the unfinished loop that started last in the run that started last
- **AND** it SHALL NOT show a run that another user started
- **AND** with no such run it SHALL answer "No active loop"

#### Scenario: Research gather rule permits `github_read`

- **GIVEN** `configs/rules/research/02-plan-to-gather.json` spawns `researcher-research-gather` for each planned subtopic
- **WHEN** the rule's `publish_agent` action is inspected or executed
- **THEN** its `tools` allowlist SHALL include `"github_read"` alongside `"read_loop_result"`, `"web_search"`, `"bash"`, `"scratchpad"`, and `"decide"`
