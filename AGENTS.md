# AGENTS.md

Guidance for coding agents. Codex and Antigravity (Gemini) load this file; `CLAUDE.md` imports it, so there is one copy
(under 24,000 bytes). Role contracts, model/effort routing, and shared skills live in
[`.agents/README.md`](.agents/README.md), the full work protocol in [`.agents/protocol.md`](.agents/protocol.md), and
the enforcement matrix in [`.agents/rules-index.md`](.agents/rules-index.md).

## What this is for

SemTeams is an **always-on program manager for a configurable portfolio** ([`docs/product/program-manager.md`](docs/product/program-manager.md)).
The runtime composes graph, rule and I/O components from [SemEngine](https://github.com/c360studio/semengine)
`v0.1.0-alpha.16` (`fc5b464e9a921702b0ab50a9589830023b2132f5`) and its agent runtime absorbed from frozen SemStreams
`8b99efe9` (MIT, `internal/agentic/`). SemTeams owns product wiring (`cmd/semteams/`), category packs
(`configs/`), shared personas, product tools, Svelte 5 / SvelteKit 2 UI (`ui/`), and documentation.

[ADR-061](docs/adr/061-agent-runtime-ownership-and-observable-work.md) records the approved ownership boundary:
SemEngine owns the shared substrate (graph, transport, mutation, rule engine, lifecycle/projection, generic durability
including [SemEngine #24](https://github.com/C360Studio/semengine/issues/24)); SemTeams owns the agent runtime (loop,
dispatch, model/tool orchestration, context, approval/governance, trajectories, agent rule extensions) and absorbs
SemDev as a separately qualified development pack. Dev-pack activation is a future change that preserves existing
recovery.

Deterministic structural portfolio visibility lives on `/work` (`#309`), while the read-only, evidence-backed **Program
Pulse** (`#267`, `#268`) runs as an operator profile (`/pulse` and opt-in cron `10-scheduled-program-pulse.json`) of
the `research` pack using replay-safe incremental `github_read` cursors (`#273`) under the `1..4` containment
budget (`#272`). Custom work-classification buckets remain deferred to `horizon:post-mvp`.

## Architecture, Config Layering, and Product-Shell Wiring

The product shell runs **one** flow config — `configs/flow-bootstrap.json` (`gemini-flash` default; `e2e-flow-bootstrap.json`
is its `mock-llm` clone) — wiring substrate singletons (`graph-ingest`, `graph-query`,
`rule-processor`, `agentic-loop`, `agentic-dispatch`, `agentic-tools`, `agentic-model`). Task classes are added as
**category-keyed rule packs** (`configs/rules/<category>/`) + persona bundles (`configs/personas/fragments/`) +
coordinator `decide(action=<category>)` ([ADR-042](docs/adr/042-coordinator-instantiated-flows-via-templates.md)).

- **Live categories ([ADR-058](docs/adr/058-beta159-realignment-and-demo-lane-focus.md)):** `research` (`/pulse` and
  `/research`: `researcher-research-plan → researcher-research-gather ×1..4 → researcher-research-synthesize →
  reviewer-research → coordinator`) and `autoresearch` (`/optimize`).
- **Parked packs (ADR-058):** `create-change`, `proof-readiness`, `dev-from-task`, `dev-via-test` are on disk but
  UNWIRED (`parked_packs` build tag; `TestPredicateContract` fence). Coordinator taxonomy is
  `research | autoresearch | respond_direct | ask_user`.
- **Ops Agent Phase 1 ([ADR-027](docs/adr/027-ops-agent-self-sufficient-operations.md), wired):**
  `configs/rules/ops/01-run-terminal-observe.json` fires once per run on `agent.run.phase in [completed, failed,
  cancelled]` (`role: ops-chain-observer`), terminates via `decide(action="observed")`, and emits `emit_diagnosis`
  (`{org}.{platform}.diagnosis.ops.finding.{uuid}`).
- **Product-Shell Wiring ([ADR-029](docs/adr/029-product-shell-wiring.md)):** `cmd/semteams/main.go` orders
  `runtimecatalog.RegisterComponents` (Pattern C) → `persona.NewManager` +
  `LoadFromDirectory` (Pattern B) → `rule.NewConfigManager` + `config.WithKeyFamily` (Pattern B, before config startup)
  → `rules.Start` after `ConfigureRulePackMutations`, before `StartAll` (stored rules apply first; `rules.Stop` first
  at shutdown, `StopAll` still attempted) → `agentic.LoopExecutionContract()` / `LessonContract()` (Pattern C) →
  `payloadregistry.New` + `runtimecatalog.RegisterPayloads` (Pattern A) → `agentictools.NewExecutorRegistry` +
  `executors.RegisterBuiltins` (Pattern A+B) → `chainpause.Subscriber` and `approvalpause.Subscriber` (reading
  effective platform ID after config starts; `StopAll` uses a fresh bounded shutdown context).
- **IDs & Toggles:** Canonical IDs are `org.platform.system.domain.type.instance` (loops: `agentic-loop.agent.execution`;
  runs: `chain.agent.execution`); loop tokens are canonical UUIDs; typed `agentic.user_response.v1` uses
  `user.response.*`. Instance names `teams-dispatch` and `teams-loop` point `"name"` at `agentic-dispatch` and
  `agentic-loop`. Personalization toggles default `false`; `restricted_decide_actions` is `[]` (interactive) or
  `["ask_user"]` (autonomous with `-persona-overlay configs/personas/fragments-autonomous`).

## Commands

```bash
task doctor               # Tool versions and Docker reachability vs. pins
task ateam:doctor         # ATeam setup, hook, MCP, skill, review-policy parity
task build                # Build bin/semteams
task fmt                  # Format Go sources (worktree-safe)
task fmt:check            # Check Go formatting (no writes)
task tidy:check           # Fail if go.mod or go.sum is not tidy
task cleanup-roots:check  # Unbounded Background/TODO test cleanup
task lint                 # Go vet, fmt:check, tidy:check, revive, cleanup-roots, lint-test-ports
task test                 # Go tests (fast)
task test:unit            # Go unit/contract tests with -race at -cpu 1
task test:race            # Go unit/contract tests with -race
task test:repeat          # Unit tests 5x shuffled at -cpu 1, no -race
task test:integration     # Integration tests (testcontainers; -p 1 on macOS)
task schema:generate      # Regenerate schemas/ + specs/openapi.v3.yaml
task spec:check           # openspec validate --strict + ateam spec-check (alias: openspec:validate)
task spec:queue           # In-flight changes and Hold: lines (alias: openspec:queue)
task test:spec            # New/changed tests cite a spec (ateam test-spec)
task publish:verify-test  # Fixture test for the publish gate
task merge:check -- <pr>  # ateam review gate (ruleset, review record, class:flake)
task mutate:check -- ...  # Go -overlay mutation check (ateam mutate)
task ui:lint              # ESLint
task ui:check             # svelte-check (TypeScript)
task ui:test              # Vitest unit/component tests
task ui:build             # Production UI build
task ui:test:e2e          # Playwright E2E (manages Docker stack)
task check                # Go lint + test
task check:all            # Go + UI lint + type-check + test + build
task validate             # Read-only local CI parity gate (alias: task verify)
```

Before pushing:

```bash
task validate
```

Gate selection per diff and evidence rules: [`.agents/skills/preflight/SKILL.md`](.agents/skills/preflight/SKILL.md).

## Rules and what enforces them

Short names in "Where": `arch`, `go-dev`, `go-rev`, `svelte-dev`, `svelte-rev`, `writer` → `.agents/contracts/<role>.md`;
`protocol` → `.agents/protocol.md`. In "Gate": `review` means review only; `verify` means enforced by `task validate`
(`verify+review` when structural checks cover the core rule and edge cases remain review only).

### 1. Go, composition root, and runtime ownership

| Gate | Rule | Where |
| --- | --- | --- |
| `verify+review` | `cmd/semteams/` independently wires Pattern-A/B/C primitives per ADR-029; no SemStreams import | `go-dev`, `go-rev`; `TestNoSemStreamsImports` |
| `verify+review` | Rule key family registers before config startup; `rules.Start` runs after `ConfigureRulePackMutations`, before `StartAll`; `rules.Stop` runs first and `StopAll` is still attempted, each on a fresh bounded context | `go-dev`, `go-rev`; ADR-029; `cmd/semteams/main.go` |
| `review` | Canonical IDs are 6 parts (`org.platform.system.domain.type.instance`); never reconstruct the platform segment from configured base alone — read effective platform ID after config starts | `go-dev`, `go-rev`; ADR-029 |
| `verify+review` | `internal/runtimecatalog` explicitly registers the component and payload surface; importing a package registers nothing, and `task schema:generate` keeps `schemas/` and `specs/openapi.v3.yaml` drift-free | `go-dev`, `go-rev`; `task validate` |
| `review` | Before adding a tool in `cmd/semteams/tools/`, rule action shape, local payload type, KV bucket, or stream, complete a framework-alignment review (`cmd/semteams/tools/README.md`) and classify as substrate (SemEngine), agent runtime (SemTeams), or pack | `arch`, `go-dev`, `go-rev`; ADR-061 |
| `review` | Never build a competing generic execution journal, effect ledger, or workflow engine while SemEngine #24 durability contracts are pending | `arch`, `go-dev`, `go-rev`; ADR-061 |
| `review` | Production structs never retain `context.Context`; failure paths fail closed and any skip, drop, or degrade is declared and tested | `go-dev`, `go-rev` |
| `verify` | Pinned `revive` (`revive.toml`), worktree-safe `gofmt`, `go mod tidy -diff`, and `go vet` pass with zero errors | `task lint` (`task validate`) |

### 2. Packs, rules, predicates, and personas

| Gate | Rule | Where |
| --- | --- | --- |
| `verify+review` | All predicates in live configs and rules follow the 3-segment lower-kebab canonical contract (`domain.category.property`); fail closed with no alias mode | `go-dev`, `go-rev`; `TestPredicateContract` |
| `verify+review` | Parked dev-side packs (`create-change`, `proof-readiness`, `dev-from-task`, `dev-via-test`) remain unwired in `configs/flow-bootstrap.json` and `configs/e2e-flow-bootstrap.json` until qualified under ADR-061 | `arch`, `go-dev`, `go-rev`; ADR-058; `TestPredicateContract` |
| `verify+review` | New prompt classes are added as category rule packs (`configs/rules/<category>/`) + persona bundles (`configs/personas/fragments/<role>-<category>-<phase?>/`) + coordinator `decide(action=<category>)`, not new runtime components; shared coordinator personas stay domain-neutral | `arch`, `go-dev`, `go-rev`; ADR-042 |
| `verify+review` | Every `publish_agent` rule action sets an explicit `loop_max_iterations` ceiling and respects the `research` `1..4` fan-out / loop containment budget (#272) | `go-dev`, `go-rev`; ADR-060; `TestResearchSpawnLoopBudgets` |
| `verify+review` | Rule cadence is set by trigger scope, never expression-rule `fire_every_n_events` (semstreams#1007) or `cooldown` | `go-dev`, `go-rev`; ADR-027 |
| `verify+review` | `configs/e2e-flow-bootstrap.json` stays a structural clone of `configs/flow-bootstrap.json` with `mock-llm` and disabled compaction | `go-dev`, `go-rev`; `TestConfigDispatch` |

### 3. Svelte UI and observable work

| Gate | Rule | Where |
| --- | --- | --- |
| `verify+review` | Browser reads of portfolio and work state go through scoped SvelteKit server routes (`/api/work/*`), never direct browser NATS connections or admin credentials | `svelte-dev`, `svelte-rev`; `observable-work` spec |
| `verify+review` | Graph-derived overlays carry explicit `known | none | unknown` states; never collapse a failed, partial, or unsupported lookup into `none` or simulate unshipped pulse/attention state | `svelte-dev`, `svelte-rev`; ADR-061 §3; `observable-work` spec |
| `verify+review` | Svelte 5 runes (`$state`, `$derived`, `$effect`, `$props`) avoid subscription/SSE reconnect loops and preserve keyboard focus order, `aria-busy`/`aria-disabled`, and WCAG 2.5.3 compliance | `svelte-dev`, `svelte-rev`; `task ui:check`, `task ui:test` |
| `verify` | Frontend `npm run lint`, `npm run check`, `npm run test:unit`, `npm run generate-types:check`, and `npm run build` pass without overwriting tracked generated types | `task validate`; `TestValidateTaskMirrorsRepositoryCI`, `TestValidateTaskAndDocsContract` |

### 4. Testing, E2E, and verification

| Gate | Rule | Where |
| --- | --- | --- |
| `verify+review` | `task validate` (and `task verify`) runs the read-only local parity gate (Go, UI, Governance) without mutating tracked, staged, unstaged, or untracked worktree files | `go-dev`, `svelte-dev`, `go-rev`, `svelte-rev`; `TestValidateScriptCommandCompositionAndWorktreePreservation` |
| `verify+review` | Non-trivial logic ships with a test using an independent oracle, proven able to fail via non-destructive mutation check (`task mutate:check` for Go; `cp` + SHA-256 for Vitest and anything `-overlay` cannot reach), reporting `detection`, `survivor`, `invalid`, or `inconclusive`; structural guards carry paired sensitivity tests | `protocol`; `preflight` skill; `TestAgentSetupParitySensitivity` |
| `verify+review` | New or changed tests cite a spec Requirement (`// spec: openspec/specs/<cap>/spec.md#Requirement: <name>`); untouched tests are exempt | `protocol`; `task test:spec` |
| `verify` | Tests bind ephemeral TCP ports (`net.Listen("tcp", "127.0.0.1:0")`) and bound `.Stop`/`.Close`/`.Terminate` cleanup with `context.WithTimeout`, never `context.Background()`/`context.TODO()` | `task lint`; `scripts/lint-test-ports.sh`, `scripts/cleanup-roots-check.sh`; `TestCleanupRootsCheckSensitivity` |
| `review` | Integration tests run sequentially (`-p 1`) under `task test:integration`; serialize heavy Docker/testcontainers runs across concurrent sessions on a shared host | `go-dev`, `go-rev`; `preflight` skill |
| `review` | Playwright E2E journeys (`task ui:test:e2e`) run in background and are monitored every 20–30s via test output, backend Docker logs, and `/message-logger/entries`, aborting early on loops with quoted log evidence | `svelte-dev`, `svelte-rev` |
| `review` | Never run a git command that can discard working-tree state (`checkout --`, `restore`, `stash`, `clean`, `reset --hard`); temporary in-tree fault checks use `cp` backup + verified `shasum -a 256` restore | `go-dev`, `svelte-dev`, `go-rev`, `svelte-rev`, `writer` |
| `review` | Added or edited statements on how frozen SemStreams, SemEngine, NATS, or SvelteKit behaves cite `file:line` at the pinned commit or a named test/probe, or state it is not promised | `arch`, `go-dev`, `svelte-dev`, `go-rev`, `svelte-rev`, `writer` |

### 5. Workflow, review, and merge gates

| Gate | Rule | Where |
| --- | --- | --- |
| `spec:check+review` | OpenSpec changes and specs are well formed (`task openspec:validate` / `task spec:check`) and truthful against code | `writer`, `go-rev`, `svelte-rev`; `task validate` |
| `spec:check+review` | Every OpenSpec task can be ticked in or before the archive commit; holds are written as `Hold:` inside the unticked task they stop (`ateam state spec-check`, `TestSpecCheckWiring`) | `protocol`; `writer`, `go-rev`, `svelte-rev`; `task validate` |
| `verify+review` | Steps end when `task validate` passes locally on a clean tree; reviewer `APPROVE` cites commit SHA + local verification run, never CI (#171) | `go-dev`, `svelte-dev`, `go-rev`, `svelte-rev`; `protocol` |
| `CI required` | A merge needs `Required` (`Repository CI`) and `Merge check` (`merge-check.yml`) green on a head up to date with `main`; draft PRs skip both (`task merge:check -- <pr>`) | `protocol`; `repository-governance` spec; `merge-check.yml` (`ateam review gate` from the base commit) |
| `verify+review` | No merge while a known flake (`class:flake` issue) is open in a required job unless the PR closes every open one with before/after reproduction evidence (`task merge:check -- <pr>`) | `protocol`; `scripts/merge-check.sh` (`ateam review gate`) |
| `verify+review` | Code/UI PRs require review by the appropriate SemTeams reviewer lane (`go-reviewer`, `svelte-reviewer`, or both) and cross-agent review (`implemented-by:` and `reviewed-by:` with `(<model>, <effort>)` + commit-bound review record; `task merge:check -- <pr>`); docs-only PRs (no agent instruction file, #606) take any agent's reviewer | `protocol`; `go-rev`, `svelte-rev`; `scripts/merge-check.sh` (`ateam review gate`) |
| `review` | An issue is filed and stays open only if it says who routinely hits it, the cost and why now (test, study and security cases: protocol *File*); an unfixed defect that passes is filed (`status:blocked` while its code is only on a PR branch), the rest get one line in the review record or PR | `protocol`; `go-rev`, `svelte-rev` |
| `review` | A finding needing an unchosen condition (library timing/ordering, OS state, mid-op fault, test-only call sequence) is `BLOCKING`/`HIGH` only with a named routine real-world trigger; else `MEDIUM` at most (#185) | `go-rev`, `svelte-rev`, `go-dev`, `svelte-dev`; `protocol` |
| `verify+review` | A new repo-wide or agent-conduct rule names what enforces it and adds its row to both `AGENTS.md` and `.agents/rules-index.md` | `go-rev`, `svelte-rev`; `task ateam:doctor` |
| `review` | Before claiming work, mutating state, or spawning role subagents on an underspecified prompt, run the **Clarify** gate below | `protocol`; `.agents/README.md` |
| `review` | Non-trivial work's OpenSpec `proposal.md` stays one page (≤ 60 lines; `spec:check` warns past it) with a `## Decisions you are making by approving` section (a recommended option per question) and `Approved-by:`, empty until the owner fills `<name> (<YYYY-MM-DD>)`; the change's first task holds `Hold: OPEN-Q proposal awaits owner approval` until the owner removes it in the same edit, and an agent whose Stop boundary is proposal approval stops there; its handoff and any judge wait until `spec:check` prints no warning naming the change | `protocol` § Clarify |
| `review` | A non-trivial change declares the `quick` or `design` track at Clarify; `design` is required when it adds a spec Requirement, touches more than one capability under `openspec/specs/`, adds exported surface reachable from an adopting repository, or touches a boot path, durability/ack behavior, or a gate file, and then carries a `design.md` (≤ 120 lines) drafted by the read-only `design` skill and approved with the proposal under the one `OPEN-Q` hold | `protocol` § Clarify; `arch`; `design` skill |
| `review` | Role-agent briefs carry the owner's intent and the artifact itself, not a paraphrase; resume for continuity, start fresh for mechanics; designs cap at 3 review rounds before escalating to the owner | `.agents/README.md`; `arch` |
| `verify+review` | `architect`, `go-reviewer`, `svelte-reviewer` and the Claude and Gemini developers run on the frontier model tier (`opus` / `gpt-6.3-astra` / Gemini `inherit` or `pro`); Codex developers run `gpt-6.2-sol` (workhorse); `technical-writer` runs on `sonnet` / `gpt-6.2-sol` / Gemini `inherit` (or `flash` when requested); effort defaults match `.agents/README.md` | `.agents/README.md`; `.agents/review-policy.json`; `TestAgentSetupParity` |
| `verify+review` | `CLAUDE.md` only imports `@AGENTS.md`, `AGENTS.md` stays strictly `< 24,000` bytes and matches `.agents/rules-index.md` in numbered domains and row counts, and all role/skill/hook/MCP adapters pass parity checks | `.agents/README.md`; `task ateam:doctor`; `TestAgentSetupParity`, `TestAgentSetupParitySensitivity` |
| `review` | Pushed claim branches live in dedicated worktrees (`../semteams-wt/<branch>` or `.worktrees/<branch>`) and update by merging `origin/main`, never by rebase or force-push | `protocol` |
| `review` | After the squash merge, the claiming agent removes its worktree and deletes the remote branch; never one it does not own, dirty, or unpushed | `protocol`; `ateam state pickup` (merged / `no PR` worktree labels) |
| `review` | Evidence cited in a PR or task can be opened on another machine; git-ignored paths are named as local only, and task choices not in the design go in `openspec/changes/<id>/notes/<task>.md` | `handoff`, `preflight` skills; `protocol` |
| `review` | Docs are written for a working developer: shipped vs. target behavior kept distinct (`docs/demo-mvp-claims.md`), coined terms defined at first use, no marketing register | `writer`, `go-rev`, `svelte-rev` |
| `spec:check+review` | Under `hold_my_beer` a `frontier`/`high` judge of another agent, passing `ateam review compare`, may rule proposal approval (`Judged-by:`), design and developer questions, a third `REQUEST CHANGES`, milestone scope/order and clearable `status:` labels (Ponytail ladder: `ponytail` skill); gate-file proposals, `gate-change-approved`, `class:flake`, `CONFIRM-CLOSE`, tags and releases stay the owner's; `Yes, with these edits` approves only once that judge checks the applied diff | `protocol` § 4; `judge`, `coordinator`; `task spec:check` |
| `review` | `/coordinate` holds a launch or review round whose usage limit is spent (`ateam usage --json`) and names it to the owner, who may start it anyway | `coordinate` skill |

## Shared work protocol (Claude, Codex, and Gemini)

State that all agents must see lives in the repository's tools, never in private memory or a separate status file.
Four gates never become a pointer to [`.agents/protocol.md`](.agents/protocol.md):

- **Clarify:** before claiming work, mutating state, or spawning role subagents, read any named issue, PR, or file so
  you never ask what the repository already answers, then verify four boundaries are clear: **Deliverable** (answer,
  issue, OpenSpec design, docs-only PR, or code/UI PR), **Scope/non-goals**, **Definition of Done/verification**, and
  **Stop boundary**. When a prompt leaves any of the four ambiguous, stop first, propose a concise 3–4 bullet
  recommended Definition of Done, and ask at most 1–3 targeted questions; once confirmed, run autonomously to that
  stop boundary without pausing on routine steps. Non-trivial work declares a `quick` or `design` track and by
  default stops at proposal approval (`Hold: OPEN-Q`).
- **Claim:** a draft PR opened before the work, in its own worktree on an agent-prefixed branch (`claude/<topic>`,
  `codex/<topic>`, `gemini/<topic>`; CLI uses `../semteams-wt/<branch>`, Enjoy desktop uses `move_to_worktree` under
  `.worktrees/<branch>`) with `Closes #n` (or `Addresses #n` for an epic). No draft PR, no claim (a coordinator's own
  worktree excepted). Primary checkout is discovery-only. Verify worktree path and branch before every edit, commit,
  push, or PR mutation.
- **Merge:** undraft with the change unarchived → appropriate SemTeams reviewer lane (`go-reviewer`, `svelte-reviewer`,
  or both) + cross-agent review on code/UI PRs (`Review request` and `reviewed-by:` + `Reviewed at <sha>` + `Verdict:`
  comments; `implemented-by:` and `reviewed-by:` with `(<model>, <effort>)` in the PR body) → after `Verdict: APPROVE`,
  archive/spec sync (`openspec archive <id>`) in one documents-only commit → `task validate`, `task merge:check -- <pr>`,
  `Required`, and `Merge check` green on a head up to date with `main` with no open unfixed `class:flake` → squash merge.
- **Close:** no issue closes without the owner's explicit `CONFIRM-CLOSE` or the squash merge of an approved PR that
  declared `Closes #n`. After the squash merge, the claiming agent removes its worktree and deletes the remote branch
  (never one it does not own, dirty, or unpushed).

## Roles and Related Repos

Role agents are the default path for nontrivial work ([`.agents/contracts/`](.agents/contracts/)): `architect`
(read-only inventories + contract/OpenSpec/ADR drafts), `go-developer` (backend/runtime/packs/contract tests),
`go-reviewer` (read-only backend/pack audit), `svelte-developer` (`ui/` Svelte 5 / SvelteKit 2 + tests),
`svelte-reviewer` (read-only UI/accessibility/contract audit), and `technical-writer` (durable docs +
conservative OpenSpec task truth). ATeam supplies the optional `coordinator` and `judge` contracts (no adapters).

Related repos (read-only from here, under `github.com/c360studio/`): semstreams (`8b99efe9`), semengine, semdev, semmem,
semsource, semdragons.
