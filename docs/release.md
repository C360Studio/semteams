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

The first SemEngine-backed tag (#411) carries the one-time storage break of
[ADR-065](adr/065-semengine-substrate-cutover.md) §3 as a breaking note: SemStreams-era NATS state is not read. A bad
release is fixed forward; the only full fallback is the pre-swap revision `053e8361` on fresh storage again. Boot is
not yet bounded (#467): a hung start is stopped by the operator, not by a deadline.

The same tag renames SemTeams's own operator-facing names (#474), with no aliases:

- Environment variables `SEMSTREAMS_<suffix>` become `SEMTEAMS_<suffix>` (same suffix): `CONFIG`,
  `PERSONA_FRAGMENTS_PATH`, `PERSONA_OVERLAY_PATH`, `LOG_LEVEL`, `LOG_FORMAT`, `DEBUG`, `DEBUG_PORT`,
  `SHUTDOWN_TIMEOUT`, `HEALTH_PORT`, `NATS_URLS`, `LOG_FULL_PAYLOAD`. Boot refuses to start while any of these eleven
  retired keys is set in its environment and names the replacement (`cmd/semteams/flags.go`, `checkRetiredEnv`).
- The container config mount moves from `/etc/semstreams` to `/etc/semteams`; the image runs
  `--config /etc/semteams/config.json`.
- Agent-runtime Prometheus families move from `semstreams_` to `semteams_` with the same subsystem and name, for
  example `semteams_agentic_loop_iterations_total`. Queries and alerts on the old names return nothing, and series
  history does not join across the rename. SemEngine's `semengine_` families are unchanged.
- Rename host-side overrides too. Compose substitutes `${SEMTEAMS_PERSONA_OVERLAY_PATH:-}` from the host
  (`ui/docker-compose.agentic-e2e.yml`), so a host still exporting `SEMSTREAMS_PERSONA_OVERLAY_PATH` is silently
  dropped before the container starts and the boot check never sees it.

For publication itself:

A tag pushed before `main`'s CI finishes fails verification with `Repository CI still running` or
`no Required check-run found`. Wait for `Repository CI` to finish on that commit, then re-run the failed `Publish` run;
do not move or re-push the tag. Runs publish one at a time: a second tag waits for the first, and GitHub keeps only
one waiting run, so a third tag pushed meanwhile cancels the waiting one, which then needs a re-run.

## v0.1.0

`v0.1.0` is gated on milestone v0.1.0: the tag is cut only after the milestone's member issues are done.
