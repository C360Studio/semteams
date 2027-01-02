# Tasks: sign in with a real account (#491)

Gate files this change edits (`.agents/protocol.md` § 2 *Gate files*): none.

## 1. Approval

- [x] 1.1 `proposal.md`, `design.md` (D1 to D7) and the spec delta are approved at the digest `task spec:queue` prints, and this hold is removed in the same edit.
- [x] 1.2 Merge `main` once #527 and #529 have landed, and read the lines cited in `design.md` again. Acceptance: any cite that moved is corrected in `openspec/changes/sign-in-with-openid-connect/notes/1.2.md`.

## 2. Backend

- [x] 2.1 Settings (D3): a new package `cmd/semteams/signin` loads and checks the file, and `run()` calls it before the NATS connection. Premise: `main.go:118-137`; the portfolio loader in `portfolio.go:33` is the model for strict parsing. `all_programs` and `programs` are separate fields (D5). Acceptance: one test per refusal in the spec; a grant on a program whose id is `*` or `all_programs` gives no role on all programs; `--validate` checks the file when the variable is set; the secret is in no error or log line.
- [x] 2.2 Sign-in and sessions (D2, D4) against a stand-in HTTPS provider in Go tests that signs its own tokens. Acceptance: every scenario under *Only a listed account gets a session* and *Sign-in trusts only a verified reply to this browser*, except the proxy logs, passes, including a mixed audience with our client in it, a wrong authorized party, each insecure discovery address, and each bad attempt cookie, where the test also counts zero code exchanges. `task mutate:check` reports `detection` when any one of these is removed: the state, nonce, sole-audience, authorized-party, HTTPS, cookie-signature, cookie-expiry or return-address check.
- [x] 2.3 The role table and the identity (D1, D5, D7) in `productMiddleware`, in place of `xUserIDIdentityMiddleware`. Premise: `middleware.go:105-110`; `main.go:178`. Acceptance: a test takes the known routes with their roles from a hand-written list and tries each with no session, too low a role and the right role; an unlisted path needs admin; `detection` when the default becomes read. The two stream routes, activity and the bucket watch, get the D4 deadline: with the write timeout set above 120 s and a test clock or a shortened limit, one test signs out and one expires the session, and each then reconnects and gets 401.
- [x] 2.4 Person entities (D6): a projection contract beside `builtinProjectionContracts` and a write after `StartAll`. Premise: `main.go:1033,1092`. Acceptance: an integration test restarts on the same store with a changed name and finds one entity; a second one replaces the issuer and subject pair, keeps the id and gets the same identity; no stored entity holds an issuer, subject or role; a failed write stops startup through the existing shutdown path.

## 3. UI

- [x] 3.1 A server hook checks the session for `/api/*`, and the work service filters by program and passes the caller's cookie to its backend reads; `handleFetch` passes it too, for `/admin/flows`. Premise: `hooks.server.ts:9-11,20-58`; `overlays.ts:82-99`; `service.ts` `loadContext`. The filter runs in `loadContext`, before `findRepository`, and `withContext` drops `issues` for a person without `all_programs` (`service.ts:111-127`). Acceptance: Vitest covers every scenario under *Work shows only the programs a person may read*, with a healthy and an invalid second program; removing the filter, or returning the issues, fails a test.
- [x] 3.2 The layout shows a sign-in screen and starts no store until there is a session; the top bar shows the name, a sign-out button and the sign-in-off notice; a 401 while working brings the sign-in screen back. Remove `userIdentity.svelte.ts` and its header. Premise: `+layout.svelte:26-38`; `agentApi.ts:226-240,314-334`. Acceptance: component tests, with keyboard focus moved to the sign-in button.
- [x] 3.3 Route `/auth/*` to the backend in the three Caddyfiles, filter their access log and default log (D4), and set `SEMTEAMS_SIGN_IN=off` in `taskfiles/dev.yml` and both backend compose files. Update the journeys that assert `ui-anonymous` or send `X-User-Id`. Acceptance: a script starts Caddy with each file, sends a successful, a refused and a backend-down callback with marked code and state values, and finds neither in the output; it fails with the filter removed; the four journeys in `task ui:test:e2e:ci` and `approval-boundary` pass (`tool-approval-gate` was already broken on `main`, see `notes/3.1-3.4.md`).
- [x] 3.4 One browser journey with sign-in on, against a stand-in provider in the mock server, over HTTPS with a test certificate that the backend trusts through `SSL_CERT_FILE`, so that no setting relaxes the provider checks: refused account, sign in, send a chat message, sign out. It has its own task and is not in the CI list. Acceptance: it passes locally, with the log quoted in the pull request.

## 4. Documents

- [x] 4.1 `docs/getting-started.md`: the file format, the Google registration steps, finding an account number, the roles, what one program's access does not show, the document-access limit, and the ports to keep closed. An addendum to ADR-030 replaces its "Identity is forgeable" section for HTTP and keeps it for NATS. Correct the approval route's description in `internal/agentic/dispatch/http.go` and run `task schema:generate`. Acceptance: no real address, account or person appears in any of them.

## 5. Verify, review, archive

- [x] 5.1 Run `task validate` on a clean tree, once no other run is using the host. Acceptance: it passes, with the result in the pull request.
- [x] 5.2 The `go-reviewer` and `svelte-reviewer` lanes of a cross-agent review record `Verdict: APPROVE`.
  Corrections from the review, all done:
  - Round 1: a read's limit bounds its writes too, and the activity stream stops inside a replay or a batch.
  - Round 1: the UI's server reaches the backend's session check from every development launch path.
  - Round 1: a null authorized party is refused, the return address is limited by the sealed cookie's size, the Google text on test users
    is right, and a test moves a person to another account and provider (`notes/5.2-round-1.md`).
  - Round 2: Vite prints no code or state of a sign-in reply (`notes/5.2-round-2.md`).
  - Round 3: approved at `30cfed89`. The note on `NODE_DEBUG=http` is corrected.
- [x] 5.3 In one documents-only commit, archive this change with every task ticked and the spec synced. Acceptance: `task spec:check` and `task test:spec` pass.
