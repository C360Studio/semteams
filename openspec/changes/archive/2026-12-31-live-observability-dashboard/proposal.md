# Keep one dashboard, on metrics SemTeams really exposes

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:6a283b083a54

Track: `quick`. The change adds no Requirement, touches no capability under `openspec/specs/`, exports nothing, and
touches no boot path of the product, no durability behavior and no gate file. Closes #475 (PR #520).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Four of the five dashboards are deleted: E2E Testing, IndexManager Metrics, Graph Processor and Cache Performance.
  They describe test tiers, components and cache levels that SemTeams does not run. The other option is to rebuild them
  on today's metrics, which makes new dashboards nobody has asked for.
- The Overview dashboard stays, renamed SemTeams Overview, with its five panels showing agent work: is the backend up,
  agent loops, failed share, model latency, and work in flight. The other option is to delete the whole monitoring
  add-on (Prometheus and Grafana), since today it cannot show anything.
- Prometheus moves from port 9090 to 9091 on your machine. Today it takes the port the SemTeams backend serves its
  metrics on, so the two cannot run together. Anyone who opens `localhost:9090` for Prometheus must use 9091.
- No automated check is added to catch the next metric rename. Each panel is proved once against a running stack; a
  later rename could empty a panel again without a test failing.

## Why

The opt-in `observability` profile shows nothing. All 29 metric names its dashboards query start with `semstreams_`,
which nothing emits since ADR-065 and #474. Six have a same-named `semengine_` metric at the pinned `v0.1.0-beta.1`,
but none can fill its panel: two are never recorded, and the four cache ones lack the `l1`/`l2`/`l3` label.

Renaming alone would not fix it. Prometheus publishes host port 9090 and scrapes `host.docker.internal:9090`
(`docker/compose/services.yml:151`, `configs/prometheus/prometheus.yml:24`), so with no backend running it reaches
itself and "Service Status" reads Up.

A live run on the mock model on 2026-12-31 confirmed this. 67 of the 70 panel queries returned nothing, and the other
three only ask whether a target is up. Prometheus refused to start beside a backend on port 9090, and with no backend it
reported itself as up. With the port changed, the new queries returned values, except model latency, which had no
model call to measure while Prometheus ran; task 3.1 must show it, and must check the loop panels with the backend
stopped. The results and the map of all 38 panels are in
`notes/metric-map.md`.

## What changes

- `configs/grafana/dashboards/`: four files deleted; `semstreams-overview.json` becomes `semteams-overview.json` with
  the expressions in `notes/metric-map.md`. The loop chart counts "Failed or cancelled" loops and shows a gap, not a
  zero, while the backend is down. The failed share leaves cancelled loops out and shows only the current backend
  process. The active-loop line says on the panel that it can read low after a restart.
- `configs/prometheus/prometheus.yml`: job and monitor become `semteams`; the second target (`:9190`) and the
  `statistical`/`semantic` labels go, because the tiered stack they name is not in this repository.
- `docker/compose/services.yml`: Prometheus host port 9091; Grafana's home dashboard path.
- `configs/grafana/provisioning/dashboards/default.yml` and `taskfiles/services.yml`: the names and port they print.

## Non-goals

- New metrics, new panels, alerts, or a runtime code change.
- Renaming the `semstreams-*` containers and network, which the other optional services share.
- Archived evidence under `docs/migrations/` that records the old files' hashes.
