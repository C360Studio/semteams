# Implementation notes (#406)

Choices the tasks made that `design.md` does not spell out.

## Task 2.1 (trajectory-gateway)

- Status mapping beyond D2: responder `fatal` and an invalid page answer 502 class `fatal`; an unclassified error
  (NATS timeout, no responders, disconnected) answers 503 `transient`; a non-GET answers 405 `invalid`.
- `limit=0` is accepted and omitted, so the responder uses its default; a `loopId` containing `/` is 400.
- The route is the subtree `{prefix}/trajectories/` so an empty `loopId` reaches the handler and answers 400, not 404.
- Config decoding is strict: exactly one `agentic_queries` `nats-request` output with one wildcard-free subject;
  `query_timeout` defaults to 60s like the frozen gateway; inputs are refused.
- The component asserts only `component.LifecycleComponent`, not `gateway.Gateway` (manifest #404 note), and adds no
  OpenAPI path: the frozen pattern registers paths in `init()`, which would break "importing registers nothing".
- The page's `loop_id` is not compared with the requested one, matching the donor.
- Mutation: removing the trailer check survives `TestValidatePage` because the later whole-body `json.Unmarshal`
  also refuses trailing data (the same redundancy is in the donor, `semstreams gateway/graph-gateway/component.go:2092-2120`).
  It is an equivalent mutant; the check stays as adapted. `DisallowUnknownFields` and the class mapping report
  `detection`.
- Responder-backed cases need Docker (`internal/natstest`, `integration` tag) and run under `task test:integration`;
  pure-function and refuse-before-NATS cases run in `task test`.
- Adding a tenth factory moved catalog-size assertions: `cmd/semteams/payload_registry_test.go`,
  `test/contract/semengine_port_baseline_test.go`, `docs/migrations/semengine-port-baseline/baseline.json`; the ledger
  generator's `gateway/graph-gateway` row now names the split.

## Tasks 3.2-3.5 (UI)

- The empty-page marker applies only on HTTP 400; a 502/503 mentioning it still throws. `AgentApiError` carries the
  route's `error` as message and the decoded body as details.
- `graphApi` decodes the GraphQL error body on non-OK responses (message, class, code), falling back to `statusText`.
- `pathSearch` takes an options object (`direction`, `maxDepth`, `maxNodes`, `predicates`); DataView is the only caller.
- A neighbour whose `getEntity` fails stays in the graph ID-only with its path relationship; path relationships are
  merged into kept entities, deduplicated by relationship id.
- D6: neither the frozen pin nor SemEngine alpha.16 has a `timeout` error class (`semengine pkg/errs/errs.go:30-34`);
  a timeout reaches the UI as HTTP 504 on both gateways. `isGraphTimeout` checks 504, class `timeout`, or a code
  matching `timeout|deadline`; 504 is the case that fires today.
- The old `pathSearch` selection (`triples`, `edges`) never matched the frozen response (`pathrag.go:36-47`), so
  expansion drew no edges before this change.
- Also deleted as dead once `globalSearch` went: `transformGlobalSearchResult`, `GlobalSearchResult`,
  `SearchRelationship`, `executeQueryWithExtensions` and their tests.
