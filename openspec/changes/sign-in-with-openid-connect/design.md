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
- **Only Work knows programs.** They are in the portfolio file (`cmd/semteams/portfolio/portfolio.go:33`). Loops, runs and
  graph reads carry none.
- **Stored configuration wins over the file** after the first boot (`main.go`, `composeRuntime` step 7), so an access list in
  the flow config could keep someone whom the operator removed.
- **A run belongs to its starter:** continue and cancel compare the exact user (`dispatch/loop_admission.go:303,313`).
- **The person entity is declared, and nothing writes it** (`openspec/specs/work-vocabulary/spec.md`). The boot-time mutation
  client takes a list of contracts (`main.go:1033`).
- **Long reads end by themselves:** the server's write timeout is 120 s by default (`service/service_manager_config.go:43`).
- **Google,** read 2027-01-01: `sub` is the key and email is not; a redirect address needs HTTPS and a public domain ending,
  no raw IP, `localhost` exempt (support.google.com/cloud/answer/15549257). Its discovery document lists PKCE `S256`.

**Framework alignment:** SemEngine ships the middleware seam and leaves authentication to products (its ADR-030, ADR-115), so this
is product-shell code. It adds no tool, rule action, bucket or stream; the person contract is new product data on SemEngine's
mutation client. **Overlap:** #527 edits `ChatBar.svelte` and `internal/agentic/dispatch`; #529 writes `run.issue.ref`. Both
merge first. This change touches dispatch only to correct one API description.

## Goals / Non-Goals

Goal: every request that reads or changes something has a verified person behind it. Non-goals are in the proposal.

## Decisions

### D1. Where sign-in runs
- **A (recommended): in the backend.** Its middleware serves `/auth/login`, `/auth/callback`, `/auth/logout` and
  `/auth/session`, and checks the cookie on every other route. SvelteKit asks `/auth/session`. One verifier. Cost: each
  `/api/*` request makes one more local call, and Work is unavailable when the backend is down, fixtures included. Page
  shells stay open: they hold no data, and the container check loads `/`.
- **B: in SvelteKit,** with the backend checking a signed cookie: two verifiers and a shared key.
- **C: a sign-in proxy** (oauth2-proxy). Little code, but another service, and the backend would still trust a header.
- **Adopter seam:** a new backend route needs no auth code; a new SvelteKit `/api/*` route is covered by the server hook.

### D2. Protocol code
- **A (recommended): `coreos/go-oidc/v3` and `golang.org/x/oauth2`.** They do discovery, key rotation and token checks. We add
  state, nonce and PKCE `S256`. The only accepted audience is our client ID. Discovery happens at the first sign-in and is
  retried, so SemTeams starts without internet. **B: write it ourselves:** no dependency, but security code to maintain.
- **Adopter seam:** another provider is a new issuer, client ID and secret. The code never names Google.

### D3. Settings
- **A (recommended): one variable, `SEMTEAMS_SIGN_IN`,** set to a file path or `off`. The file holds the public address, issuer,
  client ID and people; the secret is only in `SEMTEAMS_OIDC_CLIENT_SECRET`. Unset, unreadable, an unknown field, a duplicate
  person or account, an unknown role or program, or a non-HTTPS address other than `localhost` stops startup.
- **B: in the flow config.** It would sit in a public repository and in the stored copy that wins over the file.
- **C: sign-in off when unset.** Nothing breaks, but a forgotten setting leaves the deployment open.
- **Adopter seam:** anyone who starts the binary must now set the variable. Our task files and compose files set `off`.

### D4. Sessions
- **A (recommended): a random token in a cookie, and a table in memory.** It lasts 24 hours. The cookie is `HttpOnly`, `SameSite=Lax`, and
  `Secure` on HTTPS. Sign-out removes the session at once; an open live stream ends within its 120 s limit. Before sign-in,
  state, nonce and verifier are in a 10-minute cookie, so strangers cannot fill memory.
- **B: a signed cookie with no table.** It survives a restart, but cannot be revoked, and needs a key.
- Go's `http.CrossOriginProtection` refuses changes sent from other sites. The return address must be a path on this site.
- **Adopter seam:** one backend process only. A second one needs B or a shared store.

### D5. Roles
- **A (recommended): a role per program, or `*` for all.** Each role includes the one below it. Backend routes need the role on `*`, from one
  table: **read** for loops, activity, trajectories, graph queries, component listings and message entries; **write** for chat, approvals
  and chain decisions; **admin** for anything not in the table. `/health`, `/healthz` and `/readyz` stay open. `/api/work/*`
  filters by program, and answers a hidden repository as an unknown one.
- **B: one role for the whole deployment.** Simpler, but #491 asks for programs.
- **C: run routes open to any program's reader.** That shows one program's runs to another's readers.
- **Limits:** no write is per program yet, so `write` on one program does nothing until native tasks. A one-program reader
  sees run overlays on Work as *unknown*, with the reason. `permissions` in the dispatch config keeps working after this check.
- **Adopter seam:** a new route nobody adds to the table is admin-only. It fails closed, and a test lists the known routes.

### D6. The person
- **A (recommended): the operator's short id names the entity,** `{org}.{platform}.semteams.work.person.{id}`, and that full ID
  is the identity recorded on runs and approvals. The file lists the issuer and subject pairs that mean this person, so a new
  provider keeps the same person. After `StartAll`, startup writes each listed person: title, authority `native`, kind
  `semteams`, and `github:<login>` as an alias when given. A failed write stops startup and names the person.
- **B: an ID made from issuer and subject.** No id to choose, but it is unreadable and a new provider makes a second person.
- **C: write at first sign-in.** No startup step, but an observed GitHub person could take the alias first, which SemEngine
  then refuses as ambiguous.
- **Adopter seam:** an assignment uses this ID. Removing someone from the file ends access and keeps the entity.

### D7. Sign-in off
- **A (recommended): the same path with one built-in person,** `local-operator`, admin on `*`, and a notice in the UI. Any
  `X-User-Id` is still dropped. **B: keep today's header when off:** tests stay as they are, but two identity paths remain.

## Risks / Trade-offs

- **Everything depends on one table and one middleware.** The tests list every known route with its role and try each without a session.
- **Agents can read a person's name and GitHub login,** as they read any entity, so both can reach the model provider.
- **`/health` stays open** and names services; container checks and the UI's status light need it.

## Migration Plan

Set `SEMTEAMS_SIGN_IN` before starting the new version. Older runs keep `ui-anonymous` and cannot be continued or cancelled from chat.
Rollback is the previous version; the person entities it leaves behind are unused.

## Open Questions

None changes the spec or tasks. OQ1 to OQ3 are values for the owner's file. Put no secret or account number in a pull request.

- **OQ1 (owner): which address serves sign-in?** (a) A private-network name with HTTPS, such as Tailscale's `*.ts.net`, where
  only your devices connect; (b) your own domain with HTTPS, reachable from the internet; (c) `localhost`, for one person at
  the machine. **Recommended: (a).** `.local` names and bare IP addresses do not work with Google.
- **OQ2 (owner): the Google registration.** Create a web client with the redirect `<address>/auth/callback` and only the
  `openid` scope, since names come from your file. Audience: (a) External, any Google account, or (b) Internal, one Workspace organization.
  **Recommended: (a),** because the list decides who gets in. Put the secret in the machine's environment yourself.
- **OQ3 (owner): who is on the list, with which role?** (a) Both operators on all programs, you as admin and the other with
  write; (b) the other operator with read. **Recommended: (a),** since both use Runs and Chat and must see spend.
- **OQ4 (owner): a real Google sign-in before merge?** (a) Merge on tests against a stand-in provider, and try Google when you
  deploy; (b) wait for OQ1 and OQ2 first. **Recommended: (a):** nothing is switched on until you set the file.
