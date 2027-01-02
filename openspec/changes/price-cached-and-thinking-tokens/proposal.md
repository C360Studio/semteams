# Make the recorded cost of a run match what the provider charges

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:bc2da45490d2

Track: `design`, for the new capability `model-cost`. Addresses #301 (PR #541), slices 1 and 2; the issue stays open. No gate file changes.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Input that Google served from its cache is charged at Google's cached price,** 5% of the normal one. The prices go in our own
  configuration, because SemEngine has no field for them. A model without a cached price is charged the full price, as today (D1).
- **Gemini's thinking counts as output,** because Google bills it that way. Token counts shown for Gemini runs go up too (D2).
- **Each model call is charged at the price of the model that answered it.** Today, when a model is failing and another takes over,
  the whole loop is charged at the first one's price (D3).
- **An answer that arrives after the loop's time limit is counted.** It is paid for, and today it is dropped from the cost (D4).
- **If one call in a loop has no known price, the loop shows no cost,** not a sum that is too low (D3).
- **Costs already stored stay wrong.** They are not recalculated (D5).
- **Agents no longer see what a run cost, or the model prices,** when they look something up in the graph. That follows your ruling on #492.
  Operators still see them, and agents still see token counts (D6).
- **No paid run is needed to approve or merge this.** The two paid runs of 2026-12-31 recorded Google's own counts for all 65 calls,
  and the tests use those.
- **From 2027-01-12 the cost will read too low again, by up to about 16% on those two runs.** Google then charges 1.25 times the input
  price for writing to its cache, and does not document how a response reports it. I recommend one paid check on or after that
  day: 4 calls, about $0.10, stopped at $0.25. It is a later claim, so approving this proposal does **not** approve that
  spending; say so separately if you want it (D7).

## Why

On a real status report run, SemTeams recorded $1.65 where the provider's price list gives about $0.48; on a second, $1.21 against
$0.80. An operator cannot judge spending from that, and every total, estimate or limit built on it would be wrong.

## What is already done

- **Slice 1 is done** (#248, PR #347; prices updated by PR #513): every model has a price, a test fails without one, and started
  loops record a cost. On the mock status journey all 8 loops did (`docs/migrations/semengine-beta1-qualification/README.md` § 2).
- **Of slice 2, nothing is done.** SemTeams drops the cached count (`internal/agentic/modelwire/types.go:93`).

## What changes

- `internal/agentic/`: the usage read from a response, the cost of each call, one new fact, and what the graph tools return to agents.
- `configs/`: cached prices for the two Gemini models and the mock ones. `schemas/` and `specs/` are regenerated.
- `test/e2e/mock/`: the mock model reports cached input, so the journeys use this path.
- Review: a cross-agent review in the `go-reviewer` lane. No UI code changes.

## Slices of #301 that are left

| Slice | Depends on |
| --- | --- |
| 2b. Charge cache writes | Google's change on 2027-01-12, and the paid check above |
| 3a. Total per run | This change. It must also settle the gaps in the design: cancelled loops, restarts and context summaries |
| 3b. Total per work item, project and month | 3a and #531, which stores items and projects. For native tasks also #533, and a link from a run to a task, which #533 leaves out. Before a total is stored as a work item cost, agents must be kept from reading it |
| 4. Estimate before a run | 3a, and enough finished runs recorded after this change |
| 5. Cost in the UI | 3a for a run; 3b for items and projects, after #533, which changes the same page |
| 6. Spending limits (#298) | 3a |

## Non-goals

- The slices above, and choosing a model by price. Ordering prompts to cache better: 81% and 65% of input was already cached.
- Replacing the provider's bill. The recorded cost stays an estimate at list price.
