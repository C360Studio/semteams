## 1. Approval

- [x] 1.1 Owner (or hold-my-beer judge) approves `proposal.md` and `design.md` at the digest `task spec:queue` prints.

## 2. Current-state docs (design Context, "Stale as current state")

- [x] 2.1 `README.md:4,13-18,25-37,52-54`: SemEngine as the module dependency, absorbed `internal/agentic/` runtime, split
  graph gateway (ADR-065 §2). Check: no sentence presents SemStreams as current.
- [x] 2.2 `docs/ROADMAP.md:27-30,121` and `docs/product/program-manager.md:93-94,103-104`: shipped runtime/substrate;
  SemMem lesson transport stated as not promised (D5). Check: grep shows SemStreams only as history.
- [x] 2.3 `docs/product/vocabulary-map.md:9,22,76,237,262`, `configs/README.md:60-68`, `docs/README.md:3-8`,
  `docs/architecture.md:6-12,48`, `docs/getting-started.md:49-51`, `README.md:145`, `docs/ROADMAP.md:100-102`,
  `docs/product/program-manager.md:192-200`, `README.md:190-191`, `docs/README.md:29-30,60`,
  `docs/getting-started.md:5-7,365-366`, `docs/architecture.md:504-505`: SemEngine substrate, SemTeams agent runtime,
  trajectory gateway; framework pointers go to SemEngine; history intact. `docs/getting-started.md:284-285`: replace
  `/teams-loop/trajectories/<loop_id>` with `/trajectory-gateway/trajectories/<loop_id>` (`ui/src/lib/types/agent.ts:235-239`).
  Check: across every file in 2.1-2.3, no current-state sentence or runnable example attributes the agent loop,
  trajectories or framework docs to SemStreams.
- [x] 2.5 `cmd/semteams/tools/README.md:34-45`: "SemEngine supplies the substrate. SemTeams owns the agent runtime
  under `internal/agentic/`. Consult those sources first and use frozen SemStreams for provenance."
- [x] 2.4 `docs/demo-mvp-claims.md` and `docs/release.md`: add fix-forward rollback and `053e8361` fallback (ADR-065 §3)
  and unbounded boot (#467) where they state recovery or release posture; leave history intact.

## 3. Agent instruction files (design Context, "Stale in agent instruction files")

- [x] 3.1 `.agents/contracts/go-developer.md:31,61` and `go-reviewer.md:45-46`: SemEngine module lookup; ordering per
  `AGENTS.md` (rules apply before `StartAll`, rule manager stops first; ADR-065 §4).
- [x] 3.2 `.agents/skills/new-payload/SKILL.md:59,80`: explicit `internal/runtimecatalog/payloads.go:13` registration on
  SemEngine `payloadregistry`; no `init()`.
- [x] 3.3 `.agents/contracts/architect.md:38,48-49,65` and `.agents/README.md:120`: SemEngine `fc5b464e` named as a pinned
  read source beside the frozen donor pin; SemTeams sections only.
- [x] 3.4 `AGENTS.md:113` and `.agents/rules-index.md:14`: rule cites `TestNoSemStreamsImports`. Check: `wc -c AGENTS.md`
  `< 24000`, `task ateam:doctor`, `TestAgentSetupParity`.

## 4. Specs, compose, history, follow-ups

- [x] 4.1 Apply the MODIFIED deltas (`agentic-sdd`, `runtime-composition`, `research-containment`; D7). Check:
  `task spec:check`; specs match `internal/runtimecatalog/components.go:49-83` and `ui/src/lib/services/agentApi.ts:13`.
- [x] 4.2 `ui/docker-compose.dev.yml:25` and `taskfiles/dev.yml:16` → the digest in `internal/natstest/nats-image:5`
  (D6); document the one-time `task dev:nats:clean` + `dev:nats:start` recreate with a data-loss warning in the dev
  docs. Check: `docker inspect semstreams-nats --format '{{.Config.Image}}'` shows the digest after recreate.
- [x] 4.3 One dated pointer line each in ADR-059, ADR-062 status and `docs/migrations/semstreams-8b99efe/README.md` (D4).
- [x] 4.4 File the D2 rename issue and the D3 dashboard-audit issue; link both from the PR (no closing keyword).
- [x] 4.5 `task validate` passes on a clean tree at the review head.

## 5. Review round 1 (REQUEST CHANGES at `3ae29c57`)

- [x] 5.1 Escape Docker Go templates in `taskfiles/dev.yml` (`nats:start`, `nats:status`) as `ui/Taskfile.yml:1267`
  does; move the standalone-broker warning before first use in `docs/getting-started.md`. Check: create, stop,
  restart, status, clean and the image digest on a disposable `semstreams-nats` (`notes/review-1.md`).
- [x] 5.2 Rewrite `.agents/skills/new-payload/SKILL.md` on SemEngine `message.Payload`, `message.NewBaseMessage` and
  `message.NewDecoder`. Check: the assembled example passes, and a registration mismatch fails (`notes/review-1.md`).
- [x] 5.3 Remove remaining current-state "future SemEngine switch", GraphQL-trajectory and SemStreams-import wording
  from `openspec/{config.yaml,project.md,README.md}`, `framework-adoption` Purpose, `docs/demo-mvp-claims.md`,
  `internal/agentic/{README.md,loop/README.md,dispatch/README.md,tools/README.md}` and
  `configs/rules/research/README.md`.
- [x] 5.4 Point the tool survey at `docs/ROADMAP.md` and SemEngine's issues, milestones and OpenSpec.

## 6. Review round 2 (REQUEST CHANGES at `29555358`)

- [x] 6.1 `taskfiles/dev.yml` `nats:start`: a failed `docker start` or `docker run` prints the error and exits
  nonzero, with no success line. Check: stopped broker plus a separate container holding 4222 (`notes/review-2.md`).
- [x] 6.2 Correct `ui/README.md:197`, the `internal/agentic/tools/README.md` shared-registry examples
  (`NewComponentWithToolRegistry`), SemStreams attributions in `internal/agentic/{README.md,loop/README.md}` and
  `ui/.claude/skills/backend-integration/SKILL.md`, and dead old-layout links in `internal/agentic/**/README.md`.
  Check: search and dead-link scan in `notes/review-2.md`. Follow-up: #476 (smoke capture helper).

## 7. Archive

- [x] 7.1 After `Verdict: APPROVE`, `openspec archive post-cutover-sweep` in one documents-only commit.
