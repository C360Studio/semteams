# Tasks: keep one dashboard on live metrics (#475)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

## 1. Evidence and approval

- [ ] 1.1 Scrape a mock-LLM stack with the commands in `notes/metric-map.md` § Live scrape and update the map and `proposal.md` where the scrape disagrees. Acceptance: the notes carry the exposed family list and one result per candidate expression. Hold: waiting for the coordinator to say the Docker host is free (#517 has first claim).
- [ ] 1.2 Proposal approval: `Approved-by:` is filled with the digest `task spec:queue` prints and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval

## 2. Change

- [ ] 2.1 Delete the four dashboards and write `semteams-overview.json` with the mapped expressions. Acceptance: `jq empty` passes and `git grep semstreams_ configs` prints nothing.
- [ ] 2.2 Update `configs/prometheus/prometheus.yml`, `docker/compose/services.yml`, `configs/grafana/provisioning/dashboards/default.yml` and `taskfiles/services.yml`. Acceptance: `docker compose -f docker/compose/services.yml --profile observability config -q` passes.

## 3. Evidence, gates and archive

- [ ] 3.1 With a mock-LLM stack up after a research journey, start the changed profile. Acceptance: the `semteams` target is up, every expression in `semteams-overview.json` returns a series, and Grafana lists exactly one dashboard; results in the pull request.
- [ ] 3.2 Run `task validate` on a clean tree. Acceptance: it passes.
- [ ] 3.3 After the approving review record, archive this change in one documents-only commit that ticks every task.
