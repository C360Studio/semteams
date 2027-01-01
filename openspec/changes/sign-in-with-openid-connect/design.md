# Design: sign in with a real account (#491)

## Context

SemTeams read at `70599910`, SemEngine at the pin `v0.1.0-beta.1`.

- **Identity is a claim.** `cmd/semteams/middleware.go:13-18` says so; `:40-48` copies `X-User-Id` into the request context.
  The UI fills it from `localStorage` (`ui/src/lib/stores/userIdentity.svelte.ts:11-12`, `ui/src/lib/services/agentApi.ts:238,332`).
- **The context value wins.** Chat, approval and chain decisions call `IdentityFromRequest`, which prefers it to the body
  (`internal/agentic/dispatch/identity.go:52-60`; `http.go:162,803`; `chainpause/http.go:129`). Setting it is enough.
- **One seam covers the main port.** `UseHTTPMiddleware` wraps every route, startup routes included, and must run before
  `StartAll` (`service/service_manager_http.go:34-58`). The metrics and debug ports have their own listeners.
- **The browser reaches two servers.** Caddy sends some paths to the backend and the rest to SvelteKit (`ui/Caddyfile:12-46`).
  SvelteKit reads the backend itself, with no identity (`ui/src/lib/server/work/overlays.ts:82-99`).
- **Only Work knows programs,** from the portfolio file (`cmd/semteams/portfolio/portfolio.go:33`). Runs and graph reads carry none.
- **Stored configuration wins over the file** after the first boot, so a list in the flow config could keep someone who was removed.
- **A run belongs to its starter:** continue and cancel compare the exact user (`dispatch/loop_admission.go:303,313`).
- **Nothing writes the person entity yet.** The boot-time mutation client takes a list of contracts (`main.go:1033`).
- **Live streams end only when the request does:** both run until their context ends (`http_activity.go:505-517`;
  `service/message_logger_kv_watch.go:137`). The 120 s write timeout is only a default (`service/service_manager_config.go:43,104-114`).
- **Work errors carry details:** an invalid portfolio returns its issues, with names (`ui/src/lib/server/work/service.ts:111-127`).
- **Google,** read 2027-01-01: `sub` is the key and email is not; a redirect address needs HTTPS and a public domain ending,
  no raw IP, `localhost` exempt (support.google.com/cloud/answer/15549257). Its discovery document lists PKCE `S256`.

**Framework alignment:** SemEngine ships the middleware seam and leaves authentication to products (its ADR-030), so this is product-shell
code. It adds no tool, rule action, bucket or stream; the person contract uses SemEngine's mutation client. **Overlap:** #527 edits
`ChatBar.svelte` and dispatch; #529 writes `run.issue.ref`. Both merge first; here dispatch gets one corrected API description.

## Goals / Non-Goals

Goal: a verified person is behind every request that reads or changes something. Non-goals are in the proposal.

## Decisions

### D1. Where sign-in runs
- **A (recommended): in the backend.** Its middleware serves the four `/auth/` routes (login, callback, logout, session) and checks the
  cookie on every other route. SvelteKit asks `/auth/session`. Cost: one more local call per `/api/*` request, and Work is
  unavailable when the backend is down, fixtures included. Page shells stay open: they hold no data.
- **B: in SvelteKit,** with the backend checking a signed cookie: two verifiers and a shared key. **C: a sign-in proxy** (oauth2-proxy):
  little code, but another service, and the backend would still trust a header.
- **Adopter seam:** a new backend route needs no auth code; a new SvelteKit `/api/*` route is covered by the server hook.

### D2. Protocol code
- **A (recommended): `coreos/go-oidc/v3` and `golang.org/x/oauth2`.** They do discovery, keys, signature and expiry. Their audience check
  passes when our client is one of several, so we add ours: the configured issuer, a nonempty subject, our client as the only
  audience, `azp` equal to it when present, and the nonce. The issuer and its authorization, token and key addresses must be
  HTTPS, `localhost` included. Discovery runs at the first sign-in, so SemTeams starts without internet.
- **B: write it ourselves:** security code to maintain. **Adopter seam:** another provider is only new settings; no code names Google.

### D3. Settings
- **A (recommended): one variable, `SEMTEAMS_SIGN_IN`,** set to a file path or `off`. The file holds the public address, issuer,
  client ID and people; the secret is only in `SEMTEAMS_OIDC_CLIENT_SECRET`. Unset, unreadable, an unknown field, a duplicate
  person or account, a person from another issuer, an unknown role or program, a non-HTTPS issuer, or a non-HTTPS public
  address other than `localhost` stops startup.
- **B: in the flow config.** It would sit in a public repository, and the stored copy would win over the file. **C: sign-in off when
  unset.** Nothing breaks, but a forgotten setting leaves the deployment open.
- **Adopter seam:** anyone who starts the binary must now set the variable. Our task files and compose files set `off`.

### D4. Sessions
- **A (recommended): a random token in a cookie, and a table in memory.** It lasts 24 hours. Sign-out is a `POST` and removes the
  session at once. Live streams get a deadline: session expiry or 120 s after admission, whichever is earlier. The browser
  reconnects, and that is a new session check.
- **Before sign-in,** each attempt gets a new state, nonce and PKCE `S256` verifier in its own cookie, signed with a key made at startup,
  with a 10-minute expiry that the server checks. The callback always clears it, and refuses one that is missing, changed, expired
  or mismatched. Strangers fill no memory. A second tab replaces the first attempt, which must start again.
- Both cookies are `HttpOnly`, `SameSite=Lax`, for this host only, and `Secure` on HTTPS. Go's `http.CrossOriginProtection` refuses
  changes sent from other sites. The return address must be a path on this site.
- **Proxy logs:** the three Caddyfiles drop `code`, `state` and the referring page from the access log and Caddy's default log. Caddy's
  documents do not say where a proxy error is logged, so a test reads all output with the backend down.
- **B: a signed session cookie with no table.** It survives a restart, but cannot be revoked. **Adopter seam:** A allows one backend process.

### D5. Roles
- **A (recommended): a role per program, and a separate `all_programs` role.** They are different fields in the file and the session
  answer, so a program whose id is `*` grants only itself. Each role includes the one below it. Backend routes need the
  `all_programs` role, from one table: **read** for loops, activity, trajectories, graph queries, component listings and message
  entries; **write** for chat, approvals and chain decisions; **admin** for anything else. `/health`, `/healthz` and `/readyz`
  stay open, for container checks and the UI's status light.
- **Work** removes hidden programs before any lookup, so a hidden repository answers as an unknown one. A portfolio problem gives a
  person without `all_programs` only its code and a general message; the details go to the server log.
- **B: one role for everyone.** #491 asks for programs. **C: run routes open to any reader.** One program's runs would show to another's.
- **Limits:** `write` on one program does nothing until native tasks. A one-program reader sees run overlays on Work as *unknown*, with
  the reason. `permissions` in the dispatch config still applies after this check.
- **Adopter seam:** a new route nobody adds to the table is admin-only. A test lists the known routes.

### D6. The person
- **A (recommended): the operator's short id names the entity,** `{org}.{platform}.semteams.work.person.{id}`, and that full ID is
  recorded on runs and approvals. Each person has one explicit issuer and subject pair. To switch provider, replace the pair and
  keep the id. After `StartAll`, startup writes each listed person: title, authority `native`, kind `semteams`. Roles come only
  from the file. A failed write stops startup and names the person.
- **B: an ID made from issuer and subject.** No id to choose, but unreadable, and a new provider makes a second person. **C: write at
  first sign-in.** No startup step, but nobody could assign work to a listed person who has not signed in yet.
- **Left out:** the GitHub login and its alias. Nothing reads them, and writing one first does not reserve it: SemEngine refuses a
  lookup when two entities hold an alias. The first step that observes GitHub people adds them.
- **Adopter seam:** an assignment uses this ID. Removing someone from the file ends access and keeps the entity.

### D7. Sign-in off
- **A (recommended): the same path with one built-in person,** `local-operator`, admin on all programs, and a notice in the UI. Any
  `X-User-Id` is still dropped. **B: keep today's header when off:** tests stay as they are, but two identity paths remain.

## Risks / Trade-offs

Everything depends on one table and one middleware. Agents can read a person's name, so it can reach the model provider.

## Migration Plan

Set `SEMTEAMS_SIGN_IN` before starting the new version. Rollback is the previous version; the person entities stay, unused.

## Open Questions

None changes the spec or tasks. OQ1 to OQ3 are values for the owner's file. Put no secret or account number in a pull request.

- **OQ1 (owner): which address serves sign-in?** (a) A private-network name with HTTPS, such as Tailscale's `*.ts.net`; (b) your own domain,
  reachable from the internet; (c) `localhost`, for one person. **Recommended: (a).** `.local` names and bare IPs fail with Google.
- **OQ2 (owner): the Google registration.** A web client with the redirect `<address>/auth/callback` and only the `openid` scope.
  Audience: (a) External, any Google account; (b) Internal, one Workspace organization. **Recommended: (a),** because the list decides
  who gets in. Put the secret in the machine's environment yourself.
- **OQ3 (owner): who is on the list, with which role?** (a) Both operators on all programs, you as admin and the other with
  write; (b) the other operator with read. **Recommended: (a),** since both use Runs and Chat and must see spend.
- **OQ4 (owner): a real Google sign-in before merge?** (a) Merge on tests with a stand-in provider and try Google when you deploy; (b) wait
  for OQ1 and OQ2. **Recommended: (a):** nothing is on until you set the file. Needed before merge, not before approval.
