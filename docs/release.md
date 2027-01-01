# Releases

SemTeams publishes one artifact: the container image `ghcr.io/c360studio/semteams`. The only publication path is
the `Publish` workflow in `.github/workflows/publish.yml`, and it publishes only for `v*` tags (owner ruling on #259).

## What a tag does

Pushing a tag such as `v0.1.0` starts `Publish`. Its first job runs `scripts/publish-verify.sh`, which fails the run
before anything is built unless the tag is SemVer 2.0 (`vMAJOR.MINOR.PATCH`, optionally `-PRERELEASE`, no build
metadata) and the tagged commit:

- is an ancestor of `main`;
- has no `Repository CI` run still queued or in progress;
- has a newest `Required` check-run (highest id) that concluded `success`.

The second job builds `linux/amd64` and `linux/arm64` from `docker/Dockerfile` at the verified commit, pushes the
image tags, and creates the GitHub release. It refuses a tag that already has a release.

## Which commits may be tagged

GitHub runs the `Publish` file of the tagged commit, not the one on `main`. A tag on a commit older than the merge of
PR #307 runs the deleted SemStreams workflows from history with no gate, and a tag on a commit with an edited
`publish.yml` runs that edit. Tag only commits at or after that merge. The real guard is a repository ruleset that
restricts `v*` tag creation to admins; the owner enables it in repository settings before the first tag.

## What is published

| Git tag | Image tags | GitHub release |
| --- | --- | --- |
| `v0.1.0` | `0.1.0`, `0.1` | latest, unless a higher version exists |
| `v0.1.0-rc.1` | `0.1.0-rc.1` | prerelease, never latest |

The release body is GitHub's generated notes, preceded by the image reference, its digest and a `docker pull` line.
Not published: binaries or tarballs, a `latest` image tag, any image from pushes to `main`, and the
`semteams-sandbox:dev` image, which stays build-local.

## Version reporting

The workflow passes the tag, commit and build date as Docker build args, and the Dockerfile stamps them into the
binary with `-ldflags`. A tagged image's `--version` ends with
`semteams version v0.1.0 (commit <sha>, built <date>)`. A plain `go build` reports `dev`.

## Dry run

Once the workflow is on `main`, run `gh workflow run publish.yml --ref main` (or use the Actions tab) with `dry_run`
left set. It runs the same verification, then builds both platforms as `dry-run-<short sha>` without logging in,
pushing or creating a release. Clearing `dry_run` fails verification: manual publication is not a path; push a tag.

## Recovery

A build on SemEngine `v0.1.0-beta.1` (#493) needs a fresh NATS; upgrading a v0.4.0 deployment in place is not supported.

The first SemEngine-backed tag (#411) carries the one-time storage break of
[ADR-065](adr/065-semengine-substrate-cutover.md) §3 as a breaking note: SemStreams-era NATS state is not read. A bad
release is fixed forward; the only full fallback is the pre-swap revision `053e8361` on fresh storage again. There is
no time limit on starting: a hung start reports not ready on `/readyz` until a stop signal (Ctrl-C, `docker stop`) ends
it. Such a boot exits with status 1.

The same tag renames SemTeams's own operator-facing names (#474), with no aliases; the mapping and the upgrade
steps are in [v0.4.0](#v040).

For publication itself:

A tag pushed before `main`'s CI finishes fails verification with `Repository CI still running` or
`no Required check-run found`. Wait for `Repository CI` to finish on that commit, then re-run the failed `Publish` run;
do not move or re-push the tag. Runs publish one at a time: a second tag waits for the first, and GitHub keeps only
one waiting run, so a third tag pushed meanwhile cancels the waiting one, which then needs a re-run.

## v0.1.0

`v0.1.0` is gated on milestone v0.1.0: the tag is cut only after the milestone's member issues are done.

## v0.4.0

`v0.4.0` is the first release on SemEngine. It is gated on #411 in milestone `semengine-port 4: mainline cutover`.
`Publish` creates the GitHub release with an image block and GitHub's generated notes; after it does, whoever pushed
the tag puts the notes below between the image block and the generated list. Their links point at the `v0.4.0` tag so
they resolve from the release page.

### Release notes

**Breaking: this release needs fresh storage and renamed operator settings. Upgrading in place is not supported.**

#### SemEngine is the substrate; SemTeams owns the agent runtime

SemTeams now runs on SemEngine `v0.1.0-alpha.16` (`fc5b464e`) and no longer imports SemStreams
([ADR-065](https://github.com/C360Studio/semteams/blob/v0.4.0/docs/adr/065-semengine-substrate-cutover.md)).
SemEngine owns transport, graph, graph queries, mutation, rule evaluation, lifecycle and generic durability.
SemTeams owns the agent runtime copied from frozen SemStreams `8b99efe9`: the loop, dispatch, model and tools
components, `agentrun`, personas, the `publish_agent` rule action and the trajectory route (`trajectory-gateway`).
Graph reads go to SemEngine's `graph-gateway` on `POST /graph-gateway/graphql`.
The `research` pack with its `1..4` budget, `/pulse` and scheduled Pulse, `autoresearch`, the `ops` observer and
`/work` behave as before; see the
[qualification record](https://github.com/C360Studio/semteams/blob/v0.4.0/docs/migrations/semengine-qualification/README.md).

Changed behavior (ADR-065 §4): stored rules apply before any component starts and the rule manager stops first; the
`rule-config` health service is gone; a failed `Start` attempts to release what it acquired, and keeps the handles it
could not release for a later `Stop`; a failed `publish_agent` is not retried (pending SemEngine #24); lost delivery
ownership reports `degraded`.

#### Start on fresh storage

SemEngine cannot read state a SemStreams-backed deployment wrote, and this release ships no migration
(ADR-065 §3). Every deployment starts on empty NATS JetStream, KV and Object Store volumes, and runs in progress at
upgrade are lost. Rollback is fix-forward: the only way back is the pre-swap revision `053e8361` on fresh storage
again.

- Compose deployments: run `down -v` with the same compose file, project name, profiles and environment you start
  with, so it removes that project's NATS volume. `-v` also deletes every other volume the project manages. Check what
  it will remove first with `docker compose -p <project> -f <file> config --volumes`. A bare `docker compose down -v`
  at the repository root finds no compose file, and in `ui/` it selects `docker-compose.yml`, which leaves the
  broker's data in place. For the agentic stack the repository ships the command as
  `npm --prefix ui run test:e2e:cleanup` (project `semteams-agentic`, `ui/docker-compose.agentic-e2e.yml`); the
  `task ui:test:e2e` journeys already start each run on a fresh stack.
- The standalone dev broker that `task dev:research`, `task dev:start` and `task dev:nats:start` run is restarted
  unchanged if it exists, so a `semstreams-nats` container created before the cutover keeps its old NATS image.
  Recreate it once, which discards its data
  ([getting-started](https://github.com/C360Studio/semteams/blob/v0.4.0/docs/getting-started.md#fastest-live-path-chat-ui)):

  ```bash
  task dev:nats:clean && task dev:nats:start
  docker inspect semstreams-nats --format '{{.Config.Image}}'   # nats:2.15.0-alpine@sha256:ac8f88a6…
  ```

#### Renamed environment variables, config path and metrics

The product's own SemStreams-named settings carry the SemTeams name (#474). The old names stop working in this
release; there are no aliases.

- **Environment:** each variable keeps its suffix under `SEMTEAMS_`: `SEMSTREAMS_CONFIG`,
  `_PERSONA_FRAGMENTS_PATH`, `_PERSONA_OVERLAY_PATH`, `_LOG_LEVEL`, `_LOG_FORMAT`, `_DEBUG`, `_DEBUG_PORT`,
  `_SHUTDOWN_TIMEOUT`, `_HEALTH_PORT`, `_NATS_URLS` and `_LOG_FULL_PAYLOAD` become `SEMTEAMS_CONFIG` and so on.
  `SEMSTREAMS_ROOT`, used only by contract tests, becomes `SEMTEAMS_ROOT`.
- **Startup refusal:** when any of those eleven retired variables is set, `semteams` exits before loading its
  configuration and names each one with its replacement (`checkRetiredEnv` in `cmd/semteams/flags.go`). `--help` and
  `--version` still work, and other variables are ignored. Without this, a stale `SEMSTREAMS_NATS_URLS` beside a
  valid config would be ignored and SemTeams would connect to the config's broker or `nats://localhost:4222`.
- **Host-side compose overrides:** the refusal sees only variables that reach the process. Compose files pass some
  settings through from the host, for example `SEMTEAMS_PERSONA_OVERLAY_PATH=${SEMTEAMS_PERSONA_OVERLAY_PATH:-}`
  (`ui/docker-compose.agentic-e2e.yml:170`). A host that still exports the old name passes nothing and nothing is
  refused; the setting silently falls back to its default. Rename host-side exports and `.env` entries too.
- **Config mount:** the image expects its config at `/etc/semteams/config.json`, not `/etc/semstreams`. A container
  that still mounts the old path fails at startup because the config file is missing.
- **Metrics:** agent-runtime metrics move from the `semstreams_` namespace to `semteams_` with subsystem and name
  unchanged, for example `semstreams_agentic_loop_iterations_total` becomes `semteams_agentic_loop_iterations_total`.
  Update PromQL, alerts and dashboards outside this repository; series history does not join across the rename.
  SemEngine's `semengine_*` metrics, `agentic_tool_web_emit_failures_total` and the `semstreams-nats` dev container
  name do not change. The bundled Grafana dashboards are tracked separately (#475).
