# Design: cached input and thinking in the recorded cost (#301)

## Context

SemTeams read at `30822be8`, SemEngine at the pin `v0.1.0-beta.1` (`SE/`).

- **The formula:** `internal/agentic/loop/graph_writer.go:734-744` charges the loop's total tokens in and out at two prices, for one endpoint.
- **Which endpoint:** `:716-728` takes the preferred one of the capability. The model client can use another: `internal/agentic/model/component.go:898-950`
  skips an endpoint that the breaker calls unhealthy, and the breaker is always on (`:186`). The response does not say which one answered
  (`internal/agentic/types.go:174-183`).
- **Usage:** `modelwire/types.go:93-97` has no cached field, so it is dropped. Five places copy prompt and completion tokens: `model/client_wire.go:355`,
  `stream_wire.go:85`, `client.go:860`, `stream.go:289`, `client_responses.go:149`. `total_tokens` is read and not used.
- **Totals:** `loop/handlers.go:1527-1548` adds a call to the loop's totals, after the checks for the time limit (`:1512`) and the iteration limit (`:1517`), which
  return first. The result goes on the terminal event (`:2597`, `:3418`), and the writer stamps it. Cost 0 writes no fact (`graph_writer.go:614`).
- **Prices:** `SE/model/registry.go:317-322` has an input and an output price only, and SemEngine refuses an undeclared key beside an endpoint
  (`test/contract/endpoint_pricing_test.go:26`). SemEngine's default branch has no cached price either (read 2027-01-02).

**Measured** from `docs/migrations/semengine-beta1-qualification/evidence/*/spend.jsonl`, Google's `usage` for each call:

| Run | Calls | Input | Cached | Visible output | Thinking | Recorded | Cached price, output = total − prompt |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `pulse-beta1` | 28 | 1,065,115 | 857,861 | 6,495 | 7,836 | $1.6464 | $0.4827 |
| `pulse-beta1-b` | 37 | 551,440 | 355,716 | 36,536 | 17,502 | $1.2131 | $0.7953 |

Twelve of the 65 responses have no `prompt_tokens_details`; the other 53 have `cached_tokens` in it. None has a field for thinking or for cache writes.

**Provider documents, read 2027-01-02:**
- [Google pricing](https://aistudio.google.com/docs/pricing): cached input is $0.075 (`gemini-helium`) and $0.15 (`gemini-4-neon`) per 1M; the output price includes thinking.
- [Google caching](https://aistudio.google.com/docs/caching): on by default, without a storage fee. From 2027-01-12 writes on Gemini 4 cost 1.25 times the input price
  "instead of" the input price. No field for written tokens is named, and the OpenAI-compatible endpoint that we use is not mentioned.
- [Anthropic's OpenAI-compatible endpoint](https://platform.claude.com/docs/en/api/openai-sdk), which our Claude entries use: no prompt caching, and both detail objects are
  always empty. The full input price is therefore right there, and no write price is needed.

**Framework alignment:** the agent runtime owns loop cost (ADR-061). No new tool, bucket, stream or component; one predicate and one configuration field.

## Goals / Non-Goals

The recorded cost equals list price times what the provider reported, call by call. Non-goals are in the proposal.

## Decisions

### D1. Where the cached price lives
- **A (recommended): a field of the loop component, `cached_input_price_per_1m_tokens`, from endpoint name to USD.** SemTeams owns that component. Start-up refuses a name
  that is no endpoint, a negative price, and one above the endpoint's input price. Cost: an endpoint's prices are in two places.
- **B: a SemEngine field beside the other two.** The better home, but it needs a SemEngine release and a re-pin before the cost is right. A can move there later.
- **Without a price:** cached tokens are charged at the full input price. That reads too high, never too low, and the stored cached count shows it. A contract test
  requires a cached price for each shipped Gemini endpoint. **Adopter seam:** who adds an endpoint that caches adds its price here; if not, its cost reads too high.

### D2. Thinking
- **A (recommended): for provider `gemini`, output is the larger of `completion_tokens` and `total_tokens − prompt_tokens`.** It stays right if Google starts to include
  thinking in `completion_tokens`. All Gemini chat paths use it. `agent.loop.tokens-out` and the token counts in the UI then mean billed output.
- **B: for every provider.** Nothing measured says what another provider's difference is; OpenAI counts reasoning inside output.
- **C: a separate thinking fact.** Nobody has asked for it, so it is not added. The visible count of a call is then not kept, and cannot be worked out later.

### D3. Cost of each call
- **A (recommended): the response names the endpoint that answered, and the loop handler prices each call and adds it up.** The terminal event carries the cost and the
  cached count, and the writer stamps them. One call without a price leaves the loop without a cost. An endpoint is unnamed only in a response produced before the
  upgrade; the preferred endpoint is used then, as today. `agent.loop.model-used` still names the preferred one.
- **B: keep one sum at the preferred endpoint.** Fewer fields, but a coordinator loop that moved from `gemini-pro` to `gemini-flash` is charged twice the price.
- **Cached count:** `agent.loop.tokens-cached-in` is part of `tokens-in`, and is written only when above 0. Without it, a reader knows that no cached input was
  *reported*, which a UI must show as unknown, not as 0%. The ratio is not stored, because it is one division. **Adopter seam:** do not add the two counts.

### D4. The last call
- **A (recommended): add the call to the totals before the two checks.** The loop still ends in the same way. **B: leave it.** The most expensive call is often the last.

### D5. Costs already stored
- **A (recommended): leave them.** The cached and thinking counts were never stored, so they cannot be recalculated. An existing store also keeps its configuration
  while the file's `version` is unchanged (`SE/config/manager.go:503`). **B: delete old cost facts.** It removes history for no reader.

### D6. What agents can read
- **A (recommended): run cost stays readable, and no `work.cost.` name is written.** `query_entity` returns whole loop entities today. The ruling on #492 is under work
  item costs and pricing documents. **B: hide `agent.loop.cost-usd` too.** It needs the filter that the first writer of `work.cost.` has to build; say so if you meant it.

### D7. Cache writes from 2027-01-12
- **A (recommended): say it, and add it once a real response shows the field.** All uncached input written would add $0.078 (16%) and $0.084 (11%) to the two runs.
- **B: charge all uncached input at 1.25 now.** Google says that part of each request is always charged at the standard price, so this reads too high, by an unknown amount.
- **The check:** two calls with the same prompt of about 6,000 tokens on each model, at most 1,000 output tokens, logging the raw `usage`. Input about $0.05, output at most
  $0.05. If no field appears, compare with the owner's Spend page, and the slice then chooses an estimate or a stated gap.

## Risks / Trade-offs

- **Not checked against the bill.** The $0.48 and $0.80 come from Google's counts and prices. The owner can compare 2026-12-31 on AI Studio's Spend page: about $1.28 for both
  runs, plus the live checks of #512. Nothing waits for it.
- **Gaps that stay, for slice 3a:** a cancelled loop records no tokens or cost; after a restart a loop counts only its later calls; context summaries are not counted (none ran in
  the two paid runs); a response without `usage` counts as 0.

## Migration Plan

No data change. A deployment with an existing store needs a fresh one, or a higher `version` in its file, to get the cached prices. Rollback is a revert.

## Open Questions

None that block. D6 and D7 name what the owner may want to change.
