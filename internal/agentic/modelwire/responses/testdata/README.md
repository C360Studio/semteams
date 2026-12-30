# Responses wire-format fixtures

This directory holds golden JSON fixtures captured from live OpenAI
`/v1/responses` calls. They back the round-trip parity tests in
`types_test.go` and `client_test.go` so wire-shape regressions get
caught at unit-test speed without paying for an API call each run.

## Fixture inventory (target)

`types_test.go::TestResponses_GoldenFixture_Parity` round-trips every
`.json` file here. `TestOpenAIResponses_CaptureFixtures` in
`internal/agentic/model/openai_responses_live_test.go` records them.

Target fixtures (filenames stable):

- `request_simple_text.json` — minimal request with a single
  user message.
- `request_function_call_round.json` — request echoing a prior
  function_call + function_call_output + reasoning items.
- `response_simple_text.json` — minimal response with a single
  message output item.
- `response_function_call_with_reasoning.json` — response with
  reasoning item + function_call item (tool flow).
- `response_completed_text.json` — full response with usage +
  reasoning details.

## Capture protocol

Capture is opt-in and makes paid API calls. With `OPENAI_API_KEY` set, run:

```
CAPTURE_FIXTURES=1 CAPTURE_OVERWRITE=1 \
    go test -tags live_llm -run TestOpenAIResponses_CaptureFixtures \
    ./internal/agentic/model/...
```

- Without `CAPTURE_FIXTURES=1` the test is skipped.
- Without `CAPTURE_OVERWRITE=1` the test fails before any API call if this
  directory already holds a `.json` file, and changes nothing. The fixtures
  are captured as one set, so there is no way to fill in only a missing file.

The test calls one model: `gpt-5.5`, or the one named in
`OPENAI_RESPONSES_REASONING_MODEL`. It writes the four fixtures committed
here; `response_completed_text.json` is not captured yet.

## Provenance

The recorder writes the typed `responses.Request` and `responses.Response`
values as compact JSON, not the raw HTTP bodies. It records no capture
metadata; use `git log` on a fixture to find when it was captured.
