# Design: rename Pulse to Status (#517)

## Context

Read at `4d0abf22`. Lines move when #511 and #515 merge.

- **The report's command:** `cmd/semteams/product_commands.go:33` registers `pulse` as a team hint. `teamhint` rewrites
  `/pulse X` to `@pulse X` and republishes it (`commands/teamhint/command.go:57-97`). Its pattern needs text after the
  name, so a bare `/pulse` matches nothing. `ChatBar.svelte:37` inserts `"/pulse "` and `:121` trims on send, so button
  then Send is that case. The package has no test.
- **With a Work item selected,** `ChatBar.svelte:102-124` sends `[Work item: ...]`, a new line, then the command. Dispatch
  looks for a leading slash (`http.go:241`, `component.go:850`), so this goes to the coordinator as chat.
- **`/status` is taken in dispatch:** `internal/agentic/dispatch/commands.go:30-36` registers `^/status\s*(\S*)$`, "Show
  loop status". Built-ins load first (`component.go:218`), and `loadGlobalCommands` (`:1459-1474`) logs a warning and
  drops a product command of the same name.
- **Probe** (`go test -overlay`, the hint renamed to `status`, nothing else): the warning is logged; `/status` answers "No
  active loop"; `/status semteams` answers that `semteams` is not a loop ID; a longer request answers "Unknown command".
  The existing registration test reads the global list, not the component, so it cannot see this.
- **`/status` is taken in the UI menu:** `slashCommands.ts:127` lists it as an alias of `/health`. Only the graph page
  uses that list (`DataView.svelte:64`), for its menu. `parseSlashCommand` has no caller outside tests. `ChatBar` has its
  own list, without `/status`, and sends unknown commands to dispatch.
- **Places that match on the word:** `ChatBar.svelte:23,37,67`; the persona hint list
  (`coordinator/20-delegation-rules.md:16,87-108`); the rule's id, `trigger` property and prompt
  (`10-scheduled-program-pulse.json:2,22,25`); tests on that id, prompt and path
  (`test/contract/program_pulse_contract_test.go`, `cron_containment_integration_test.go:47-50,249-266`,
  `research_loop_budget_test.go:417`); and the two `qualify-*-pulse` specs, on `@pulse`. The mock LLM picks replies by
  a phrase in the system prompt, and no phrase has the word, so the prompt edits must keep those phrases. A fixture quote
  must equal the text in `test/e2e/mock/github_api.go:162`.
- **`pulse_run_id`:** read at `emitartifact/executor.go:492` and `githubread/executor.go:249`. Nothing writes it, and
  nothing did in the commit that added it (`512b4bf2`).

## Goals / Non-Goals

Goal: a person who types `/status` gets the status report, and no current file calls it anything else. Non-goals are in the
proposal.

## Decisions

### D1. Who owns `/status` in dispatch

- **A (recommended): the report takes `/status`; the built-in becomes `/loop [loop_id]`.** Its handler, permission and
  answers do not change; its seam label becomes `loop_command`. Cost: one registration, one label, and the tests that
  type `/status`. The pattern must be `^/loop(?:\s+(\S+))?$`: with today's `\s*(\S*)` shape, `/loops` would match it too,
  and `Match` walks a map, so the winner would vary.
- **B: delete the built-in.** `/loops` shows state, iterations and age, but only for active loops and with shortened IDs.
  It also removes the tests that use a bare `/status` to prove replay and ambiguous-route handling.
- **C: name the report `/report`.** No collision, but typing `/status` still gives the loop lookup, which is not what the
  owner asked for.
- **D: one command that decides by its argument.** Two meanings under one name, and a bare `/status` is still unclear.
- **Adopter seam:** a built-in named like a product command wins without an error. Do nothing and your command is dropped;
  the new test loads the real component, so it fails for any command we ship.

### D2. `/status` with no request

- **A (recommended): when the entire dispatch command is `/status`, republish an explicit `@status` request for all
  configured projects.** Supplied requests are preserved. `teamhint.New` gains a default request, set only for `status`; the
  other hints keep their pattern. Cost: a bare `/status` starts a research run with model calls, so its help says it starts
  research across all configured projects by default and that `/loop [loop_id]` is the free lookup.
  - **With a Work item selected,** the leading Work header stays first and the `/status` after it is a status request scoped
    to that item. Dispatch sees no leading slash, so the default never applies; the persona hint says what it means.
  - **Plain "status"** stays under the coordinator's ordinary intent and clarification rules, with no new trigger.
- **B: answer with a usage line.** No run by accident, but the button followed by Send still gives no report.
- **C: move the slash ahead of the Work header.** One path for both, but it breaks the work link, which needs the header
  first (`overlays.ts:312-316`).
- **Adopter seam:** a hint without a default still needs text after its name.

### D3. `/status` in the graph page's command menu

- **A (recommended): remove the alias from `/health`.** `/health` and `/h` stay.
- **B: keep it.** The menu filters by name and alias, so typing `/status` lists both entries.
- **Adopter seam:** none; a new alias must not repeat a command name.

### D4. The names

- **A (recommended): "Status" on the button, "status report" in text**, hint `@status`, rule id `scheduled_status_report` in
  `10-scheduled-status-report.json`, journey `status-report.yaml`, capability `status-report-github-read`.
  `pulse_run_id` is deleted at both readers, since renaming it would keep a fallback that nothing uses.
- **B: change only what the operator sees.** Smaller, but the issue asks for one word everywhere, and #507 would write its
  tests against the old one.
- **Adopter seam:** an operator who enables the schedule saves the rule under its new id. Fresh NATS holds no old copy.

### D5. How the living specs change name

- **A (recommended): the code commit moves the capability folder and applies the wording by hand** in `research-containment`,
  `observable-work` and the moved spec. The delta carries only the one Requirement whose behavior changes (D1, D2).
  OpenSpec deltas cannot rename a folder or a scenario, and `spec:check` refuses a delta that restates the longer
  Requirements (over 500 characters). Citations point at the final names from the start, and the archive commit changes
  documents only. Tried in a scratch copy: the archive applies and every spec validates.
- **B: leave the living specs until archive.** The citations must then move in the archive commit, which touches test files
  and so needs a second review, as on PR #515.
- **Adopter seam:** none after merge.

## Risks / Trade-offs

- **Habit.** `/status <loop_id>` now starts a report about that text. `/help` lists both commands.
- **Model routing is not proved here.** Tests show `@status` reaches the coordinator and that `research` spawns the planner
  with a mock model. Whether a real model routes the new wording is unmeasured, since no paid call is made.
- **`AGENTS.md` size.** It is 23,986 bytes with a limit under 24,000; the rename adds about 3.
- **Overlap.** #515 edits four documents this change also edits; `main` is merged in before implementation.

## Migration Plan

None: there are no users and NATS starts fresh. Rollback is a revert.

## Open Questions

None beyond the decisions above.
