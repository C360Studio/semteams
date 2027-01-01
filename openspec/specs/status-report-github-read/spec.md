# status-report-github-read Specification

## Purpose
TBD - created by archiving change github-read-adapter. Update Purpose after archive.
## Requirements
### Requirement: Product-local read-only GitHub evidence adapter

SemTeams SHALL provide a read-only product-local `github_read` tool registered under `agentic-tools` with its own
`github` tool category and server-configured credentials (`SEMTEAMS_GITHUB_TOKEN` or `GITHUB_TOKEN`), never exposing the
token to `bash`. The tool SHALL restrict reads to repositories declared in the operator's portfolio configuration
(`SEMTEAMS_PORTFOLIO_PATH`) and SHALL return channel-typed evidence records (`channel: "github"`, stable `locator`,
canonical `origin_id`, `source_class: "primary"`, `retrieved_at`, and `raw_body`) covering issues, pull requests,
releases, commits, and CI status. The tool SHALL distinguish initial baseline onboarding (`baseline: true`) from
incremental delta reads (`baseline: false`), SHALL track `last_checked_at` separately from `last_persisted_at` so
no-change checks (`no_change: true`) do not overwrite `watermark` or `last_persisted_at`, SHALL stage cursor updates per
run until `emit_research_artifact` succeeds so failed runs or same-run retries are replay-safe, and SHALL isolate
per-repository/per-kind fetch failures into `failures` without aborting healthy repository reads or advancing failed
cursors.

#### Scenario: Configured portfolio repository emits valid evidence records

- **GIVEN** a valid portfolio configuration and a GitHub API source serving issues, pull requests, releases, commits,
  and CI workflow runs for a configured repository
- **WHEN** `github_read` is invoked for that repository or its containing project/program on an initial baseline run
- **THEN** the tool SHALL return structured `research.EvidenceRecord` entries with `channel: "github"`,
  `source_class: "primary"`, a stable `github://` locator, canonical `origin_id`, non-zero `retrieved_at`, and
  non-empty `raw_body`, with `baseline: true` and `no_change: false`
- **AND** every returned record SHALL pass `research.EvidenceRecord.Validate()`

#### Scenario: Unconfigured repository is rejected

- **GIVEN** a portfolio configuration that does not include `other/unconfigured`
- **WHEN** `github_read` is invoked with `repository: "other/unconfigured"`
- **THEN** the tool SHALL reject the call with `ToolErrorInvalidArgs`
- **AND** it SHALL NOT issue any GitHub API request for that repository

#### Scenario: Second run over unchanged repositories yields no new activity

- **GIVEN** `github_read` has already observed and committed a repository's baseline issues, pull requests, releases,
  commits, and CI status
- **WHEN** `github_read` is invoked a second time over the same unchanged repository state
- **THEN** the tool SHALL return zero new evidence records (`records` empty), `baseline: false`, and `no_change: true`,
  and SHALL advance `last_checked_at` while preserving the prior `watermark` and `last_persisted_at`
- **AND** if a single object updates on a subsequent run, only that updated object SHALL be emitted as a new evidence
  record with `no_change: false`

#### Scenario: Run-scoped cursor staging replays idempotently on retry and does not advance on failed runs

- **GIVEN** a `github_read` call executed within a research run (`agent.run_id` present on tool call metadata)
- **WHEN** `github_read` is retried within the same run before `emit_research_artifact` commits the run, or a subsequent
  run executes after the prior run failed before `emit_research_artifact`
- **THEN** both calls SHALL evaluate against the pre-run committed cursor and return the identical delta records without
  dropping activity
- **AND** once `emit_research_artifact` succeeds and commits the run cursor, a subsequent run over unchanged state SHALL
  observe the committed cursor and return zero new records (`no_change: true`)

#### Scenario: Partial repository failure returns healthy repository evidence and requires open_gaps disclosure

- **GIVEN** a multi-repository `github_read` call where one configured repository returns an HTTP or rate-limit failure
  and another configured repository succeeds
- **WHEN** `github_read` executes and `emit_research_artifact` verifies the synthesized status report artifact
- **THEN** `github_read` SHALL return the healthy repository's `EvidenceRecord` entries alongside a structured
  `failures` entry for the failed repository without advancing the failed repository's cursor
- **AND** `emit_research_artifact` (`VerifyDerivation`) SHALL reject the artifact with `ToolErrorInvalidArgs` unless
  every failed repository in the cited `github_read` result is explicitly named in `artifact.open_gaps`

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

### Requirement: Multi-project status report decomposition and evidence-backed synthesis

When an operator requests a status report or portfolio/project status synthesis across configured projects, `researcher-research-plan` SHALL decompose the inquiry into `1..4` project- or repository-scoped subtopics honoring the operator-authored portfolio mapping (`SEMTEAMS_PORTFOLIO_PATH`) without inferring unconfigured project membership. Each `researcher-research-gather` loop SHALL read configured GitHub repositories via `github_read`, and `researcher-research-synthesize` SHALL emit a `research.Artifact` whose factual `actors` and `integration_points` claims carry mechanically verified `channel: "github"` `EvidenceRecord` citations, while keeping attention recommendations (`tasks`) and incomplete-evidence disclosures (`open_gaps`) visibly separate.

#### Scenario: Multi-project status report journey passes mechanical derivation across configured projects

- **GIVEN** a portfolio configuration with at least two projects (`semteams` and `semengine` under program `c360`) and deterministic GitHub activity records served for each repository
- **WHEN** the `status-report.yaml` journey executes `researcher-research-plan` (`N=2` project subtopics) → `researcher-research-gather` (`×2` calling `github_read`) → `researcher-research-synthesize` (`emit_research_artifact`) → `reviewer-research` → `coordinator`
- **THEN** `emit_research_artifact` SHALL mechanically verify every `actors` and `integration_points` citation against the gather loops' `github_read` tool outputs (`channel: "github"`, `source_class: "primary"`, matching `locator`/`origin_id`, and verbatim `quote` from `raw_body`)
- **AND** the resulting artifact SHALL identify completed, active, waiting/at-risk work and labeled attention recommendations (`tasks`) across both configured projects without mutating any GitHub repository state

