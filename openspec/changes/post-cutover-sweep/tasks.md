## 1. Approval

- [ ] 1.1 Owner (or hold-my-beer judge) approves `proposal.md` and `design.md` at the digest `task spec:queue` prints.
  Hold: OPEN-Q proposal awaits owner approval

## 2. Current-state docs (design Context, "Stale as current state")

- [ ] 2.1 `README.md:4,13-18,25-37,52-54`: SemEngine as the module dependency, absorbed `internal/agentic/` runtime, split
  graph gateway (ADR-065 §2). Check: no sentence presents SemStreams as current.
- [ ] 2.2 `docs/ROADMAP.md:27-30,121` and `docs/product/program-manager.md:93-94,103-104`: shipped runtime/substrate;
  SemMem lesson transport stated as not promised (D5). Check: grep shows SemStreams only as history.
- [ ] 2.3 `docs/product/vocabulary-map.md:9,22,76,237,262` and `configs/README.md:60-68`: SemEngine nouns where current.
- [ ] 2.4 `docs/demo-mvp-claims.md` and `docs/release.md`: add fix-forward rollback and `053e8361` fallback (ADR-065 §3)
  and unbounded boot (#467) where they state recovery or release posture; leave history intact.

## 3. Agent instruction files (design Context, "Stale in agent instruction files")

- [ ] 3.1 `.agents/contracts/go-developer.md:31,61` and `go-reviewer.md:45-46`: SemEngine module lookup; ordering per
  `AGENTS.md` (rules apply before `StartAll`, rule manager stops first; ADR-065 §4).
- [ ] 3.2 `.agents/skills/new-payload/SKILL.md:59,80`: explicit `internal/runtimecatalog/payloads.go:13` registration on
  SemEngine `payloadregistry`; no `init()`.
- [ ] 3.3 `.agents/contracts/architect.md:38,48-49,65` and `.agents/README.md:120`: SemEngine `fc5b464e` named as a pinned
  read source beside the frozen donor pin; SemTeams sections only.
- [ ] 3.4 `AGENTS.md:113` and `.agents/rules-index.md:14`: rule cites `TestNoSemStreamsImports`. Check: `wc -c AGENTS.md`
  `< 24000`, `task ateam:doctor`, `TestAgentSetupParity`.

## 4. Specs, compose, history, follow-ups

- [ ] 4.1 Apply the two MODIFIED deltas (`agentic-sdd`, `research-containment`). Check: `task spec:check`.
- [ ] 4.2 `ui/docker-compose.dev.yml:25` and `taskfiles/dev.yml:16` → `nats:2.15.0-alpine@sha256:ac8f88a6…` (D6).
- [ ] 4.3 One dated pointer line each in ADR-059, ADR-062 status and `docs/migrations/semstreams-8b99efe/README.md` (D4).
- [ ] 4.4 File the D2 rename issue and the D3 dashboard-audit issue; link both from the PR (no closing keyword).
- [ ] 4.5 `task validate` passes on a clean tree at the review head.

## 5. Archive

- [ ] 5.1 After `Verdict: APPROVE`, `openspec archive post-cutover-sweep` in one documents-only commit.
