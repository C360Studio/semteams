# Tasks: keep one dashboard on live metrics (#475)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

## 1. Evidence and approval

- [x] 1.1 Scrape a mock-LLM stack with the commands in `notes/metric-map.md` § Live scrape and update the map and `proposal.md` where the scrape disagrees. Acceptance: the notes carry the exposed family list and one result per candidate expression.
- [x] 1.2 Proposal approval: a judge approved `proposal.md` at the digest `task spec:queue` prints, recorded in its `Judged-by:` line ([ruling 2](https://github.com/C360Studio/semteams/pull/520#issuecomment-8270165233)), and the approval hold is removed. `Approved-by:` stays empty: the owner did not rule.

## 2. Change

- [x] 2.1 Delete the four dashboards and write `semteams-overview.json` with the mapped expressions, the "Failed or cancelled" label, an instant query for the share and the restart note in the active-loops label. Acceptance: `jq empty` passes and `git grep semstreams_ configs` prints nothing.
- [x] 2.2 Update `configs/prometheus/prometheus.yml`, `docker/compose/services.yml`, `configs/grafana/provisioning/dashboards/default.yml` and `taskfiles/services.yml`. Acceptance: `docker compose -f docker/compose/services.yml --profile observability config -q` passes.

## 3. Evidence, gates and archive

- [x] 3.1 Start the changed profile against a mock-LLM stack and make model calls while Prometheus scrapes it. Acceptance: the `semteams` target is up; each latency percentile returns a number (not `NaN`) during traffic; the in-flight expressions return a number; and Grafana lists exactly one dashboard. Check zero failures on a healthy clean run, the count and share against known terminal outcomes, and no loop count or share once the backend stops and Prometheus marks its series stale. Confirm the original unconditional fallback fails the outage check. Results in the pull request.
- [x] 3.2 Run `task validate` on a clean tree. Acceptance: it passes.
- [x] 3.3 After the approving review record, archive this change in one documents-only commit that ticks every task.
