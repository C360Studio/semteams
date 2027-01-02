# Getting Started with SemTeams

A practical guide for someone who just cloned the repo and wants to
run SemTeams, change a flow, and debug it when something goes
sideways. For substrate concepts (graph, components, NATS streams,
payload registry), follow the
[SemEngine docs](https://github.com/c360studio/semengine/tree/main/docs)
— this guide doesn't repeat them.

## Prereqs

```bash
go version          # 1.25+
docker info         # daemon running
task --version      # go install github.com/go-task/task/v3/cmd/task@latest
node --version      # 22+ for UI / Playwright journeys
caddy version       # required only for the live local UI path
```

## What's actually running when SemTeams is up

```
                ┌──────────────────────────────────────────┐
                │  ui (Caddy + Vite, port 3001)            │
                │  src: ui/                                │
                └─────────────────┬────────────────────────┘
                                  │ proxies /teams-*, /auth and /graphql
                                  ▼
┌──────────────────────────────────────────────────────────┐
│  bin/semteams (the product-shell binary, port 8080)      │
│  config: configs/<name>.json                             │
│   - agentic-dispatch   (intake → loop)                   │
│   - agentic-loop       (think/act state machine)         │
│   - agentic-model      (LLM client, OpenAI-compatible)   │
│   - agentic-tools      (tool executor, web/graph/bash/…) │
│   - rule processor     (coordinator/router/observe)      │
│   - graph-* components (entities, indexes, gateway)      │
│  metrics: 9090 · pprof: 8083 · graphql: 8084 (when on)   │
└─────────────────────────────────────────────────────────┘
                                  │
                                  ▼
                         ┌─────────────────┐
                         │  NATS JetStream │
                         │  port 4222      │
                         │  monitor 8222   │
                         └─────────────────┘
```

The `agentic-*` components are SemTeams's own agent runtime
(`internal/agentic/`); the rule processor and graph components come from
**SemEngine**. SemTeams also contributes the `main.go` that wires them,
plus product-shell tools, personas, and rules.

> **Which port?** There are two run modes and they expose different
> ports — match the curls below to how you booted:
>
> | Mode | How | Backend HTTP | UI |
> |---|---|---|---|
> | **Direct dev** | `task dev:research` (or `./bin/semteams …`) | **`localhost:8080`** | Vite `localhost:3001` |
> | **Dockerized e2e / smoke stack** | `task ui:test:e2e:agentic:*` | via Caddy proxy on **`localhost:3100`** | `localhost:3100` |
>
> The Debug curls in this guide use `:8080` (direct dev). On the
> dockerized stack, swap `:8080` → `:3100`. They work with sign-in off
> ([Sign-in](#sign-in)).

## Boot

### Fastest proof (no API keys)

```bash
task ui:test:e2e:agentic:demo-mvp
```

This launches the dockerized e2e stack, drives SemTeams through
public UI / HTTP surfaces, and asserts the current demo claims:
coordinator routing, the reviewed research arc, fail-closed readiness
before execution routing, and empirical autoresearch. It uses mock LLM
fixtures, so it is the best first run after cloning.

During dockerized e2e runs the UI/backend are available through
`localhost:3100`; the task tears the stack down when it finishes.
This path uses a containerized proxy, so it does not need host Caddy.

### Fastest live path (chat UI)

`task dev:research`, `task dev:start` and `task dev:nats:start` run a
standalone `semstreams-nats` broker on the NATS image SemEngine qualified
(`internal/natstest/nats-image`). An existing `semstreams-nats` container is
restarted unchanged, so one created before the SemEngine cutover keeps its
older image. Recreate it once with the dev tasks below. **Recreating discards
that broker's local JetStream, KV and Object Store data**: SemStreams-era
state SemEngine cannot read, and any SemEngine-written state the older
container already holds, which SemEngine can read
([ADR-065](adr/065-semengine-substrate-cutover.md) §3). Account for that
data first.

```bash
task dev:nats:clean && task dev:nats:start
docker inspect semstreams-nats --format '{{.Config.Image}}'   # shows nats:2.15.0-alpine@sha256:ac8f88a6…
task dev:nats:status
```

```bash
cp .env.example .env                     # add GEMINI_API_KEY for the default registry
task dev:research                        # NATS + backend + UI
# open http://localhost:3001
```

`task dev:research` boots the full production bootstrap, not just
the research pack. The task name is historical. `task dev:stop`
kills it. This path uses the local Caddy + Vite proxy, so it needs
host Caddy (`brew install caddy` on macOS). Use a second terminal
for everything below.

The chat box is the coordinator front door. You can ask how SemTeams works,
refine an idea before choosing a team, or send a ready task. Optional team
prefixes such as `/research` and `/optimize` are intent hints; the coordinator
still validates the prompt shape and keeps the normal sandbox and review gates.
The spec and build team commands are parked with their packs (ADR-058); the
coordinator answers those asks directly.

Research source evidence remains recoverable from graph and trajectory storage,
but the trajectory gateway (`GET /trajectory-gateway/trajectories/{loopId}`)
returns only bounded previews and `StorageReference` values to the UI. `ArtifactCard` content and artifact-context handoff are therefore parked
regressions under ADR-059. A new issue-owned OpenSpec change must define an
authorized evidence-fetch path before copy, attach, or context-chip behavior is
restored; issue [#261](https://github.com/C360Studio/semteams/issues/261) owns
that follow-up.

### A specific config

```bash
task dev:nats:start                                 # if NATS isn't already up
go build -o bin/semteams ./cmd/semteams
SEMTEAMS_SIGN_IN=off ./bin/semteams --config configs/flow-bootstrap.json   # see Sign-in below
```

The current runtime has **one** product-shell flow config:

| Config | What it runs | Needs |
|---|---|---|
| `flow-bootstrap.json` | The production substrate (graph-ingest, graph-query, rule-processor, agentic-loop, agentic-dispatch, agentic-tools, agentic-model) plus the live category rule packs (`research/`, `autoresearch/`) + support packs (`coordinator/`, `agent-run/`, `ops/`), and the persona corpus that drives them. Uses real LLMs. | `GEMINI_API_KEY` for the default `gemini-flash` endpoint; `ANTHROPIC_API_KEY` optional for Anthropic endpoints; `BRAVE_SEARCH_API_KEY` for web_search |
| `e2e-flow-bootstrap.json` | Mock-LLM clone of the production bootstrap. Same packs + personas, points the model registry at the in-process mock LLM. Used by every Playwright journey under `ui/e2e/agentic/`. | nothing — mock-LLM |

Adding a task class is a new **category pack**, not a new config:
rule files under `configs/rules/<category>/`, persona bundles under
`configs/personas/fragments/<role>-<category>-<phase?>/`, plus a
coordinator-persona entry teaching the new `decide(action=<category>)`
token. Use the research and autoresearch packs as working templates.
(The dev-side packs are parked in place per ADR-058 — they are on-disk
references but are NOT wired into the bootstrap.)

### Sign-in

SemTeams does not start until `SEMTEAMS_SIGN_IN` says who may use it:

| Value | What happens |
|---|---|
| `off` | No sign-in. Everyone who can reach the page is one person, "Local operator", with full access, and the page says so. The `task dev:*` commands and the Docker stacks in `ui/` use this. |
| a file path | People sign in with an OpenID Connect provider, such as Google. Only people listed in the file get in. |

Use `off` only where nobody else can reach the ports.

#### The sign-in file

Keep it outside the repository. It is read at startup only, so a change needs a restart, which also signs everyone out.

```json
{
  "public_url": "https://semteams.example.net",
  "issuer": "https://accounts.google.com",
  "client_id": "the client ID from the provider",
  "people": [
    {
      "id": "ada",
      "name": "Ada Example",
      "issuer": "https://accounts.google.com",
      "subject": "the account number from the refusal page",
      "all_programs": "admin"
    },
    {
      "id": "ben",
      "name": "Ben Example",
      "issuer": "https://accounts.google.com",
      "subject": "the account number from the refusal page",
      "programs": { "example-program": "read" }
    }
  ]
}
```

- `public_url` is the address people type, with no path. It must be HTTPS, except for `http://localhost`. SemTeams does not set up
  HTTPS: put a proxy or a private network that does in front of Caddy, and have it keep the original `Host` header.
- `id` is lower-case words joined by hyphens. It names the person in the graph and on their runs, so never change it or give it
  to somebody else. To move a person to another account, replace `subject`. To move to another provider, replace `issuer` in both
  places and every `subject`.
- `programs` uses the program IDs in the file that `SEMTEAMS_PORTFOLIO_PATH` names. An ID that is not there stops startup.

The client secret goes only in the environment of the SemTeams process, as `SEMTEAMS_OIDC_CLIENT_SECRET`.

```bash
export SEMTEAMS_SIGN_IN=/path/outside/the/repository/sign-in.json
# set SEMTEAMS_OIDC_CLIENT_SECRET the way you set other secrets on this machine
./bin/semteams --validate --config configs/flow-bootstrap.json   # also checks the sign-in file
```

#### Registering with Google

1. In the [Google Cloud console](https://console.cloud.google.com/auth/clients), create a client of type *Web application*.
2. Add the redirect address `<public_url>/auth/callback`. Google accepts HTTPS addresses with a public domain ending, and
   `http://localhost`. It refuses `.local` names and plain IP addresses
   ([Google's rules](https://support.google.com/cloud/answer/15549257)).
3. Under *Audience*, choose *External* for any Google account. The list in your file still decides who gets in. You need
   not add test users: an app that asks only for `openid` is exempt from that list, even while it is in *Testing*
   ([Google's rules](https://support.google.com/cloud/answer/15549945)).
4. SemTeams asks for the `openid` scope only. Add no other scope.

#### Finding an account number

Start with `"people": []` and sign in. The page refuses you and shows the two values, *issuer* and *subject*, to paste into the
file. Everyone you add later does the same and sends you their two values. An email address never decides who someone is.

#### Roles

Each role includes the one before it.

| Role on all programs | What it allows |
|---|---|
| `read` | See Work, runs, the graph and message logs. |
| `write` | Also chat, start and cancel their own runs, answer approvals, and link work items. |
| `admin` | Also everything else, such as `/admin/flows` and stored configuration. |

Message logs, which the trace of a run shows, hold the text of prompts, answers and tool results from every run. With sign-in off,
anyone who can open the page can read them.

A role in `programs` covers that program in Work and nothing more. Runs, chat and the graph do not know which program they belong
to, so they need a role on all programs. For a person without one:

- Work shows their programs only, and another program's repository answers as an unknown one.
- The runs of a work item show as *unknown*, with the reason.
- If the portfolio file has a mistake, they see only its code. The details go to the server log.
- `write` and `admin` on one program do nothing more than `read` yet.

Reading a program means reading everything in it, including text that SemTeams copied from a document that the person cannot open
at its source.

#### Sessions

A session lasts 24 hours, or until the person signs out or SemTeams restarts. After signing out, a page that is still open
elsewhere can receive live updates for at most two minutes more. Scripts cannot sign in: run them against a SemTeams with sign-in
off.

Runs started before SemTeams had sign-in belong to the old made-up name, so nobody can continue or cancel them from chat.

#### Ports to keep closed

Sign-in protects the page and port 8080. These have no sign-in, so nobody else may reach them:

| Port | What it gives |
|---|---|
| 4222, 8222 (NATS) | Anyone who can publish there can forge an approval or start a run. |
| 9090 (metrics) | Counts and model use. |
| 8083 (debug, only with `--debug`) | Memory contents, secrets included. |

Port 8080 is plain HTTP, so let only the proxy reach it. A proxy of your own in front of Caddy can log the address of a sign-in
reply, which holds a short-lived code: leave the query of `/auth/callback` out of its log, as the three Caddyfiles in `ui/` do.

### Work items in the graph

SemTeams can keep a copy of your programs, projects and GitHub issues in its graph, so that other things can be linked to them. It
never writes to GitHub. Two settings on the backend turn it on:

- `SEMTEAMS_PORTFOLIO_PATH`: your [portfolio document](../configs/portfolio/README.md).
- `SEMTEAMS_GITHUB_TOKEN`, or `GITHUB_TOKEN`: a token that can read the issues of every repository in the document. Without it, only
  programs and projects are copied.

The first copy starts when SemTeams has started, and the next one ten minutes after each has ended. It holds every issue, open or
closed, with its title, address, state, projects, and the parent and blockers set on GitHub. Pull requests, assignee, board status and
priority are not in it. Nothing is ever deleted from the copy: an issue that is gone from GitHub stays as it was last seen.

**Is it up to date?**

```bash
curl -s localhost:8080/work-graph/observation | jq
```

Each repository is `pending`, `complete`, `partial` or `failed`, with a reason. Only after `complete` does a missing issue mean that
there is none.

**Find an item.** Its ID comes from an internal ID that GitHub gives the issue, so look it up by its key, `owner/repo#number` in lower case:

```bash
curl -sG localhost:8080/graph/triples -d predicate=work.source.key --data-urlencode 'object=acme/control#7' | jq -r '.[].subject'
```

An issue that is no longer copied keeps its last key, so after a rename two items can have one key. Their `work.source.url` and
`dc.terms.title` tell them apart.

**Link two items.** `from` and `to` are IDs found as above. `relation` is `blocked-by` or `parent`, both to another item, or `part-of`,
to a project, whose key is `project:<id>`. The link keeps your name and the time.

```bash
curl -s localhost:8080/work-graph/links -d '{"from":"<item>","relation":"blocked-by","to":"<item>"}' | jq
curl -s -X DELETE localhost:8080/work-graph/links -d '{"from":"<item>","relation":"blocked-by","to":"<item>"}'
```

Both can be sent again without harm. You can remove only your own links, and a link from GitHub only on GitHub. With sign-in on, `curl`
cannot sign in: sign in to the page with the `write` role on all programs, and send the same requests from the browser's console with
`fetch`. A lost graph loses people's links, because there is no backup yet; the copy itself comes back with the same IDs.

**Reading parents and blockers:**

- A target whose ID no item has is an issue outside your portfolio, or one that is not copied yet. It still blocks.
- GitHub may leave out a parent or blocker that the token cannot read, without saying so. SemTeams then takes it for removed. Give the
  token read access to every repository that your issues point at.
- GitHub and a person can both state one link, so count different targets, not statements.

### Running a pack that needs a sandbox

The **research** pack runs anywhere — `task dev:research` is enough.
But **autoresearch** and other sandbox-bound
bridges run their `bash` inside a per-tenant devcontainer (see
[architecture.md](architecture.md) §"How a sandbox gets created"),
which needs the sandbox sidecar + `@devcontainers/cli` +
`SEMTEAMS_SANDBOX_RUNNER=api`. The dockerized smoke tasks wire all
of that up for you — the simplest way to run one end-to-end locally
is a real-LLM smoke with your own prompt:

```bash
# autoresearch, real LLM, full sandbox lifecycle:
PROMPT="Add a Go HTTP service that … with unit tests." \
  DEBUG=1 KEEP_STACK_UP=1 RUN_ID=my-run \
  task ui:test:e2e:agentic:smoke13:run
# evidence (loops + trajectories) lands in /tmp/my-run/;
# DEBUG=1/KEEP_STACK_UP=1 leave the stack up so you can poke at it.
```

With the default `SEMTEAMS_SANDBOX_RUNNER=mock` (e.g. Playwright
journeys), `request_sandbox` returns a fabricated attestation and no
real container is created — fine for mock-LLM wiring tests, not for
actually building code.

The legacy concrete configs (`agentic.json`, `agentic-claude.json`,
`dev-research.json`, `onboarding.json`, `osh-demo.json`, plus all
the `e2e-*` siblings) retired with the current substrate-plus-overlays
runtime alongside the `chain.mode` / `phasevalidator` / `chainstall`
machinery they depended on. They live in git history if you need
archeology.

`./bin/semteams --validate --config configs/<name>.json` validates a
config without starting it.

### Verify it's healthy

```bash
curl -s http://localhost:8080/readyz | jq            # ready?
curl -s http://localhost:8080/health | jq            # component states
curl -s http://localhost:8080/api/components | jq    # what loaded?
```

If `/readyz` doesn't return 200 within ~10 seconds of boot, jump to
[Debug](#debug).

## Tune

### Picking a model

`configs/<name>.json` has a `model_registry` block declaring named
endpoints (`claude-haiku`, `claude-sonnet`, `gemini-flash`, …) and a
`defaults.model`. Every per-component model knob references one of
those endpoint names. **The defaults block must point at an
endpoint name, not a "capability" string** — the binary won't boot
otherwise (regression we hit on `osh-demo.json`).

API keys come from `.env` (loaded by Taskfile dotenv directive and
Docker Compose). Add new ones to `.env`, reference them via
`api_key_env: "MY_KEY"` in the endpoint definition.

### What a run cost

When a loop completes or fails, its entity gets `agent.loop.cost-usd`: what its
model calls cost in US dollars at the list prices in the configuration. Each
call is priced at the endpoint that answered it, which can be a fallback:

- input tokens at `input_price_per_1m_tokens` of the endpoint
- the input tokens that the provider read from its cache, at the cached price
- output tokens at `output_price_per_1m_tokens`; for Gemini these include the
  thinking tokens, which Google bills as output

`agent.loop.tokens-cached-in` is the cached part of `agent.loop.tokens-in`, so
do not add the two. It is 0 when the provider reported 0, and missing when the
provider reported no count.

To add an endpoint that caches, put its price in the `teams-loop` component,
under the endpoint's name:

```json
"cached_input_price_per_1m_tokens": { "gemini-flash": 0.075 }
```

Without that entry its cached input is charged at the full input price, so the
cost reads too high. The backend does not start when the name is not an
endpoint, or when the price is negative or above the input price. An existing
store keeps its old configuration; see
[KV cache trap](#kv-cache-trap-read-this-once).

Agents do not see cost. `query_entity`, `query_entities` and `query_neighbors`
leave out `agent.loop.cost-usd` and the two model prices, and keep the token
counts. Only these tools are filtered.

What the number does not include:

- A loop with a call at an endpoint without both prices has no cost.
- A cancelled loop has no tokens and no cost.
- After a backend restart, a loop counts only its later calls.
- The calls that summarize a long context are not counted.
- A response without `usage` counts as 0.
- From 2027-01-12 Google charges cache writes on Gemini 4 at 1.25 times the
  input price. They are still charged here at the input price.
- Costs recorded before this change stay as they were.

The cost follows the provider's token counts. It has not been compared with a
provider's bill.

### Editing a persona, rule, or tool

| Want to change… | Edit | Reload |
|---|---|---|
| What a role says it knows / how it should behave | `configs/personas/fragments/<role>/*.md` | Restart `bin/semteams` (fragments load at boot from disk) |
| What triggers an agent dispatch | `configs/rules/<flow>/*.json` | Restart, or use rule CRUD tools at runtime |
| A product-shell tool | `cmd/semteams/tools/<tool>/` | Rebuild + restart |
| Per-component config (`enable_intent_classification`, model, timeouts, …) | The component block in `configs/<name>.json` | Restart, with `down -v` if the change is a runtime KV-watched config (see KV cache trap below) |

Persona fragments are layered by digit-prefix (`05-…md`,
`10-…md`, `20-…md`) and stack on top of upstream's
`<role>/00-identity.md`. Add new ones with the next number.

### KV cache trap (read this once)

NATS KV holds the live config. On `docker compose restart` of the
backend, components read the *cached* KV value — not the file you
just edited on disk. If your config edit doesn't take effect:

```bash
docker compose -f ui/docker-compose.agentic-e2e.yml down -v
docker compose -f ui/docker-compose.agentic-e2e.yml up -d
```

`-v` drops the volume, forcing the binary to re-seed KV from disk.
This bites every time on e2e config iteration. (Memory:
`feedback_nats_config_caching`.)

### Adding a new product-shell tool / rule / payload / KV bucket

**Stop and read [`../cmd/semteams/tools/README.md`](../cmd/semteams/tools/README.md)
first.** There is a mandatory framework-alignment review before
landing any of those — survey upstream for an existing or
roadmapped equivalent, and document the alternatives ruled out in
the design note for the change. The semspec accretion lesson is
exactly this trap. (Memory:
`feedback_framework_alignment_review`.)

## Debug

### Tail the logs

```bash
# Foreground: just watch the binary's stdout (already tailing if you ran it directly)
# Backgrounded via task dev:research:
docker compose -f ui/docker-compose.agentic-e2e.yml logs -f backend
# or just the recent ones:
docker compose -f ui/docker-compose.agentic-e2e.yml logs --since=30s backend
```

Set `--log-level=debug` (or `SEMTEAMS_LOG_LEVEL=debug`) for the
loud version. The `SEMTEAMS_*` variables and `/etc/semteams` are
SemTeams's own product-shell names (`cmd/semteams/flags.go`); they replaced
`SEMSTREAMS_*` and `/etc/semstreams` in v0.4.0 (#474, [release notes](release.md#recovery)),
and boot refuses to start while a retired key is set. SemEngine's own overrides use `SEMENGINE_`. `--log-format=text` is easier to read at the
terminal; default is `json` for pipelines.

### Inspect message flow (the message-logger gateway)

Available at `http://localhost:8080/message-logger/...` whenever
the message-logger gateway is enabled (it is in every shipped
config):

```bash
# Recent messages flowing through every subject
curl -s "http://localhost:8080/message-logger/entries?limit=20" | jq

# Stats per subject + JetStream stream depths
curl -s "http://localhost:8080/message-logger/stats" | jq

# Trace one message end-to-end through the pipeline
TRACE_ID=$(curl -s "http://localhost:8080/message-logger/entries?limit=1" | jq -r '.[0].trace_id')
curl -s "http://localhost:8080/message-logger/trace/$TRACE_ID" | jq

# KV bucket contents (no need to attach nats CLI)
curl -s "http://localhost:8080/message-logger/kv/AGENT_LOOPS?limit=20" | jq
curl -s "http://localhost:8080/message-logger/kv/PERSONAS?limit=20" | jq
```

The `task dev:messages` / `task dev:trace` / `task dev:stats` /
`task dev:kv` shortcuts wrap these with sensible defaults.

### Inspect a wedged loop

```bash
# Find recent loops
curl -s "http://localhost:8080/message-logger/kv/AGENT_LOOPS?limit=10" \
  | jq '.entries[] | {key, revision}'

# Pull one
curl -s "http://localhost:8080/message-logger/kv/AGENT_LOOPS/<loop_id>" | jq

# Or via the loop trajectory endpoint (better for UI parity)
curl -s "http://localhost:8080/trajectory-gateway/trajectories/<loop_id>" | jq
```

What to look at:

- `state` — `awaiting_model`, `awaiting_tools`, `awaiting_approval`,
  `complete`, …
- `pending_tools` — non-empty here means a tool dispatched and the
  result hasn't come back. Restart `agentic-tools` or check its
  log for an executor panic.
- `iteration` vs `max_iterations` — runaway loop? Check
  `MaxIterations` in the loop config.
- `metadata.role` — for dispatch-spawned loops, omitted; assume
  the flow's default role. (Memory:
  `feedback_loopinfo_role_omitempty`.)

### Historical dev-via-test debugging (parked)

The former Lisa → CBG → Ralph → CBG debugging recipe is not current
onboarding. ADR-058 parks `dev-via-test`, and ADR-059 leaves its rules
in the pre-beta.160 mutation dialect. Its old predicate queries and
Docker workflow remain in Git history for migration archaeology; do
not use them against the live bootstrap. Reintroducing the pack
requires a claimed issue, canonical-predicate and graph-mutation
re-authoring, bootstrap/taxonomy wiring, and a fresh debugging guide.

### Active monitoring during a journey

E2E journeys are long-running. Don't block the foreground waiting
for them. Run with `run_in_background: true`, and every 20–30s pull
three things:

```bash
# 1. test stdout (Playwright, mock-llm, ...)
# 2. backend logs since last check
docker compose -f ui/docker-compose.agentic-e2e.yml logs --since=30s backend
# 3. message-logger
curl -s "http://localhost:3100/message-logger/entries?limit=10" | jq '.[].subject'
```

Anything `in_progress` with no forward progress for >2× expected
step time is wedged — abort, don't wait for the natural timeout.
(Memory: `feedback_e2e_active_monitoring`.)

### Common boot failures

| Symptom | Likely cause | Fix |
|---|---|---|
| `SEMTEAMS_SIGN_IN is not set` | SemTeams needs to know who may use it | Set it to `off` or to a sign-in file ([Sign-in](#sign-in)) |
| `connect to NATS: ...` | NATS not running or wrong URL | `task dev:nats:start`, or set `SEMTEAMS_NATS_URLS` |
| `defaults.model "<x>" does not match any endpoint` | Config drift — `defaults.model` must reference an endpoint name | Match against `model_registry.endpoints` keys |
| `"loading persona fragments" path=<empty>` | `--persona-fragments` flag unset and default path missing | Pass `--persona-fragments=configs/personas/fragments` or set `SEMTEAMS_PERSONA_FRAGMENTS_PATH` |
| `agentic-tools registered but executor missing` | Pattern-A/B tool wiring drifted | Check `cmd/semteams/main.go` and `docs/architecture.md` — `executors.RegisterBuiltins` must be called |
| Backend boots, UI shows "no flow" | UI auto-discovers the active flow via `/components/`; check `curl :8080/api/components` | Restart, or pick a flow under `/flows` |
| Mock-LLM journey passes locally but flakes in CI | Stale `mock-llm` build (changes to mock fixtures don't trigger a rebuild on `compose restart`) | `docker compose ... build --no-cache mock-llm` (memory: `feedback_mock_llm_rebuild`) |
| Orphan `semteams-ui-agentic-*` containers from interrupted runs | Compose project-name mismatch — cleanup uses `--project-name semteams-agentic`, orphans were created with the default | `docker rm -f $(docker ps -aq --filter name=semteams-ui-agentic-)` |

### Profiling

```bash
./bin/semteams --debug --debug-port=8083 --config configs/flow-bootstrap.json
# pprof at http://localhost:8083/debug/pprof/
```

## Where to go from here

- **What runs end-to-end when I send a prompt?** —
  [`architecture.md`](architecture.md). The substrate-plus-overlays
  runtime, coordinator front door, live category packs, the beta.160
  artifact-handoff regression, and **how a sandbox gets created**.
- **What exactly can the demo claim?** —
  [`demo-mvp-claims.md`](demo-mvp-claims.md). Supported claims,
  non-claims, black-box evidence rules, and MAVLink-hard scope.
- **How do I add or change a capability pack?** —
  [`../configs/README.md`](../configs/README.md) plus the relevant
  `configs/rules/<pack>/README.md`.
- **How do I extend product-shell tools safely?** —
  [`../cmd/semteams/tools/README.md`](../cmd/semteams/tools/README.md).
- **How do I write a journey?** —
  [`journeys/README.md`](journeys/README.md). The journey IS the
  Playwright test under `ui/e2e/agentic/`.
- **Substrate concepts I'm missing** —
  [SemEngine docs](https://github.com/c360studio/semengine/tree/main/docs).
