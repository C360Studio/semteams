import { expect, test } from "vitest";
import config from "../../../../configs/flow-bootstrap.json";
import type { components } from "./api.generated";

type LoopConfig = components["schemas"]["agentic-loop.v1"];

// The assignment is the check: svelte-check fails when the generated type does
// not accept the map that we ship.
// spec: model-cost / Cached input is counted and priced apart
test("the generated loop configuration type accepts the shipped cached prices", () => {
  const prices: LoopConfig["cached_input_price_per_1m_tokens"] =
    config.components["teams-loop"].config.cached_input_price_per_1m_tokens;
  expect(prices).toEqual({ "gemini-flash": 0.075, "gemini-pro": 0.15 });
});
