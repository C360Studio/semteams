# The chat bar runs /loop, /loops and /help as commands and shows the answer

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:06da8d0af514

Track: `design`. The change edits Requirements in two capabilities (`observable-work` and `status-report-github-read`).
It adds no Requirement, exports nothing and touches no boot path, durability behavior or gate file. Closes #522 (PR
#527).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- `/loop` with no id shows your most recently started active run, as the owner chose on 2027-01-01. It reports the agent
  that is working in that run now, even when the run started that agent itself. A run that waits for your answer to a
  question has no agent working, so it is not shown; one that waits for an approval is (D1).
- The same rule serves every way of sending `/loop`, not only the chat bar. A channel with its own active agent still
  shows that one, and a channel with several still asks you to name one (D2).
- `/loops` prints whole ids, so an id copied from it works in `/loop <id>`. The lines get longer (D3).
- From the chat bar, `/loop`, `/loops` and `/help` go out alone, without the Work item line or an attached artifact. The
  artifact stays attached for your next message, where today every send clears it (D4).
- The answer appears in a box above the chat input until you close it or send something else. It is not kept as history
  (D5).

## Why

With a Work item open, a free lookup starts an agent on a paid model, because the chat bar puts the Work item line in
front of the command. An attached artifact turns `/loops` and `/help` into "Unknown command". In every state the chat bar
throws a successful answer away.

Showing the answers would expose two wrong ones: a bare `/loop` from the chat bar always says "No active loop", and
`/loops` prints shortened ids that `/loop` refuses. On 2027-01-01 the owner ruled in the coordinator session: "#522: fix
both; no id shows the most recently started active run".

## What changes

- `internal/agentic/dispatch/`: the `/loop` handler falls back to the sender's most recently started active run;
  `/loops` prints whole ids; the README, package comment and help text say so. Tests cover both.
- `ChatBar.svelte` and its tests: the three lookups are sent bare and their answer is shown, with a Work item open, with
  an artifact attached and with neither. `/status`, `/research` and `/optimize` still carry the Work item line.
- `ui/e2e/agentic/work-board.spec.ts`: one browser test against the real backend, with a Work item open.
- Review: a cross-agent review covering both the `go-reviewer` and `svelte-reviewer` lanes.

## Non-goals

- `/cancel`, which keeps today's rule for finding its loop, and the chat drawer from #507.
- Listing the three commands in the chat bar's `/` hints.
- Which loops `/loops` lists. It still shows only loops you started yourself.
- Other unknown `/words` typed with a Work item open, which still go to the coordinator as chat.
