# Design: an operator retry continues in a run that can complete (#465)

## Context

- Retry publishes a `TaskMessage` with no `RunID`, `ParentLoopID` or lineage
  (`cmd/semteams/chainpause/decision_handler.go:230-248`). The handler resolves the run only from
  `agent.run.entity-id` and rejects a loop that lacks it (`:158-165`). Lineage-only autoresearch roles therefore cannot
  be retried at all.
- Research: `research/01` mints the run keyed by the coordinator loop (`run_scope: new`;
  `internal/agentic/rulefamily/publish_agent.go:300-301`, origin = that coordinator). `research/02` fans gathers out
  with plan lineage, `03a` records each completed subtopic on `agent.lineage.plan-loop-entity-id`, and `03b` synthesizes
  from that plan. So a gather retried on its own cannot join a plan in the new run. A failure stamps
  `agent.run.outcome=failed` (`research/09`) and `agent-run/04` moves the run to `failed`.
- Autoresearch: `autoresearch/01` mints the run from the coordinator and spawns the baseline. Propose, synthesize and
  reviewer descend from the run entity (`05`) and carry `agent.lineage.run-loop-entity-id`, not `RunID` (`13`). `08`
  stamps approval on that run. `14` forwards approval to the origin only when the origin is the loop the run is keyed by,
  and `15` answers only from a coordinator whose decision was `autoresearch`.
- `failed` is terminal (`internal/agentic/agentrun/agentrun.go:58-65`). SemEngine refuses transitions out of a terminal
  phase (`pkg/lifecycle/manager.go:572-575`, `:793-796` at `v0.1.0-alpha.16`).
- `agentrun.Mint` (`agentrun.go:299`) is idempotent for the same key and origin and does not check phase.
  `agent.run.parent-entity-id` (`agentrun.go:86`) links runs. `agent-run/02` moves `dispatched→executing` on
  `agent.run.handoff`. A task carrying `LoopID` creates a loop with that ID (`internal/agentic/loop/handlers.go:931-951`).
  Lineage travels in `Metadata[agent.related_loops]` (`publish_agent.go:476-497`). The baseline and measurement tools
  write run state only to the run named by `related_loops["autoresearch-run"]`
  (`cmd/semteams/tools/emitautoresearchbaseline/executor.go:126-133,158-168`;
  `emitautoresearchmeasurement/executor.go:277-286`), not to `RunID`.
- Delivery resolves the route from `RunID`, then walks `ParentLoopID` (`internal/agentic/dispatch/terminal_settlement.go:463-551`).
- No UI posts `chain-pause/decide`.

## Goals / Non-Goals

Goals: each live retry path ends in a run that reaches `completed`, with its answer on the original channel. A failed
setup or a repeated decision publishes nothing into a started or finished run. Non-goals: as in `proposal.md`.

## Decisions

Every decision below follows the Round-limit read (§ 3), which supersedes earlier rounds.

### D1. Where the retry starts and which run it belongs to

- **A. A self-origin linked run, started at the pack's first step (recommended).** The handler checks that the failed
  loop L has one live retryable role, has `agent.loop.outcome` in `[failed, truncated]`, and has one run or lineage
  anchor F. It walks `agent.run.parent-entity-id` (at most 32 hops) to the root run, whose single same-authority origin
  must be a coordinator C that decided the matching pack. Otherwise it returns HTTP 400. The retry ID R is a UUIDv5 of
  L. The handler mints `run(R)` with origin `loop(R)`, writes `agent.run.parent-entity-id = run(F)`, and publishes the
  first step with `LoopID = RunID = R` and `ParentLoopID = C`. Only after the publish does it stamp
  `agent.run.handoff = C`. Research starts at `researcher-research-plan`, which reads C's decision. Autoresearch starts
  at `autoresearch-baseline`: C is the prompt's read target, and R is its `autoresearch-run` lineage and `run_loop_id`,
  so cap and baseline land on `run(R)` and `02`/`05` act there. A contract test checks each first step against its
  pack's `01` rule and checks which of C or R each resolved ID takes. Cost: autoresearch spends its budget again.
- **B. Origin = C (rounds 1–3), resume at the failed role, re-use F, or park.** These do not converge (read § 2).

Adopter seam: a future live pack must register its retry entry, or retries of its roles fail closed. A run with
`agent.run.parent-entity-id` is an operator retry of its parent.

### D2. Answer on the original channel

- **A (recommended).** Research needs no rule change: its coordinators walk R → C (`terminal_settlement.go:463-551`).
  Autoresearch keeps `14`/`16`/`18` unchanged, because `run(R)` meets their same-instance origin guard and they stamp
  replies on `loop(R)`. The new rules `15b`/`17b`/`19b` on the self-rooted retry baseline spawn the coordinator with
  `run_scope: new`. That coordinator delivers the answer, a mid-run clarification or a second failure report on C's
  channel. A `framework-adoption` MODIFIED delta keeps the single-origin invariant and adds a linked-retry scenario.
- **B. `14b`/`16b`/`18b` forwarding to C.** This collides with replies already on C and cannot verify the parent's
  origin (read § 2).

### D3. Failed setup and repeated decisions

- **A (recommended).** Invalid input returns HTTP 400. A `Mint` or parent-link error returns an error, and nothing is
  published in either case. On a repeat, `Mint` returns `run(R)`, and the handler returns HTTP 409 unless the phase is
  `dispatched`. In `dispatched` it publishes only if `loop(R)` is absent, and otherwise only re-stamps the handoff.
- **B. A random key per decision.** Every repeated POST would spawn another run.

### D4. Proof per path

Mock-LLM E2E probes, for planner (extend `qualify-run-failed-retry.spec.ts`), gather and autoresearch, assert the
parent link, that the retry run completes, that F stays `failed`, and that the answer `user.response.*` reaches the
original channel, told apart from the failure message (the `/message-logger` check). A rule-rig test covers a failed
baseline and a lineage-only failure: state lands on R and a swap to C is detected. It also covers a retried propose's
clarification, a re-failed retry, and the rejection of parent-link-only, `origin=C` and non-self-rooted runs. Unit
tests cover the 400/409 matrix.

## Risks / Trade-offs

- Two runs for one request; the UI does not render the link yet.
- A repeat POST in the graph-write window after a publish may republish; `CreateLoopWithID` attaches to the live loop
  or refuses it (`handlers.go:933-941`), so no second loop is created.

## Migration Plan

No stored-state change; applies to retries issued after deploy.

## Open Questions

1. Owner ruling at the new digest: approve the self-origin design for the full scope (recommended), or cut scope.

## Round-limit read

- **Provenance & 120-line cap:** Outside architect read by `antigravity` (`gemini-4-carbon`, `high`); implementer `claude` (`claude-opus-5-5`, `medium`); judge `codex` (`gpt-6.3-astra`, `high`). Read `semteams` `e91d6262` (base `6d0c7a11`), `semengine` `v0.1.0-alpha.16` (`fc5b464e`), and frozen donor provenance `semstreams` `8b99efe9`. Leaving lines 1–106 untouched under the 120-line cap required single-line bullets here.
- **1. Shared mechanism (Yes):** Judge Nos 1–3 (`#469` comments `7660833065`, `7660919931`, `7660982100`) all arise from splitting retry run `R`'s instance from `agent.run.origin-entity-id` (`C`) while replicating `01` spawns in Go (`cmd/semteams/chainpause/decision_handler.go:200-258`), breaking `run.instance == origin.instance` from `run_scope: "new"` (`internal/agentic/rulefamily/publish_agent.go:242-246,299-314,354-370`; `configs/rules/research/01-coordinator-research-spawn.json:26-42`; `configs/rules/autoresearch/01-coordinator-autoresearch-spawn.json:26-46`). That split caused No 1 (missing plan/origin), No 2 (`cmd/semteams/tools/emitautoresearchbaseline/executor.go:126-133,158-168` and `emitautoresearchmeasurement/executor.go:276-286` writing via `related_loops["autoresearch-run"]` to `C`), and No 3 (`configs/rules/autoresearch/16-clarification-result-to-origin.json:30-34` and `18-failed-result-to-origin.json:30-34` rejecting `origin != loop(R)` against `openspec/specs/framework-adoption/spec.md:52-74`).
- **2. Is it needed? (Linked run + first-step restart: Yes; `origin=C` forwarding: No, does not converge):** A new linked run `R` and first-step restart ARE required because `failed` is terminal (`internal/agentic/agentrun/agentrun.go:58-66`; SemEngine `pkg/lifecycle/manager.go:572-575,793-796`), research join requires a plan in `R` (`configs/rules/research/02-plan-to-gather.json:51-54`, `03a-gather-stamp-completion-on-plan.json:35-38`, `03b-synthesize-when-all-gathers-complete.json:19-29`), and autoresearch requires seeded cap/state on `R` (`configs/rules/autoresearch/02-baseline-seed-run-state.json:11-16`, `05-iteration-dispatch.json:11-28`). Keeping `origin = loop(C)` with `14b/16b/18b` does not converge: (a) SemEngine evaluates one entity at a time (`processor/rule/execution_context.go:90-110`; `processor/rule/expression/evaluator.go:88-109`), so no rule on `R` can read `agent.run.parent-entity-id` (`F`) to verify `C` was `F`'s origin; (b) `F`'s failure already wrote `autoresearch.reply.failed` on `loop(C)` (`12-baseline-loop-failed-run-outcome.json:35-49`, `13-loop-failed-run-outcome.json:39-53`, `18:38-44`), so forwarding a re-failed `R` makes length 2 on `loop(C)`, failing `19-origin-failed-to-coordinator.json:23-28` (`length_eq: 1`) and first-match `firstObject` (`processor/rule/entity_substitution.go:131-150`), just as `17-origin-clarification-to-coordinator.json:23-28` fails after a prior clarification; (c) `15-origin-approved-result-to-coordinator.json:54,60`, `17:58,61`, and `19:57,60` assert `run_scope: "new"` on `C`, binding clarification/reply coordinators to terminal `F` so `configs/rules/agent-run/07-ask-user-pause-run-anchor.json:38-44` and `05-coordinator-failed-run-anchor.json:39-44` miss `R`; (d) spawning an extra LLM coordinator breaks `ui/e2e/agentic/qualify-run-failed-retry.spec.ts:138-153`, and a synthetic graph-only `loop(R)` lacks `AGENT_LOOPS/<R>` privately owned by `agentic-loop` (`internal/agentic/loop/component.go:907`; `internal/agentic/tools/loop_result.go:116`; `internal/agentic/dispatch/terminal_settlement.go:464-522`).
- **3. Recommended design (Self-origin retry entry `origin = loop(R)`, `ParentLoopID = C`):** Keep D1-A's UUIDv5 retry ID `R`, first-step restart (`researcher-research-plan` / `autoresearch-baseline`), D3's fail-closed + `dispatched` repeat guards, and D4's probes, but mint `run(R)` via `agentrun.Mint` (`agentrun.go:299-349`) with **`originEntityID = loop(R)`** (`<org>.<platform>.agentic-loop.agent.execution.<R>`, same-authority and same-instance as `run(R)`), `agent.run.parent-entity-id = run(F)`, `LoopID = RunID = R`, `ParentLoopID = C`, and post-publish `agent.run.handoff = C` (feeding `configs/rules/ops/01-run-terminal-observe.json:49`). Resolve `F` and root coordinator `C` via `ReadEntityAll` (`cmd/semteams/chain/entity_reader.go:60-63,118-128`), requiring `L` to carry a single live retryable role (`cmd/semteams/chainpause/pauser.go:127-139` minus `dispatch`), `agent.loop.outcome in [failed, truncated]`, a single run/lineage anchor `F`, and a bounded (`<= 32`-hop, `agentrun.go:381`) `agent.run.parent-entity-id` walk to a root run whose single same-authority `coordinator` origin decided the matching pack.
- **Return mechanics under `origin = loop(R)`:** `agentic-loop` (`internal/agentic/loop/handlers.go:548-563,931-951`; `internal/agentic/loop_execution_entity.go:129-140`) persists `AGENT_LOOPS/<R>` with `ParentLoopID = C, RunID = R` and births `loop(R)` with `agent.loop.run = R` and `agent.run.entity-id = run(R)`. Research needs zero rule edits (`02`–`09` run on `R`; `06`/`07` coordinators walk `R -> C` in `terminal_settlement.go:464-522`). Autoresearch keeps `10-needs-clarification-replan.json:10-53` (baseline clarification on `loop(R)`) and **keeps `14`, `16`, `18` unchanged**: `run(R)` satisfies their same-instance origin guard and stamps `autoresearch.reply.{approved,clarification,failed}` onto fresh `loop(R)` (no collision on `C`; parent-link-only or `origin=C` runs fail closed). Replace `14b` with three mutually-exclusive retry-origin rules `configs/rules/autoresearch/{15b-retry-origin-approved,17b-retry-origin-clarification,19b-retry-origin-failed}-to-coordinator.json` matching `agent.loop.role == "autoresearch-baseline"`, `agent.loop.run == "$entity.instance"`, single `agent.run.entity-id == $entity.org.$entity.platform.chain.agent.execution.$entity.instance`, and `autoresearch.reply.<kind> length_eq 1` (ordinary `01` baselines have `agent.loop.run == C != $entity.instance`), spawning the coordinator with `run_scope: "new"` (`ParentLoopID = RunID = autoresearch-run = R`) so `agent-run/07` & `05` target `R` and dispatch routes `W -> R -> C` to `C`'s channel.
- **Ownership & framework-alignment inventory (ADR-061 §1, ADR-029, ADR-042, ADR-058, ADR-060):** Substrate (`semengine` `pkg/lifecycle`, `processor/rule`) and absorbed agent runtime (`internal/agentic/{agentrun,loop,rulefamily,dispatch,tools}` from `semstreams` `8b99efe9`) require zero edits, no new tool/payload/KV/stream, and no local journal ahead of SemEngine #24; all edits belong to product-shell wiring (`cmd/semteams/chainpause/`, `cmd/semteams/main.go:487-490`) and the `autoresearch` pack (`configs/rules/autoresearch/15b,17b,19b` + `configs/{flow,e2e-flow}-bootstrap.json`).
- **Adopter & cross-stack seam inventory:** `POST /teams-loop/chain-pause/decide` (`cmd/semteams/chainpause/http.go:39-105`; no UI caller, `/work` `known|none|unknown` overlays untouched) keeps its JSON contract, returning HTTP 400 on invalid/non-live/non-failed input and HTTP 409 when `run(R)` left `dispatched`; zero new predicates (`cmd/semteams/vocab/vocab.go:46-260`, `agentrun.go:69-107`); future live packs must register their retry entry in `chainpause` (enforced by the `01` parity contract test) or fail closed.
- **Spec change — `runtime-composition` (`openspec/changes/chainpause-retry-run/specs/runtime-composition/spec.md`):** Require `agent.run.origin-entity-id = loop(R)`, root-coordinator resolution via bounded `agent.run.parent-entity-id` walk, `LoopID = RunID = R` with `ParentLoopID = C` and post-publish `agent.run.handoff = C`, fail-closed pre-publish validation + HTTP 409 non-`dispatched` repeat refusal, and original-channel delivery across planner, gather-from-plan, and autoresearch (completion, mid-retry clarification pausing `R`, and re-failed retry).
- **Spec change — `framework-adoption` (add `openspec/changes/chainpause-retry-run/specs/framework-adoption/spec.md`):** `MODIFIED` `Requirement: Autoresearch returns use the run's authoritative origin` (`openspec/specs/framework-adoption/spec.md:52-83`), keeping all three existing scenarios and the single canonical same-authority, same-instance origin invariant (`14/16/18` unchanged; parent link alone never authorizes forwarding) while adding a linked-retry scenario where `R`'s self-rooted `autoresearch-baseline` origin (`agent.loop.run == R`, `ParentLoopID == C`) publishes approved, descended-clarification, and non-budgeted failure coordinators (`15b/17b/19b`) with `ParentLoopID = RunID = R` delivering to `C`'s channel.
- **Developer updates (`proposal.md`, `design.md`, `tasks.md`):** In `proposal.md` (`<= 60` lines), update D2's decision bullet (plain words, no identifiers: an autoresearch retry sends its final answer, any mid-run clarifying question, and any second failure report through the retry run's own entry step to the original channel), replace `14b` with `15b/17b/19b` + `framework-adoption` delta in *What changes*, and drop the re-failure exclusion in *Non-goals*; update D1/D2/D4 and remove the lines 97–98 clarification deferral in `design.md`; in `tasks.md`, keep `Hold: OPEN-Q` on 1.1 for fresh approval at the new digest, update 2.1–2.2 for `origin = loop(R)`, bounded parent-run walk (`ReadEntityAll`), HTTP 400/409 mapping (`http.go:77-90`), `handoff = C`, and legacy test updates (`cmd/semteams/chainpause/decision_handler_test.go:55-180`), replace 3.1's `14b` + issue deferral with `15b/17b/19b` wired in `configs/{flow,e2e-flow}-bootstrap.json` (`test/contract/predicate_contract_test.go:237`) and classified `dispOriginReply` + sibling-synced in `test/contract/agent_run_pack_test.go:801-918,1017-1039` (`test/contract/research_loop_budget_test.go:31-60`), and extend 4.5 (`cmd/semteams/autoresearch_reply_integration_test.go`) to test retried propose clarification, re-failed retry, parent-link-only/`origin=C` rejection, and non-self-rooted baseline rejection.
- **Overlapping PRs & open questions:** PR `#466` (draft, `cmd/semteams/rule_rig_integration_test.go` ephemeral ports) overlaps `ruleRig` port usage — merge `#466` first if ready, else place 4.5 in a new `cmd/semteams/*_integration_test.go` file and serialize `:8080`; PRs `#468` and `#351` are disjoint docs. **Owner ruling (at new digest):** approve self-origin `origin = loop(R)` + `15b/17b/19b` across full scope (recommended), vs. owner-directed scope cut.
