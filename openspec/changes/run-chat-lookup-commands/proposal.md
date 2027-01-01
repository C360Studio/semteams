# The chat bar runs /loop, /loops and /help as commands and shows the answer

Approved-by:

Track: `quick`. The change modifies one Requirement in one capability (`observable-work`) and adds none. It exports
nothing and touches no boot path, durability behavior or gate file. Closes #522 (PR #527).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- `/loop`, `/loops` and `/help` leave the chat bar as the command alone, with no Work item line and no attached
  artifact. The fix is in the chat bar. The other option is to teach the backend to look past the Work item line, which
  would also have to cut the artifact text off the end, and would change what other clients' messages mean.
- An attached artifact stays attached after one of these commands, ready for the next real message. Today every send
  clears it. The other option is to clear it, which silently drops something the command never used.
- The answer appears in a box above the chat input. It stays until the operator closes it or sends something else. It
  is not kept as history. The other option is to wait for the chat drawer chosen in #507, which leaves the commands
  without an answer until then.
- Two weak answers from the backend stay as they are, and become visible. `/loop` with no id always says "No active
  loop" from the chat bar, because the chat bar sends no channel id and the backend invents a new one per message
  (`internal/agentic/dispatch/http.go:166-168`). `/loops` prints 12 characters of each loop id, and `/loop` accepts
  only a whole one (`commands.go:311`, `loop_admission.go:228`). The other option is to add both to this change: about
  ten lines of Go and their tests, plus a choice of which loop a bare `/loop` means.

## Why

With a Work item open, the chat bar puts `[Work item: ...]` in front of everything it sends except `/approve`,
`/reject` and `/cancel` (`ui/src/lib/components/layout/ChatBar.svelte`, `outboundMessage`). The backend treats only text
that starts with `/` as a command (`http.go`, `processMessageSync`), so a free lookup starts an agent on a paid model.
An attached artifact breaks `/loops` and `/help` another way: it is added after the command, and both patterns match to
the end of the text, so the answer is "Unknown command". In every state the chat bar throws a successful answer away.

## What changes

- `ChatBar.svelte`: a set of the three lookup commands; they are sent bare, and the reply's text is shown in a
  dismissible box that screen readers announce. Refusals keep using the existing error line.
- `ChatBar.test.ts`: each command with a Work item open, with an artifact attached, and with neither, plus the answer
  box, and `/status`, `/research` and `/optimize` still carrying the Work item line.
- `ui/e2e/agentic/work-board.spec.ts`: one browser test against the real backend, with a Work item open: the command
  is answered and no loop starts.

## Non-goals

- Any Go change, and the chat drawer from #507.
- Listing the three commands in the chat bar's `/` hints.
- Other unknown `/words` typed with a Work item open, which still go to the coordinator as chat.
