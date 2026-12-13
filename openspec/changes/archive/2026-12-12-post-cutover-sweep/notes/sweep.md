# Implementation notes (tasks 2.1–4.4)

Edits the design does not name line by line, each within a task's check:

- 2.1 `README.md` "Frozen framework migration": the sentence saying "a later SemEngine switch needs its own approved
  consumer contract" described the switch as future; it now states the second storage break, fix-forward rollback and
  the `053e8361` fallback (ADR-065 §3). The runtime-catalog table row drops "frozen" and names 10 factories.
- 2.3 `docs/getting-started.md:104-105` and `docs/ROADMAP.md:36` also named the beta.160 GraphQL query as the current
  trajectory surface; both now name the trajectory gateway and keep the evidence-body limit.
- 2.4 `docs/release.md` *Recovery* gains the breaking-note and fix-forward paragraph; tag-publication recovery text is
  unchanged. `docs/getting-started.md:246` gains the D2 note naming `SEMSTREAMS_*` and `/etc/semstreams` SemTeams-owned.
- 2.5 `cmd/semteams/tools/README.md:6,23,26` named SemStreams as the current upstream; ADR-028 links in the tool table
  stay as provenance, and the survey's ADR-028 link is pinned to `8b99efe9`.
- 3.4 `AGENTS.md` and `.agents/rules-index.md` runtime-catalog row: "the frozen component and payload surface" →
  "the component and payload surface" (also offsets the bytes the import-guard row adds). `AGENTS.md` is 23,983 bytes.
- 3.2 `.agents/skills/new-payload/SKILL.md` debugging snippet uses SemEngine `payloadregistry.Registry.List()`
  (SemEngine `payloadregistry/registry.go:356` at `fc5b464e`).
- 4.2 `nats:2.15.0-alpine@sha256:ac8f88a6…` checked locally: `docker run --rm <image> --version` printed
  `nats-server: v2.15.0`. No standalone `semstreams-nats` container existed on this host to recreate (local only).
- 4.4 Follow-ups: #474 (D2 rename decision), #475 (D3 dashboard audit).
