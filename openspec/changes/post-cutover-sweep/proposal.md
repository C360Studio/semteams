# Post-cutover docs, instruction files, compose and OpenSpec sweep

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:daa0e2760e66

Track: design. The change touches three capabilities under `openspec/specs/` (`agentic-sdd`, `runtime-composition`,
`research-containment`; MODIFIED Requirements corrected to shipped behaviour, none added) and agent instruction files (`AGENTS.md`, `.agents/rules-index.md`, `.agents/README.md`,
`.agents/contracts/*`, `.agents/skills/new-payload`). It touches no gate file (protocol § 2 *Gate files*).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Sweep the docs and the agent instruction files in one pull request, so it gets a code-lane review from another agent instead of two separate reviews.
- Keep the old-prefixed environment variables, config path and agent metric names working as they are, describe them as this product's own names, and file one issue to rename them, suggested before the first release so it carries one break.
- Leave the optional monitoring dashboards untouched and file what they get wrong as an issue, rather than rewriting or deleting them without a live check.
- Add one dated line to the old migration record and two older decision records pointing readers to the cutover record, without rewriting them.
- Say plainly that how lessons reach the shared memory service is not yet promised, instead of naming a transport the new substrate does not provide.
- Run the local development message broker at the exact image the substrate qualified, and tell developers with an older standalone broker how to remove and recreate it with the existing commands, which discards its local data.
- Correct three live specifications so they describe what shipped: where trajectories are read, the ten registered components, and who carries the loop budget.

## Why

ADR-065 (#409, PR #468) records SemEngine `v0.1.0-alpha.16` as the only substrate, the split graph gateway,
fix-forward rollback and unbounded `StartAll` (#467). README, docs entry points, roadmap, product docs, the tool survey, two agent
contracts, the new-payload skill and three specs still describe frozen SemStreams as the runtime or a retired rule-config ordering, and
the dev stack runs older NATS images than SemEngine's pin. ADR-065 leaves this sweep to #410.

## What changes

- Rewrite stale current-state text to the shipped state, citing ADR-065 or `file:line` at SemEngine `fc5b464e`.
- Fix the go-developer/go-reviewer composition-root invariants and the new-payload skill; name SemEngine beside the
  frozen pin as a read source in architect and README contracts; repoint the `cmd/semstreams/` rule row to
  `TestNoSemStreamsImports` with `AGENTS.md` kept under 24,000 bytes.
- MODIFY five Requirements in three specs to shipped behaviour (design D7): graph facts and the trajectory gateway
  (`agentic-sdd`), the 10-factory catalog (`runtime-composition`), the SemTeams executor (`research-containment`).
- Pin both dev NATS launch paths to the qualified digest; document the one-time standalone-broker recreate (D6).
- File two follow-up issues (D2 rename, D3 dashboards); add history pointer lines (D4).

## Non-goals

- Renaming `SEMSTREAMS_*`, `/etc/semstreams` or `semstreams_` metrics; editing dashboards or `prometheus.yml`.
- Rewriting historical bodies (ADRs, `docs/migrations/`, archived changes) or `semstreams#n` issue references.
- Any Go, rule, persona, UI or gate-file change; #467 (bounded boot) and #464.

## Impact

- Every agent reads updated contract text next session; review lane is code/UI (instruction files, protocol § 4).
- Both dev paths use the qualified image. Fresh storage is required at the SemStreams cutover only. Existing standalone
  `semstreams-nats` users recreate that container once with the dev tasks after accounting for local data loss.

Closes #410.
