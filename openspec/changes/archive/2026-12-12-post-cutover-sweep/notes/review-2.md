# Review round 2 evidence (local runs on the author's host)

## 6.1 Failed standalone restart

Setup: `task dev:nats:start` then `task dev:nats:stop` (stopped `semstreams-nats`), then a separate container
`claude-410-port-blocker` bound to 4222. Both containers were removed afterwards.

- `task dev:nats:start` printed Docker's `Bind for 0.0.0.0:4222 failed: port is already allocated`, then
  `[ERR] could not restart semstreams-nats (is another NATS using 4222/8222?)`, with no `[OK]` line, and exited 201.
- `task dev:start` stopped on the same error: `Failed to run task "dev:start": task: Failed to run task
  "dev:nats:start": exit status 1` (exit 201), before building or starting the backend.
- `task dev:research` stopped earlier on this host at its Caddy precondition, so its `task: nats:start` step was not
  reached. It calls the same task as its first command, and Task stops a task when a command fails; that path is
  unexercised here.
- The round-1 happy path (create, status, stop, restart, clean) is unchanged by this edit.

## 6.2 Guide search and links

- Search over tracked Markdown, YAML, JSON, Svelte and TS (hidden paths included; archives, migrations, ADRs, sponsor
  packages and proposals excluded as history) for `GraphQL…trajectory`, `deps.ToolRegistry`,
  `Dependencies.ToolRegistry`, `SemStreams supports`, `semstreams backend`, `semstreams/(processor|component|agentic)`
  and `teams-loop/trajectories`. Remaining hits are history: `docs/ROADMAP.md:36` (dated sentence), the live
  `agentic-sdd` text the change's delta replaces at archive, a `runtime-composition` scenario naming the removed
  field, `ui/Taskfile.yml:1294-1295` (#476), and `ui/src/lib/services/agentApi.ts:353`.
- Relative-link scan over `internal/**/*.md`: no dead targets after repointing `processor/agentic-*` and
  `../agentic-*` links to `internal/agentic/*` and frozen-only documents to pinned `8b99efe9` URLs (each target checked
  in the module cache).
- The `NewComponentWithToolRegistry(raw, deps, shared)` example matches `internal/agentic/tools/component.go:157-168`
  and `TestWrappingPattern_LocalBeatsShared` (`wrapping_pattern_test.go:143`).
