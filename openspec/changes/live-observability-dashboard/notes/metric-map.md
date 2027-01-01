# Metric inventory, panel map and live scrape (#475)

Read from source on 2026-12-31 at SemTeams `59f62f44` and SemEngine `v0.1.0-beta.1`, then checked against a running
mock-LLM stack the same day (§ Scrape results). SemEngine paths are relative to the module root.

## What the process exposes

`/metrics` serves one private registry (`metric/registry.go:109`), on port 9090 (`configs/flow-bootstrap.json`).

| Families | Source | Expected on a SemTeams stack |
| --- | --- | --- |
| `semengine_service_status` | `metric/core.go:31`, set at `service/base.go:285` | yes |
| `semengine_errors_total` | `metric/core.go:82` | only after a health or metrics publish fails |
| `semengine_messages_*_total`, `semengine_processing_duration_seconds`, `semengine_health_status`, `semengine_log_entries_total` | `metric/core.go` | no: registered, but no non-test code in SemEngine or SemTeams records them |
| `semengine_startup_units` | `service/startup_metrics.go:32` | yes |
| `semengine_rule_*` (17) | `processor/rule/metrics.go`, `fire.go` | yes |
| `semengine_graph_ingest_*` | `processor/graph-ingest/metrics.go`, `poison_inventory.go`, `graph/readiness/gauges.go` | yes |
| `semengine_dispatch_*` (6), `semengine_objectstore_*` | `internal/dispatch/keyed_pool.go:363-390`, `storage/objectstore/metrics.go` | yes |
| graph-query search counters | `processor/graph-query/metrics.go:29,33` | yes |
| `semengine_cache_*{component="entity_query_cache"}` | `internal/cache/metrics.go`, `processor/graph-ingest/component.go:640` | yes; no `cache` label |
| `semengine_jetstream_*`, `semengine_nats_server_refusals_total`, `semengine_nats_direct_read_fallbacks_total` | `natsclient/jetstream_metrics.go` | no: `cmd/semteams/main.go:842` builds the client without `WithMetrics` |
| `semengine_nats_max_delivery_*` (3) | `internal/maxdelivery/handle.go:39-51` | registered; each appears after its first event, see below |
| graph-index, clustering, embedding, lexical, spatial, temporal | `processor/graph-*/metrics.go` | no: not in `configs/flow-bootstrap.json` |
| `semteams_agentic_loop_*`, `_agentic_model_*`, `_agentic_tools_*`, `semteams_router_*`, `semteams_agentrun_*` | `internal/agentic/` | yes; a family with labels appears after its first event |
| `semteams_decide_tool_action_*` (2), `agentic_tool_web_emit_failures_total` | `internal/agentic/tools/decide.go:36,59`, `executors/web_emit.go:43` | no: `promauto` puts them on the default registry, which `/metrics` does not serve |

## Max-delivery counter (asked for #480)

From source, `semengine_nats_max_delivery_exhaustions_total{domain,stream,consumer}` is registered on the registry
`/metrics` serves, and an absent series means nothing has been counted yet:

- `ConfigureFromServices` resolves the defaults (`service/service_manager.go:155`), which add `max-delivery-observer`
  unless it is set to false (`service/service_configs.go:93`). No SemTeams config names it.
- The observer registers its counters on `deps.MetricsRegistry` when it is built (`service/max_delivery_observer.go:58`),
  the registry SemTeams passes at `cmd/semteams/main.go:936`. The NATS client's missing `WithMetrics` does not matter.
- It is a labelled counter with no preset labels, so `/metrics` prints neither its series nor its `# TYPE` line until the
  first parked message. The scrape alone cannot tell that from "not registered".
- `semengine_service_status{service="max-delivery-observer"}` can: 2 means the service is running, so its counters were
  registered. If that series is absent or not 2, the reading above is wrong.
- The first parked message makes the series appear at 1, so `rate()` or `increase()` misses it; read the value itself.

## Same-named successors of the 29 queried names

Six of 29 have one. `messages_processed_total` and `processing_duration_seconds` are never recorded.
`cache_{hits,misses,evictions}_total` and `cache_size` carry `component`, not the `cache="l1|l2|l3"` the panels select.

## Panels

| Dashboard | Panels | Decision |
| --- | --- | --- |
| E2E Testing | 11 | Delete. Compares a `statistical` and a `semantic` tier from a compose stack this repository does not have; the rest are index and message names that are gone or never recorded. Rule activity has a successor (`semengine_rule_firings_total`), not worth a dashboard. |
| IndexManager Metrics | 8 | Delete. SemTeams runs no graph-index component. |
| Graph Processor | 8 | Delete. Entity and edge counts, write batching and pending writes have no successor; `semengine_graph_ingest_graph_mutation_outcomes_total` covers part of one panel. |
| Cache Performance | 6 | Delete. There are no L1, L2 and L3 caches; one small query cache exists. |
| SemStreams Overview | 5 | Keep and remap, below. |

| Overview panel today | Becomes | Candidate expression |
| --- | --- | --- |
| Service Status | Service Status | `up{job="semteams"}` |
| Message Throughput | Agent Loops (since backend start) | `semteams_agentic_loop_loops_created_total`; `semteams_agentic_loop_loops_completed_total`; `sum(semteams_agentic_loop_loops_failed_total) or (0 * sum(semteams_agentic_loop_loops_completed_total))`, labelled "Failed or cancelled" |
| Error Rate | Failed Loops (share since backend start) | Instant query: `(sum(semteams_agentic_loop_loops_failed_total{reason!="cancelled"}) or vector(0)) / ((sum(semteams_agentic_loop_loops_completed_total) + (sum(semteams_agentic_loop_loops_failed_total{reason!="cancelled"}) or vector(0))) > 0)` |
| Processing Latency | Model Request Latency (p50, p95, p99) | `histogram_quantile(0.50, sum by (le) (rate(semteams_agentic_model_request_duration_seconds_bucket[5m])))`, same for 0.95 and 0.99; unit `s` (today `ms` on a seconds value) |
| Worker Pool Status | Work In Flight | `semteams_agentic_loop_active_loops`; `sum(semteams_agentic_model_requests_in_flight)`; the first is labelled "Active loops (can read low after a restart)" |

- Totals, not `rate()`, for loops: a labelled counter first appears already at 1, so `rate()` hides the first failure.
- The failed count falls back to zero times the completed count, not `vector(0)` ([judge ruling 1](https://github.com/C360Studio/semteams/pull/520#issuecomment-8270124221)). The
  completed counter exists from process start, so a clean run reads 0, and a stopped backend leaves a gap. `vector(0)`
  would draw a zero during an outage.
- The share is an instant query. The panel shows the last value it has, so a range query could show the previous
  process's share after a restart with no finished loop.
- `loops_failed_total` counts cancelled loops under `reason="cancelled"` (`internal/agentic/loop/terminal_owner.go:237`).
  The count includes them, hence its label; the share leaves them out.
- `active_loops` starts at 0 in each process, and only a created loop adds to it (`loop/metrics.go:517`). A loop that
  finishes after a backend restart subtracts one that was never added, so it can read low or negative. The series
  label says so on the panel itself, not only in a hover text.
- Latency buckets stop at 51.2 s (`model/metrics.go:73`), so a slower call reads as 51.2 s.

## Scrape results (2026-12-31, task 1.1)

One `research-mvp` journey on the mock model with no provider keys: passed, 7 loops created and completed. The commands
below ran at `af11999d`; the stack, the profile and their volumes were removed afterwards.

- **Families:** 125 exposed: 43 `semengine_`, 44 `semteams_`, 38 `go_`/`process_`, and no `semstreams_`. The families this
  page marks "no" were all absent.
- **Shipped panels:** 67 of 70 distinct expressions returned no series. The three others are `up` queries.
- **Port clash:** with host port 9090 taken, the shipped profile fails: `Bind for 0.0.0.0:9090 failed: port is already
  allocated`. With only the port changed to 9091 it starts, its `:9090` target is up and its `:9190` target is down.
- **Self-scrape:** with no backend running, the shipped profile reports `up{job="semstreams",instance="statistical"}` = 1.
- **Grafana:** loads all five shipped dashboards, so provisioning itself works.
- **Max-delivery (#480):** no `semengine_nats_max_delivery_*` line; `semengine_service_status{service="max-delivery-observer"}`
  is 2 and the backend logged `max-delivery observer started`. So the counter is registered and not yet counted.

| Candidate | Result |
| --- | --- |
| loops created / completed | 7 / 7 |
| loops failed, `or vector(0)` | 0 |
| failed share | 0 |
| p95 model latency | `NaN`: no model call happened while Prometheus was scraping. The 11 buckets exist, 10 requests each |
| active loops / model requests in flight | 0 / 0 |

The scrape changed no expression. Judge ruling 1 later replaced the failed-count fallback; § Live proof runs the new one.

## Live proof (task 3.1)

The changed profile as committed at `7b76d4f4`, beside the same mock stack with its metrics on host port 9090. Grafana
lists one dashboard, SemTeams Overview; the `semteams` target is up; the monitor label is `semteams`. Every query below is
read from `semteams-overview.json`.

| Reading | Clean run | Traffic (4 prompts) | 1 cancelled, 1 failed | Backend stopped | Restarted |
| --- | --- | --- | --- | --- | --- |
| Created / completed | 7 / 7 | 11 / 11 | 13 / 11 | none | 0 / 0 |
| Failed or cancelled | 0 | 0 | 2 | none | 0 |
| Failed share | 0 | 0 | 0.0833 (1 of 12) | none | none |
| Latency p50 / p95 / p99 (s) | none | 0.05 / 0.095 / 0.099 | 0.06 / 10.88 / 12.42 | as before, for the 5-minute window | as before |
| Old `vector(0)` fallback | 0 | 0 | 2 | **0: fails the outage check** | 0 |

- `/metrics` read `cancelled` 1 and `model_error` 1 at the third column. The failure came from stopping the mock model.
- Model requests in flight read 1 while the mock model was paused. Active loops read 0 at every sample; a loop in
  progress was never caught.
- In Grafana the Agent Loops lines stop at the outage and start again at 0, with a gap between them. The "Failed Loops"
  title was cut off, so that tile is now 8 columns wide instead of 4; the wider tile was checked in Grafana.

`semengine_`:
cache_deletes_total, cache_evictions_total, cache_hits_total, cache_misses_total, cache_sets_total, cache_size,
dispatch_completed_total, dispatch_inflight, dispatch_processing_duration_seconds, dispatch_queue_depth,
dispatch_queue_wait_seconds, dispatch_submitted_total, graph_ingest_batch_query_missing_total,
graph_ingest_bootstrap_complete, graph_ingest_cas_retries_total, graph_ingest_entities_updated_total,
graph_ingest_graph_mutation_outcomes_total, graph_ingest_guard_record_refusals_total,
graph_ingest_ingest_lag_seconds, graph_ingest_lag, graph_ingest_late_inputs_total, graph_ingest_poisoned_entities,
graph_ingest_processing_duration_seconds, graph_ingest_readiness, graph_ingest_readiness_state,
graph_ingest_redeliveries_dropped_total, graph_ingest_stale_sets_total, graph_ingest_staleness_seconds,
graph_ingest_status_publish_failures_total, graph_ingest_unguarded_inputs_total,
graph_query_search_merge_failed_total, objectstore_operation_errors_total, objectstore_read_operations_total,
objectstore_write_duration_seconds, objectstore_write_operations_total, rule_active_rules, rule_deadlines_total,
rule_entity_updates_total, rule_events_published_total, rule_firings_total, rule_reloads_total, service_status,
startup_units.

`semteams_`:
agentic_loop_active_loops, agentic_loop_context_compacted_region_tokens,
agentic_loop_context_compaction_tokens_saved, agentic_loop_context_compactions_total,
agentic_loop_context_utilization, agentic_loop_duration_seconds, agentic_loop_iterations_per_loop,
agentic_loop_iterations_total, agentic_loop_loops_completed_total, agentic_loop_loops_created_total,
agentic_loop_request_tokens_in, agentic_loop_request_tokens_out, agentic_loop_tool_calls_dispatched_total,
agentic_loop_tool_results_received_total, agentic_loop_tool_results_truncated_total,
agentic_loop_trajectory_steps_total, agentic_model_endpoint_health_state, agentic_model_request_duration_seconds,
agentic_model_requests_in_flight, agentic_model_requests_total, agentic_model_stream_chunks_total,
agentic_model_tokens_total, agentic_model_tool_calls_returned, agentic_tools_execution_duration_seconds,
agentic_tools_executions_total, agentic_tools_outcome_collisions_total, agentic_tools_outcome_total,
agentic_tools_registered, router_activity_view_applied_revision, router_activity_view_caught_up,
router_activity_view_coalesced_drops_total, router_activity_view_max_pending_keys,
router_activity_view_poisoned_total, router_activity_view_subscribers, router_activity_view_watcher_lost_total,
router_completions_received_total, router_http_request_duration_seconds, router_http_requests_total,
router_messages_received_total, router_routing_duration_seconds, router_sse_connections_active,
router_sse_events_total, router_tasks_submitted_total, router_terminal_settlement_total.

## Live scrape

Needs the shared Docker host alone: host ports 3100, 9090, 9091 and 3000. Mock model only; the worktree has no `.env`.
Run from the worktree root with `bash`. `npm --prefix ui ci` and the Playwright browser come first and need no Docker.

```bash
export OUT="$(mktemp -d)"; unset GEMINI_API_KEY ANTHROPIC_API_KEY BRAVE_SEARCH_API_KEY

# 0. Host is free: both must print nothing
docker ps --format '{{.Names}}'
for p in 3000 3100 9090 9091; do lsof -nP -iTCP:$p -sTCP:LISTEN; done

# 1. Stack plus one research journey (six mock loops), left running
KEEP_STACK_UP=1 task ui:test:e2e:agentic:research-mvp

# 2. The scrape itself
docker exec semteams-ui-agentic-backend wget -qO- http://localhost:9090/metrics > "$OUT/metrics.txt"
grep '^# TYPE' "$OUT/metrics.txt" | awk '{print $3, $4}' | sort > "$OUT/families.txt"; wc -l "$OUT/families.txt"
grep -cE '^semstreams_' "$OUT/metrics.txt"   # expected 0
grep -E '^(semengine_(messages|processing|health|log|jetstream|nats_server|nats_direct)|semteams_decide|agentic_tool_web)' "$OUT/metrics.txt"   # expected nothing

# 2b. Max-delivery counter (#480): no exhaustions line is normal; the status line must read 2
grep 'semengine_nats_max_delivery' "$OUT/metrics.txt" || echo 'no max-delivery series'
grep 'semengine_service_status{service="max-delivery-observer"}' "$OUT/metrics.txt" || echo 'OBSERVER NOT RUNNING'
docker logs semteams-ui-agentic-backend 2>&1 | grep -m1 'max-delivery observer started'

# 3. Publish the backend's metrics on host :9090, as a native `task dev:start` backend does (the stack publishes none)
docker run -d --rm --name semteams-475-relay --network semteams-agentic_agentic-net -p 9090:9090 \
  caddy:2-alpine caddy reverse-proxy --from :9090 --to backend:9090
curl -sf localhost:9090/metrics | head -3

# 4. The profile as shipped: expected to fail, host port 9090 is taken
docker compose -p semteams-475 -f docker/compose/services.yml --profile observability up -d prometheus
docker compose -p semteams-475 -f docker/compose/services.yml --profile observability down -v

# 5. Same profile with only the host port changed
printf 'services:\n  prometheus:\n    ports: !override ["9091:9090"]\n' > "$OUT/port.yml"
docker compose -p semteams-475 -f docker/compose/services.yml -f "$OUT/port.yml" --profile observability up -d
sleep 45
curl -s localhost:9091/api/v1/targets | jq -r '.data.activeTargets[] | "\(.labels.job) \(.scrapeUrl) \(.health)"'
curl -s -u admin:admin 'localhost:3000/api/search?type=dash-db' | jq -r '.[].title'

# 6. Every shipped expression (expected: 0 series for all but up), then every candidate
q() { printf '%s | %s\n' "$(curl -sG localhost:9091/api/v1/query --data-urlencode "query=$1" | jq -c '[.status, (.data.result|length), [.data.result[0:3][].value[1]]]')" "$1"; }
jq -r '.panels[].targets[]?.expr' configs/grafana/dashboards/*.json | sort -u | while IFS= read -r e; do q "$e"; done | tee "$OUT/shipped.txt"
F='(sum(semteams_agentic_loop_loops_failed_total{reason!="cancelled"}) or vector(0))'
for e in semteams_agentic_loop_loops_created_total semteams_agentic_loop_loops_completed_total \
  'sum(semteams_agentic_loop_loops_failed_total) or vector(0)' \
  'sum(semteams_agentic_loop_loops_failed_total) or (0 * sum(semteams_agentic_loop_loops_completed_total))' \
  "$F / ((sum(semteams_agentic_loop_loops_completed_total) + $F) > 0)" \
  'histogram_quantile(0.95, sum by (le) (rate(semteams_agentic_model_request_duration_seconds_bucket[5m])))' \
  'sum by (le) (semteams_agentic_model_request_duration_seconds_bucket)' \
  semteams_agentic_loop_active_loops 'sum(semteams_agentic_model_requests_in_flight)'; do q "$e"; done | tee "$OUT/candidates.txt"

# 7. Teardown: only what this run started
docker compose -p semteams-475 -f docker/compose/services.yml -f "$OUT/port.yml" --profile observability down -v
docker stop semteams-475-relay
task ui:test:e2e:agentic:cleanup
```

The journey ends before Prometheus starts, so `rate()` over latency may return `NaN` or nothing; the plain bucket query
beside it shows the series exists.
