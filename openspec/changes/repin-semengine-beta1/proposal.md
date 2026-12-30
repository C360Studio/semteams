# Re-pin SemEngine from v0.1.0-alpha.16 to v0.1.0-beta.1

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:99f0bc28feef

Track: design. The change touches the boot path (the rule manager, a new service that starts with the program) and a
delivery-acknowledgement check, and it edits agent instruction files. It modifies one Requirement in
`framework-adoption` and adds none. Its tasks change no file on the protocol's gate-file list
(`.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`): the workflows read
the Go version from `go.mod`. #493 calls `AGENTS.md` a gate file; a
[judge ruled](https://github.com/C360Studio/semteams/pull/510#issuecomment-8227054139) that its pin edit
needs no gate approval, only the cross-agent code review.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- This version starts on a fresh NATS only. Upgrading a v0.4.0 deployment in place is not supported, and we ship no
  migration and no steps for one ([owner ruling](https://github.com/C360Studio/semteams/pull/510#issuecomment-8227224512)).
- The notes in the shipped settings files (when each model price was checked, why a model was chosen) move to a section
  the engine sets aside for our own data, because it now refuses them where they are. Prices and model choices stay
  the same.
- When NATS gives up on a message after its last retry, the program now logs an error and counts it. Today nothing
  says so. We keep this on.
- If someone configures an agent input to acknowledge messages in a way that can lose unfinished work, the program
  refuses to start, on every agent input. The engine checks most inputs; we add the check to the ones it does not see.

## Why

SemTeams is ten releases behind its engine, and SemEngine names beta.1 as its stable line. The rest of milestone 12
(#494 workload qualification, then #507, #467, #480 and #475) builds on this pin. The issue's list of breaking changes came from release
notes; a throwaway build and test run against beta.1 replaced it with what actually breaks (`design.md` § Context).

## What changes

- `go.mod`: SemEngine `v0.1.0-beta.1` and Go 1.27.5; the three Dockerfiles' Go version follows.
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
