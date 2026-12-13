# Rename SemTeams-owned SemStreams env, config path and agent metrics

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:149cfbad25bb

Track: design. The change touches the boot path (`cmd/semteams/flags.go`, `cmd/semteams/main.go`, `docker/Dockerfile`,
both compose files) and adds a Requirement to `runtime-composition`. It touches no gate file (protocol § 2 *Gate
files*): `.github/workflows/`, `.agents/review-policy.json`, `.agents/hosts/` and `scripts/merge-check.sh` reference
none of the renamed names (grep at `62c0dc64`).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Rename the product's environment variables, container config folder and agent-runtime metric names to the SemTeams
  name, in the same release as the storage break, so operators change their deployment once.
- Make the old names stop working in this release, with no period where both work.
- Make the product refuse to start, naming the new variable, when one of its own retired variables is still set,
  instead of quietly ignoring it; for example a stale message-broker address would otherwise connect to a local
  broker. Help and version still work, and unrelated variables are ignored.
- Leave the optional monitoring dashboards and their scrape labels to their own issue: none of their panels reads an
  agent-runtime metric, so this change has nothing in them to move.

## Why

Owner decision on #474 (2026-12-13): rename before v0.4.0 (#411) so the release carries one operator-facing break,
the one ADR-065 already makes. After the cutover one binary emits `semengine_*` substrate metrics and `semstreams_*`
agent metrics and reads `SEMSTREAMS_*` env, names of a retired framework that SemTeams now owns (#410, PR #473, D2).

## What changes

- Env: every `SEMSTREAMS_*` variable becomes `SEMTEAMS_*` (11 variables, design D1), with callers in the
  compose files, `ui/Taskfile.yml`, `.env.example`, `scripts/qualify-migration-browser.py` and the help text.
- Config mount: `/etc/semstreams` becomes `/etc/semteams` (`docker/Dockerfile`, both compose files).
- Metrics: each family formerly registered under `semstreams` (84 definitions) moves to `semteams` with the same
  subsystem and name (D2); `agentic_tool_web_emit_failures_total` and SemEngine's `semengine_*` names are untouched. The UI metrics tab strips the new prefixes.
- Before loading configuration, boot rejects any of the eleven retired runtime keys present in the process
  environment, naming each and its replacement; other keys are ignored, help and version are preserved (D3).
- Docs that #473 wrote as "kept through the cutover" name the new names; ADDED Requirement *Operator-facing names
  carry the SemTeams identity*, checked by startup-validation and metric-family tests (D5).

## Non-goals

- SemEngine-owned names (`semengine_*`, `SEMENGINE_*`); the dev broker container name `semstreams-nats`.
- Dashboards and `configs/prometheus/prometheus.yml` (#475, D4); historical records (ADRs, `docs/migrations/`,
  archived changes, browser evidence JSON).
- Log strings citing `semstreams_nats_max_delivery_exhaustions_total`, a metric no runtime emits (filed separately).

## Impact

- Operators: rename env vars, the config mount and any host-side compose overrides (compose interpolation can drop an
  old one before the guard sees it) at the v0.4.0 upgrade; Prometheus queries on `semstreams_*` agent
  series move to `semteams_*` (history does not join across the rename).
- Verification: `task validate`, `task test:integration`, mock E2E (`task ui:test:e2e`) on the renamed compose.

Closes #474.
