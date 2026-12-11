# Design: atomic SemEngine v0.1.0-alpha.16 swap (#404)

## Context

Pins: frozen SemStreams `8b99efe9` (F below); SemEngine `v0.1.0-alpha.16`, `fc5b464e` (S below). The full import
crosswalk, symbol table and alpha.16 items are in `docs/migrations/semengine-port-ledger.md` ("Verified symbol and wire
adaptations", "Alpha.16 checkpoint", "Boot order against ADR-029"); the 21 donor units (20 to absorb; `gateway/graph-gateway` shipped by #406) and blueprint D1-D4 are in
`docs/migrations/semengine-port-manifest/README.md`. This design does not repeat them; it decides what they leave open.

- **Why atomic:** both modules in one graph force `nats.go v1.56.0`/`testcontainers-go v0.45.0`, and F
  `natsclient/test_client.go:105-110` stops compiling (ledger "First-read list", row 6). 137 `.go` files (61 non-test, 76 test) import F at `053e8361`, counted by `go/parser` import declarations.
- **Rule reconciliation today:** `registerRuleConfigService` (`cmd/semteams/main.go:293`,
  `rule_config_service.go:85-97`) registers the rule `ConfigManager` as service `rule-config`, started inside
  `StartAll` after the component manager. S documents `rules.Start(ctx, []*rule.Processor{p})` after
  `ConfigureFromServices` and before `StartAll`, "so the processor has the stored rules before its own `Start`"
  (S `docs/boot.md:196-207`), and `rules.Stop` first at teardown (`:216-226`). S's `Processor.Start` binds inputs,
  entity follower and cron (S `processor/rule/processor.go:330-355,428-438`), and the stored overlay is applied only
  by `ConfigManager.Start` (S `processor/rule/config_manager.go:100-145`), which takes exactly one processor
  (`:119-135`). Both bootstrap configs build one rule processor (`rule`).
- **Issue #404 disagrees with itself:** its Contents ("this PR keeps today's placement") versus its Tasks and the
  ledger (step 9: "Mandatory in the swap PR"). The judge ruling on #404 asks this design to reconcile it (D1).
- **Health:** S `component.HealthStatus.Status` is `HealthState` (`running`, `degraded`, `stopped`; S
  `component/discovery.go:64-86`). F agentic-loop sets `"delivery ownership lost"` (F
  `processor/agentic-loop/component.go:527-531`); dispatch, model and tools do likewise (ledger "Alpha.16"). No
  `ui/`, `cmd/` or `internal/` code matches `ownership lost` (grep at `053e8361`).
- **Failed actions:** S does not retry a failed action; the transition is saved and the action is not run again
  (S `processor/rule/docs/state-tracking.md:179-183`). F's comment that a returned error makes the engine retry
  (F `processor/rule/actions.go:2074-2076`) is not backed by a retry loop in F `processor/rule/*.go` (grep for
  `retry`/`Nak`); not probed.
- **Frozen-pin evidence:** `test/contract/semengine_port_{ledger,baseline,manifest}_test.go` and
  `scripts/generate-semengine-port-manifest.go:543-567` resolve F with `go list -m -json`, which fails once F leaves
  `go.mod`. The ledger and baseline measure F imports, which become zero by construction.
- **Carried decisions (already approved, not reopened):** rule-level `max_iterations` and `entity_watch_buckets`
  removed (#405 D3, comment on #404); `max_pending: 536870912` in the dev and E2E NATS servers (#407 D4; S
  `docs/boot.md:61-73`); `graph-gateway` reduced to `graph_queries` and `query_timeout_ms` (#406 D4).

## Goals / Non-Goals

Goals: `main` builds, boots and passes `Required` on S alone; reconciliation placement as S documents it; a reviewable
diff. Non-goals: as in `proposal.md`.

## Decisions

**D1. Stored-rule reconciliation before `StartAll` (ruled (a)) vs. keep the `rule-config` service.**
(a) After `ConfigureRulePackMutations` (`main.go:308`), get `p` with
`service.ComponentsImplementing[*rule.Processor](manager)`, call `ruleManager.Start(ctx, ps)`; on any later boot
failure call `ruleManager.Stop`; `runUntilShutdown` (`main.go:1002-1021`) stops the rule manager first, then `StopAll`,
in the same deferred function, each under a fresh bounded cleanup context. `StopAll` is still attempted when
`rules.Stop` fails and after a failed `StartAll`; errors are joined (S `docs/boot.md:196-226`). Delete `rule_config_service.go` and its tests; replace
them with the restart test in tasks 4.2. Cost: the health listing loses `health.service.rule-config`; readiness still
waits for reconciliation, now before any component starts. A config with zero or two rule processors fails boot
naming the packs (S `config_manager.go:119-135`), which is fail-closed. (b) Keep the service: smaller diff, but after
a restart a stored disabled or edited rule can fire its file-set action before reconciliation, because the processor
starts first; S does not promise this placement. Forecloses nothing S documents. **Recommend (a);** the issue's
Contents sentence is superseded and the AGENTS.md section 1 row, `.agents/rules-index.md` row and ADR-029 say so.
Adopter seam: anyone adding a second rule processor must pick the one that reloads; doing nothing fails boot loudly.

**D2. Lost delivery ownership maps to `degraded` (recommended) vs. `stopped`.** (a) `Status: HealthDegraded`,
`Healthy: false`, the cause in `LastError` (already set, F `agentic-loop/component.go:530`). (b) `stopped`: wrong,
the component still runs and S defines `stopped` as not running. One helper per absorbed processor; a unit test per
processor asserts the word and the `LastError` text. Adopter seam: none; no reader of the old words exists.

**D3. Failed `publish_agent` is not retried (recommended) vs. a handler-local retry.** (a) Record in the PR body and on
#404, per the issue's `semengine#24` instruction: unit of work = one `publish_agent` publish for one transition; what
must survive = the transition's agent request; today = logged at Error, counted, transition saved; a still-matching
rewrite runs while-true, not on_enter (S `processor/rule/evaluation.go:91,114-127`), so the publish can stay absent
indefinitely until a later qualifying exit and re-entry. (b) A bounded retry inside the handler: a local effect journal in effect, which ADR-061 and AGENTS.md
section 1 forbid ahead of `semengine#24`. **Recommend (a).** The handler returns the publish error so S counts it.

**D4. Absorb as verbatim copies, then adaptation commits (recommended) vs. adapted copies in one commit.** (a) "Copy the remaining 20 agent-runtime units byte-for-byte into their internal destinations and preserve the MIT notice; verify the copied files against their manifest digests. Exclude gateway/graph-gateway from this copy step: #406 already implemented its trimmed trajectory route. Preserve internal/gateway/trajectory and its tests, adapting only imports or symbols required by the SemEngine swap. Keep all 21 donor units in the frozen provenance record. Follow the copy commit with separate adaptation commits."
(judge ruling https://github.com/C360Studio/semteams/pull/454#issuecomment-7601019659; manifest.json:338-349 classes
that unit `replace-with-trimmed-implementation`, shipped as `internal/gateway/trajectory/component.go:1-29`.) Later
commits rewire imports and adapt symbols per ledger row, one concern per commit. The reviewer reads `git diff <copy-commit>..HEAD -- internal/` for adaptations.
The intermediate commits do not build; only the PR head must. (b) One commit: same end state, unreviewable.
**Recommend (a).**

**D5. Frozen-pin evidence after the swap.** (a, ruled) The manifest test and generator resolve F with
`go mod download -json <module>@<version>` (works outside the module graph; checks the pinned `h1:` sum), so the
`runtime-composition` provenance scenario keeps holding. The ledger and baseline measurement tests are retired; their
documents stay as frozen records with a header naming this PR. A guard test fails, naming the file, on a Go import
declaration of `github.com/c360studio/semstreams` or a subpackage, or a `go.mod` dependency directive reintroducing
that module. It reads imports with `go/parser` (`ImportsOnly`) over every `.go` file, test and build-tagged files
included, and `go.mod` through `go mod edit -json` (no new dependency). Provenance
constants, comments and fixture strings stay allowed, with no exemption list (mutation: add a real import, expect
detection). (b) Keep all as is:
CI fails. (c) Delete all frozen evidence: loses provenance of MIT-licensed copies. Adopter seam: a reintroduced F import
fails `task test` with the offending file named.

**D6. Rulings during implementation** (judge, https://github.com/C360Studio/semteams/pull/454#issuecomment-7604527433).
Q1: carried tests cite existing behavioural Requirements by group, else the framework-adoption scenario "Carried donor
runtime preserves its tested behavior", with a carried-from note. Q2: donor function-length warnings get line-scoped
disables naming the pin. Q3: framework-adoption is modified, not left stale. Q4: S reconcile keeps other sources'
statements (S `processor/graph-ingest/entity_writes.go:404-419`), so the lesson curator writes the lifecycle group under
the birth source `ops-emit-lesson` in one reconcile (`internal/agentic/tools/lesson_promotion.go:17-20,172-209`).

## Risks / Trade-offs

- One very large PR: mitigated by D4 and by the reviewer lanes (`go-reviewer`; `svelte-reviewer` for config/UI drift).
- Handler fidelity of `publish_agent` (stamps through `Outputs.AddTriple`) is unverified until written; tasks 3.2
  tests it against the frozen executor's recorded outputs, not assumptions.
- E2E and integration runs share Docker with SemEngine verification on this host; run them serialized.

## Migration Plan

Fresh storage only (`docker compose down -v`), stated in the PR body. Rollback: revert the squash commit.

## Open Questions

None open. Q1 (D1) and Q2 (D5) were ruled by a judge under hold-my-beer (codex, gpt-6-astra, medium):
https://github.com/C360Studio/semteams/pull/454#issuecomment-7600892602. Q1 chose D1(a) with the cleanup rules
above; Q2 chose D5(a) with the guard wording above. That ruling is not proposal approval.
