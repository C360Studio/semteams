# Re-pin SemEngine from v0.1.0-alpha.16 to v0.1.0-beta.1

Approved-by: Coby Leuschke (2026-12-30) sha256:cbfa624731b8
Judged-by:

Track: design. The change touches the boot path (the rule manager, a new service that starts with the program) and a
delivery-acknowledgement check, and it edits agent instruction files. It modifies one Requirement each in
`framework-adoption` and `repository-governance` and adds none. **It edits one gate file, `.github/workflows/ci.yml`:**
the two lines that install Task (`:38`, `:132`). So the owner approves this proposal, not a judge, and gives
`gate-change-approved` at the live head after review. An earlier version said no gate file was touched; CI proved it wrong.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- This version starts on a fresh NATS only. Upgrading a v0.4.0 deployment in place is not supported, and we ship no
  migration and no steps for one ([owner ruling](https://github.com/C360Studio/semteams/pull/510#issuecomment-8227224512)).
- The notes in the shipped settings files (when each model price was checked, why a model was chosen) move to a section
  the engine sets aside for our own data, because it now refuses them where they are. Prices and model choices stay
  the same.
- When NATS gives up on a message after its last retry, the program now logs an error and counts it. Today nothing
  says so. We keep this on.
- Everyone who works on this repository upgrades Task, the command runner, from 3.51.1 to 3.55.0
  ([owner ruling](https://github.com/C360Studio/semteams/pull/510#issuecomment-8233669155): upgrade it). Until they do,
  `task doctor` reports the mismatch. With Homebrew it is one command today, `brew upgrade go-task`.
- If someone configures an agent input to acknowledge messages in a way that can lose unfinished work, the program
  refuses to start, on every agent input. The engine checks most inputs; we add the check to the ones it does not see.

## Why

SemTeams is ten releases behind its engine, and SemEngine names beta.1 as its stable line. The rest of milestone 12
(#494, then #507, #467, #480 and #475) builds on this pin. `design.md` § Context lists what actually breaks. Beta.1
needs Go 1.27.5, and CI builds Task with that Go: Task 3.51.1 does not compile on it, so CI fails before any check runs.

## What changes

- `go.mod`: SemEngine `v0.1.0-beta.1` and Go 1.27.5; the three Dockerfiles' Go version follows.
- Task 3.55.0 in `ci.yml`, `.task-version`, two devcontainers, `README.md` and the `repository-governance` spec.
- The rule manager names its rule pack; both bootstrap configs lose their undeclared keys.
- Tests that used a removed engine method, and one that would keep passing for the wrong reason, are corrected.
- The generated `graph-gateway` schema and OpenAPI file gain two optional size limits.
- Current-state documents and agent instructions name beta.1; the release page says it needs a fresh NATS.
- `notes/upgrade-walk.md` marks each item of SemEngine's upgrade page "applies" or "does not apply", with the reason.

## Non-goals

- Qualifying the assembled workload: Playwright journeys, a paid real-LLM run (#494).
- Upgrading a v0.4.0 deployment in place (owner ruling above).
- Renamed metrics in dashboards and log text (#475, #480); vocabulary convergence (#427); bounded boot (#467).
- Upgrading the NATS server image, or changing what survives a power cut.

Closes #493 (PR #510).
