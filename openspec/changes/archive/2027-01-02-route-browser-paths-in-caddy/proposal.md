# Send every backend request of the page through the proxy files

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:13706dc00945

Track: design. The change adds one Requirement to `runtime-composition`. It touches no gate file (protocol § 2
*Gate files*: `.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`), and
`tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Behind the production-like proxy, Runs now shows the state of a run, the form that answers a waiting run, its timeline
  and its trace. Today those requests reach the wrong server.
- The message log becomes readable through that proxy. It holds the text of prompts, answers and tool results. With
  sign-in on, a person needs the read role on all programs, the same role that already shows runs. With sign-in off,
  anyone who can open the page can read it, as they can already read runs and use chat.
- Only the list of messages that the page asks for is opened. The log's other addresses, one of which can read any
  stored bucket, stay closed at the proxy. They already need the admin role when sign-in is on.
- A test in the normal UI run fails when the page asks for a backend address that one of the three proxy files does not
  send to the backend. It reads the files as text and starts no proxy, so it costs no Docker time. An address it does not
  know fails too, until somebody routes it or lists it as not a backend address.

## Why

An operator who serves SemTeams through `ui/Caddyfile`, the file the first deployment (#492) would copy, sees no form on
a run that waits for an answer or an approval, so the run hangs. Checked on 2027-01-02 with a real Caddy and stand-in
servers: `/graph/triples`, `/trajectory-gateway/*`, `/graphql` and `/message-logger/entries` all reach the UI server behind
`ui/Caddyfile`, and the last one does behind `ui/Caddyfile.dev`.

## What changes

- `ui/Caddyfile`: routes for the four paths. `ui/Caddyfile.dev`: a route for the message list.
- A Vitest test, `ui/src/tests/caddyRoutes.test.ts`, over the three Caddyfiles and the browser code.
- `docs/getting-started.md`: what the message log shows, and to whom, with sign-in on and off.

## Non-goals

- Any change to roles, sign-in or backend routes. The proxy adds no check of its own: the backend checks every request.
- One shared route file for the three Caddyfiles (design D2).
- `ui/Caddyfile.e2e`, which already routes all four paths; its wider message-log route serves the browser tests only.
- The Vite server without a proxy (`task dev`), which sends only the sign-in paths to the backend.
- Removing UI modules that nothing imports and that call addresses no backend serves.

Closes #534 (PR #536).
