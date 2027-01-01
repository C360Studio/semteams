# Design: run the chat lookup commands (#522)

## Context

Read at `3102e441`; nothing here was reproduced in a browser.

- **The chat bar hides the command.** `outboundMessage` in `ui/src/lib/components/layout/ChatBar.svelte` puts
  `[Work item: ...]` first and an attached artifact last. Dispatch treats only text that starts with `/` as a command
  (`internal/agentic/dispatch/http.go:241`). `/loops` and `/help` are matched to the end of the text
  (`commands.go:42,50`). `handleSubmit` discards the text of a successful reply.
- **A bare `/loop` finds nothing from the chat bar.** `agentApi.sendMessage` sends no channel id, so dispatch makes a new
  one per message (`http.go:166-168`). `activeLoop` needs an exact user, channel type and channel id match
  (`http_activity.go:336-360`), so it returns no loop and the handler answers "No active loop" (`commands.go:241-251`).
- **`/loops` prints 12 characters of an id** (`commands.go:311`), and `/loop <id>` refuses anything but a whole one
  (`loop_admission.go:228`).
- **A loop a rule starts has no user.** `publish_agent` builds its task without a user or channel
  (`rulefamily/publish_agent.go:232-240`). It carries the run: for research, the run id is the id of the coordinator loop
  the operator started (`publish_agent.go:366-369`, `configs/rules/research/01-coordinator-research-spawn.json`,
  `run_scope: new`). That coordinator loop has finished by the time the research loops work. So while a research run is
  working, no unfinished loop names the operator; only its run's first loop does.
- **The first loop's own record has no run id,** because the run is stamped on its graph entity, not on the record
  (`publish_agent.go:394`). The ops observer starts with `run_scope: none` and belongs to no run.
- **Dispatch already reads what it needs.** The shared view holds every loop record, finished ones included, with user,
  run id, state and start time (`http_activity.go:112-150`); `resolveOriginRoute` already goes from a run id to its
  first loop (`terminal_settlement.go:464`).

## Goals / Non-Goals

Goal: the three lookups work from the chat bar in every state, and their answers are right. Non-goals are in the proposal.

## Decisions

### D1. Which loop a bare `/loop` shows

The owner ruled on 2027-01-01: "fix both; no id shows the most recently started active run".

- **A (recommended): dispatch picks the run, then shows the loop at work in it.** When the sender's channel resolves no
  loop, the `/loop` handler takes every unfinished loop, finds its run's first loop (the loop itself when it has no run
  id), and keeps those whose first loop belongs to the sender. The run whose first loop started last wins; within it, the
  unfinished loop that started last is shown. Equal times fall back to the id, so the answer is stable. If the first
  loop's record is gone, the loop's own user and start time are used. Cost: about 30 lines of Go beside `activeLoop`.
- **B: the sender's own unfinished loops only.** Shorter, and wrong in the main case: during research it answers "No
  active loop".
- **C: the chat bar sends a fixed channel id.** One line, but `auto_continue` is on (`configs/flow-bootstrap.json:626`), so
  every new chat message would join the last loop instead of starting work.
- **D: the chat bar picks the run from the board.** It puts a second meaning of "active run" in the browser, and other
  clients keep the wrong answer.
- **Limit of A:** a run that waits for the operator's answer to a question has no unfinished loop, so it is not shown. A
  run that waits for approval has one, and is.
- **Adopter seam:** a command that wants this rule must call the new helper. Do nothing and a command keeps today's
  channel match; `/cancel` does, so a bare `/cancel` never stops a run the operator did not name.

### D2. Who gets the new rule

- **A (recommended): every sender whose channel resolves no loop.** A channel with one unfinished loop still shows that
  loop, and a channel with several is still refused and asked to name one. Cost: a sender on a fixed channel with nothing
  unfinished now sees their latest run from elsewhere, where today they see "No active loop".
- **B: only messages that came with no channel id.** Dispatch would have to remember, or guess from the made-up id, that
  none was sent. More state for a case nobody has asked to keep.
- **Adopter seam:** nothing to do; `/loop <id>` is unchanged.

### D3. Ids in `/loops`

- **A (recommended): print the whole id.** The line grows by 24 characters. `truncateID` loses its only caller and goes.
- **B: let `/loop` accept the first 12 characters.** It needs a search and an answer for two matches, and weakens the one
  rule for what a loop id is.
- **Adopter seam:** a script that cuts the first 12 characters of a line still gets the same text.

### D4. Where the Work item line is dropped

- **A (recommended): in the chat bar,** for `/loop`, `/loops` and `/help` only. The command goes out alone; an attached
  artifact stays attached for the next message.
- **B: dispatch looks past the Work item line.** It would also have to cut the artifact text, and a chat message that
  quotes a command would change meaning for every client.
- **Adopter seam:** a new built-in lookup must be added to the chat bar's list. Do nothing and it has today's fault.

### D5. Where the answer shows

- **A (recommended): a box above the chat input,** announced to screen readers, with its own scroll when long. It stays
  until closed or until the next send. Refusals keep the existing error line.
- **B: wait for the chat drawer chosen in #507.** The commands have no answer until then.
- **Adopter seam:** none; the drawer can take the box over.

## Risks / Trade-offs

- The view must have caught up. Until it has, `/loop` answers "retry shortly" (503), as `/loops` does.
  `cmd/semteams/product_commands_test.go:112` expects 200 for a bare `/loop` on an unconnected client, so that case moves
  to `/loop` with a name.
- Between two steps of a run there can be a moment with no unfinished loop. `/loop` then shows an older active run, or
  "No active loop"; asking again is free.
- Each bare `/loop` walks the view once, as `/loops` already does.

## Migration Plan

None: no stored data, config or wire type changes.

## Open Questions

None. The owner's ruling settles D1; the rest carry a recommended option.
