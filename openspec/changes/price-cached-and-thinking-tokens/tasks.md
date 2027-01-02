# Tasks: cached input and thinking in the recorded cost (#301)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

Docker stacks and `task validate` wait while another session on this host runs one. No real-model run is part of this change.

## 1. Approval

- [ ] 1.1 `proposal.md`, `design.md` (D1 to D7) and the spec delta are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit. Hold: OPEN-Q proposal awaits owner approval

## 2. Runtime

Each task writes its failing tests first, and `task mutate:check` reports `detection` for each mutant it names.

- [ ] 2.1 Read cached input and thinking from a response (D2-A). Premise: `modelwire/types.go:93-97`, and the five places that copy usage in `internal/agentic/model/`. Acceptance: the scenarios of *Thinking tokens count as output*, on each Gemini chat path; the cached count is read on all five; a reported 0 and a missing count stay apart on all five, in one test each; a cached count above the prompt count, or a negative one, never makes a negative charge. Mutants: the provider check, the larger-of, the cached count on each path, a missing count read as 0.
- [ ] 2.2 The response names the endpoint that answered (D3-A). Premise: `model/component.go:645-710`, `:898-950`; `types.go:174-183`. Acceptance: with the preferred endpoint unhealthy, the response names the fallback; an error response with usage names its endpoint too.
- [ ] 2.3 The cached prices in the loop component's configuration, checked at creation (D1-A). Premise: `loop/config.go:49-71`, `loop/component.go:395-470`. Acceptance: the scenario *A wrong cached price*; `task schema:generate` leaves no drift. Mutants: each of the three refusals.
- [ ] 2.4 Price each call and add it up, before the two limit checks; carry cost and cached count on the terminal events; stamp them (D3-A, D4-A). Premise: `loop/handlers.go:1512-1548`, `:2597`, `:3418`; `graph_writer.go:292`, `:318`, `:716-744`; `vocab/predicates.go:445-458`; `rule_fields.go:136`, `:186`, `:509`. Acceptance: every scenario of the first two Requirements except the recorded usage, and *An answer after the time limit*, *The same answer twice*; *A reported zero* and *No cached count was reported* are separate tests, and both read the stamped facts and the terminal event; a response without an endpoint name is priced at the preferred one. Mutants: the endpoint used for the price, the missing price, the order of the limit checks, the fallback to the input price, a zero sum left out, a missing count stamped as 0.
- [ ] 2.5 Replay the 65 recorded usages through the model client against a local server, and price them with `configs/flow-bootstrap.json`. Premise: `evidence/*/spend.jsonl`; the expected sums come from the design's table, computed by a separate script; the second equals what the spending guard counted during the run. Acceptance: the scenario *The recorded usage of two real runs*. Mutants: the cached price, the thinking rule.
- [ ] 2.6 The graph tools omit the run's cost and the model prices from the records that they return (D6-A). Premise: `tools/executors/graph_query.go:251-267`, `:327-344`, `:856-864` return the stored bytes. Acceptance: both scenarios of *Agents do not see run cost by default*, with the same priced loop read from storage and through all three tools; a record without these statements is returned unchanged; large numbers keep their exact value. Mutants: the filter on each of the three tools, each of the three names.

## 3. Configuration, mock and documents

- [ ] 3.1 Cached prices in `flow-bootstrap.json` (`gemini-flash` 0.075, `gemini-pro` 0.15) and in `e2e-flow-bootstrap.json` (0.075), and corrected notes. Premise: the notes say that `computeCost` does not model the cached price. Acceptance: `endpoint_pricing_test.go` fails when a Gemini endpoint's cached price is removed or changed; `TestConfigDispatch` passes.
- [ ] 3.2 The mock model reports cached input. Premise: `test/e2e/mock/openai_server.go:80-84`. Acceptance: `loop_cost_stamp_integration_test.go` covers *Cached input was reported* and *One priced loop, read by an operator and by an agent* on real NATS; on the mock status journey every loop, started loops included, has a cost that equals its tokens at the three prices.
- [ ] 3.3 In `docs/getting-started.md`, or the page that explains model configuration if there is one: what the recorded cost includes, how to add a cached price, that agents do not see cost or prices, the gaps of the design, and the cache-write charge from 2027-01-12.

## 4. Gates, review and archive

- [ ] 4.1 Run `task validate` on a clean tree. Acceptance: it passes, with the result in the pull request.
- [ ] 4.2 The `go-reviewer` lane of a cross-agent review records `Verdict: APPROVE`.
- [ ] 4.3 In one documents-only commit, archive this change with every task ticked. Acceptance: `task spec:check` and `task test:spec` pass.
