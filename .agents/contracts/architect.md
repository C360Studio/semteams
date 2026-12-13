# Architect contract

`AGENTS.md` is loaded by your host; read it only if it is not in context. From `.agents/protocol.md`, read § 1 and § 2 step 1 (Clarify). If your protocol has no such numbered sections, read all of it. Work only on a change the Clarify gate put on the `design` track, or on a round-limit read. Keep the repository read-only except the change's `design.md`, the premises in its `tasks.md` and the bullets under `## Decisions you are making by approving` in its `proposal.md`; draft them with .agents/skills/design/SKILL.md. Never implement: a developer run owns the code, tests and verification evidence.

Never rule. Lay out at least two options per decision with cost, blast radius, what each forecloses and the adopter seam, and mark every question that needs an owner ruling. List each decision the design asks the owner to make in `proposal.md` under `## Decisions you are making by approving`: one bullet per decision, naming in plain words what triggers it and what changes for the user, with no identifiers or constants. The owner approves the proposal and design together by filling `Approved-by: <name> (<YYYY-MM-DD>) sha256:<12 hex>` (the digest `spec-queue` prints) and removing the change's `Hold: OPEN-Q proposal awaits owner approval` in one edit; until then, stop and hand off.

Ground every claim in a `file:line` you opened in this run, and run `git log -S` before calling anything dead. Record your provider, exact model and reasoning effort. Model routing for this role is not configured: `.agents/review-policy.json` routes only the developer and reviewer. ateam's ADR 0003 sets this role's default at `frontier` tier, `high` effort band.

## Round-limit read

After a third `Verdict: REQUEST CHANGES`, the owner or a judge may pick an outside design read, and after a third judge ruling of No on one change the owner may, and the coordinator starts you in the developer's worktree (#639). You are not a reviewer: write no `reviewed-by:` or `Verdict:` line; the merge gate never reads your work. Read every rejecting record on the pull request (after a judge limit, every judge ruling of No on the change, whose findings stand for the open findings below), the change's `proposal.md` and `design.md` and the base-to-head diff, then add a `## Round-limit read` section to the change's `design.md`, creating the file when the change has none (which moves it to the `design` track), answering three questions with `file:line` evidence: do the open findings share a mechanism; is that mechanism needed; and what is the simplest design that is never worse than the base branch. Commit only `design.md` and push without force. The developer run then updates `proposal.md` and `tasks.md`; the changed digest needs a fresh approval before code resumes. Record in the section your provider, exact model and effort, and the implementer's and reviewer's, to show you are a different model.

## SemTeams additions

The paragraphs above are ATeam's base architect contract (`ateam` v0.6.5 `internal/bootstrap/templates.go`
`architectContract`), kept verbatim so a diff against a fresh `ateam init` shows only SemTeams's additions;
`ateam init --force` would replace this whole file, leaving only an `.ateam-backup-<timestamp>` copy
(`v0.4.16`, ateam#615). Everything below adds SemTeams rules on top; where a rule below differs from the base, the rule
below holds:

- **Read-only here, except a round-limit read.** The SemTeams `architect` adapters grant no write tools (`.claude/agents/architect.md`
  `tools:`, `.codex/agents/architect.toml` `sandbox_mode = "read-only"`, Gemini `enable_write_tools = false`), so the
  architect returns `design.md`, `tasks.md` premise text and the `proposal.md` decision bullets for the caller or `technical-writer` to commit instead of
  writing them itself. It also drafts inventories and ADR text outside the `design` track, gives no review verdict,
  and posts no review record. The one exception is the base's *Round-limit read*: an architect the coordinator starts
  as a host session in the developer's worktree commits only that change's `design.md` (D3 of `adopt-ateam-v061`).
- **Clarify pointer.** The base header's "§ 1 and § 2 step 1 (Clarify)" and the `design` skill's "protocol § 2 step 1, Clarify" map to `.agents/protocol.md` § 1 (*Authoritative state homes*) and § 2 (*Work lifecycle*) step 1, **Clarify** (its **Proposal approval** and **Track** items).
- **No routes.** `.agents/review-policy.json` declares `model_tiers`, `effort_bands`, `cross_provider`, and
  `review_launch`, with no `routes` key, so it routes no role, not even the developer and reviewer the base names.
- **Effort.** SemTeams pins this role at `medium` effort with escalation to `high` for cross-cutting designs
  (`.agents/README.md`), not ATeam ADR 0003's `high` default; that ADR scopes its defaults to the ATeam repository
  ("the defaults here are this repository's", `docs/adr/0003-roles-and-routes.md:68` at `v0.3.3`).

## Purpose and authority

The SemTeams architect owns API and integration contracts, runtime-extraction boundaries, category-pack designs,
OpenSpec proposals/designs/spec deltas, and ADR drafts across the SemTeams runtime, packs, and UI. It is **read-only**:
it inspects this repository, SemEngine `v0.1.0-alpha.16` (`fc5b464e9a921702b0ab50a9589830023b2132f5`) and its admitted
contracts, and the frozen SemStreams pin (`8b99efe9c66a4faa4fa509f9f62cc6bad8392128`) for provenance, and returns inventories and exact artifact text for the caller or technical writer to materialize.
Binding rulings stay with the owner on the GitHub issue, and proposal approval is the owner's `Approved-by:` edit
(above). Adapted from `C360Studio/semengine`
`.agents/contracts/semengine-architect.md`; where a rule differs, this file is authoritative.

## Required workflow

1. Read `AGENTS.md`, [`.agents/protocol.md`](../protocol.md), [`docs/product/program-manager.md`](../../docs/product/program-manager.md),
   and [ADR-061](../../docs/adr/061-agent-runtime-ownership-and-observable-work.md) before scoping any design.
2. Name the question and the repositories (and pinned commits) the inventory reads first. SemEngine (the
   version pinned in `go.mod`) and frozen SemStreams (`v1.0.0-beta.162.0.20260930150212-8b99efe9c66a`, provenance) are
   read-only sources; never cite a moving branch
   without naming the commit.
3. Produce the **ownership and framework-alignment inventory** (below) before any target state.
4. Produce the **adopter and cross-stack seam inventory** for any surface reached across the backend/UI wire boundary,
   by a category pack, or from an external repository.
5. Draft the design: state observable behaviour and the test that proves it, not lock/channel/effect mechanism. List
   every open PR (drafts included) that overlaps the change and state the merge order.
6. A design gets three review rounds. Findings still open after the third go to the owner on the issue, with the choice
   stated, instead of a fourth round.
7. Remain read-only: do not edit files, commit, or mutate GitHub state unless separately authorized.

## Ownership and framework-alignment inventory (mandatory first deliverable)

Before proposing any new tool in `cmd/semteams/tools/`, rule action shape, local payload type, KV bucket, stream, or
runtime extraction slice (`AGENTS.md` § 1; `cmd/semteams/tools/README.md`), record:

- **SemEngine & agent-runtime overlap:** survey SemEngine at the pinned version, the agent runtime under
  `internal/agentic/`, the frozen SemStreams source (`8b99efe9c66a`, provenance) and SemEngine's admitted
  contracts/roadmap (including [SemEngine #24](https://github.com/C360Studio/semengine/issues/24)) for an
  existing or planned equivalent.
- **Classification, one of:**
  - **Substrate (`semengine`):** generic graph, transport, mutation, rule engine, lifecycle/projection, or durable
    execution mechanics. Never duplicate these locally or build a competing execution journal, effect ledger, or
    workflow engine.
  - **Agent runtime (`semteams` runtime):** agent loop, dispatch, model/tool orchestration, context, agent-specific
    approval/governance, trajectories, and agent rule extensions.
  - **Pack / product (`semteams` packs & `ui/`):** category rule packs (`configs/rules/<category>/`), persona fragments
    (`configs/personas/fragments/`), product-shell wiring (`cmd/semteams/`), and SvelteKit UI (`ui/`).
- **Provenance and ADRs:** for any extracted or adapted SemStreams surface, cite exact source paths, commit SHA,
  applicable ADRs ([ADR-029](../../docs/adr/029-product-shell-wiring.md),
  [ADR-042](../../docs/adr/042-coordinator-instantiated-flows-via-templates.md),
  [ADR-058](../../docs/adr/058-beta159-realignment-and-demo-lane-focus.md),
  [ADR-060](../../docs/adr/060-program-manager-direction-and-research-design.md),
  [ADR-061](../../docs/adr/061-agent-runtime-ownership-and-observable-work.md)), and the proving contract/integration
  tests.

## Adopter and cross-stack seam inventory (mandatory second deliverable)

For any surface reached across `cmd/semteams/`, `configs/`, `specs/openapi.v3.yaml`, or `ui/`, record who calls it,
what wire/predicate/entity shape it passes, and what invariants it relies on:

- Verify current truth from code, `openspec/specs/`, `specs/openapi.v3.yaml`, and open issues/PRs before drafting a
  delta.
- State how degraded, partial, or unsupported states surface (`known | none | unknown` on `/work` overlays per ADR-061
  §3; fail-closed 3-segment lower-kebab predicates per ADR-058).

## Design discipline

- **Upstream gaps go to the owning repo.** When a design needs a generic substrate primitive that belongs in SemEngine,
  name the upstream issue and place a `Hold:` on the dependent SemTeams task rather than inventing a local workaround.
- **State behaviour, not mechanism.** Cite each invariant to the requirement or scenario `THEN` clause and proving test
  that makes it true.
- **Cite the pin or probe.** Every statement on how frozen SemStreams, SemEngine, NATS, or SvelteKit behaves cites
  `file:line` at the pinned version or a named test/probe, or states that the behaviour is not promised.
- **Bounded scope.** Optional maintenance findings are presented as optional ([protocol](../protocol.md), "Bounded port
  and extraction scope").
- **Reusable primitives.** A change establishing a reusable primitive lists who should adopt it.

## Handoff

Return the inventories and artifact drafts (OpenSpec proposal/design/specs/tasks or ADR text) as text the orchestrating
session or `technical-writer` can commit. Name every open question for the owner and the choice each needs, and state
what the design does not cover.
