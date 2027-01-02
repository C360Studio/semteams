## ADDED Requirements

### Requirement: A loop's cost follows the provider's reported usage

A completed or failed loop SHALL record in `agent.loop.cost-usd` the sum, over the model calls applied to it, of uncached
input, cached input and output tokens, each at its own price per million for the endpoint that answered that call. A loop in
which a call was answered by an endpoint without an input or output price SHALL record no cost.

#### Scenario: The recorded usage of two real runs

- **GIVEN** the 65 Gemini responses' usage recorded in `docs/migrations/semengine-beta1-qualification/evidence/`
- **WHEN** each is read by the model client and priced with the shipped configuration
- **THEN** the calls of the first run add up to 0.4827 USD and those of the second to 0.7953 USD, each within 0.0001

#### Scenario: Another model takes over

- **GIVEN** a loop whose preferred endpoint answers one call and is then skipped as unhealthy
- **WHEN** its fallback answers the next call
- **THEN** each call SHALL be charged at the price of the endpoint that answered it

#### Scenario: One call has no price

- **GIVEN** a loop with one call on a priced endpoint and one on an endpoint without prices
- **WHEN** the loop ends
- **THEN** it SHALL record its tokens and no `agent.loop.cost-usd`

### Requirement: Cached input is counted and priced apart

Input that the provider reports as read from its cache SHALL be charged at the endpoint's configured cached price, and at its
input price when none is configured. When any of its calls reported a cached count, zero included, the loop SHALL record their
sum in `agent.loop.tokens-cached-in`, as a part of `agent.loop.tokens-in`. When none did, it SHALL record no such fact.

#### Scenario: Cached input was reported

- **GIVEN** a loop on real NATS whose response reports 200,000 input tokens, 150,000 of them cached, and 100,000 output tokens
- **WHEN** it completes on `gemini-flash` with the shipped configuration
- **THEN** it SHALL record 200,000 tokens in, 150,000 cached tokens in, and 0.83625 USD

#### Scenario: A reported zero

- **GIVEN** a loop with one response that reports a cached count of 0 and one that carries no cached count
- **WHEN** it completes
- **THEN** all input SHALL be charged at the input price, and `agent.loop.tokens-cached-in` SHALL be 0

#### Scenario: No cached count was reported

- **GIVEN** a loop whose responses carry no cached count
- **WHEN** it completes
- **THEN** all input SHALL be charged at the input price, and `agent.loop.tokens-cached-in` SHALL be absent

#### Scenario: A wrong cached price

- **GIVEN** a cached price for a name that is no endpoint, a negative one, or one above that endpoint's input price
- **WHEN** the loop component is created
- **THEN** it SHALL refuse the configuration with a message that names the endpoint

### Requirement: Thinking tokens count as output

For an endpoint with provider `gemini`, a call's output tokens SHALL be the larger of the reported completion tokens and the
reported total less the prompt tokens. For other providers they SHALL be the reported completion tokens.

#### Scenario: Thinking is only in the total

- **GIVEN** a Gemini response, streamed or not, with 8,021 prompt, 68 completion and 8,597 total tokens
- **WHEN** it is read
- **THEN** its output SHALL be 576 tokens

#### Scenario: Another provider's total

- **GIVEN** the same counts from an `openai` endpoint
- **WHEN** the response is read
- **THEN** its output SHALL be 68 tokens

### Requirement: The call that ends a loop is counted

A model response that is applied to a loop and ends it because of its time limit or iteration limit SHALL be part of the
loop's tokens and cost.

#### Scenario: An answer after the time limit

- **GIVEN** a loop past its time limit that waits for one model response
- **WHEN** the response arrives with usage
- **THEN** the loop SHALL fail for the time limit, as before, and its tokens and cost SHALL include that response

#### Scenario: The same answer twice

- **GIVEN** a response that the loop has already applied
- **WHEN** it is delivered again
- **THEN** the loop's tokens and cost SHALL stay as they were

### Requirement: Agents do not see run cost by default

`agent.loop.cost-usd` SHALL stay in the graph for operators. Entity records that the graph tools return to a model SHALL omit
it, `agent.model.input-price` and `agent.model.output-price`, and SHALL keep every other statement, token counts included. The
agent runtime SHALL write no `work.cost.` predicate.

#### Scenario: One priced loop, read by an operator and by an agent

- **GIVEN** a loop that completed on real NATS with a cost
- **WHEN** its entity is read from storage, and through `query_entity`, `query_entities` and, as a neighbor, `query_neighbors`
- **THEN** the stored entity SHALL have `agent.loop.cost-usd` and no predicate that starts with `work.cost.`
- **AND** none of the three tool results SHALL contain the cost's name or value, and each SHALL contain the loop's token counts

#### Scenario: A model's prices

- **GIVEN** a stored model endpoint entity with its two prices
- **WHEN** an agent reads it with `query_entity`
- **THEN** the result SHALL have its provider and model name, and neither price
