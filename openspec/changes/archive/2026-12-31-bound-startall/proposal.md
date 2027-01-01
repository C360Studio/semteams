# Let a stop signal end a boot that is still starting

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:e746be204345

Track: design. The change touches the boot path and adds one Requirement to `runtime-composition`. It touches no gate
file (protocol § 2 *Gate files*: `.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh`,
`.github/workflows/`), and `tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Pressing Ctrl-C, or stopping the container, while the program is still starting now ends the start and shuts down
  what had started. Today the request waits until everything has started, however long that takes. Each clean-up after
  a failed start has five seconds in total, shared by everything it has to stop. A piece of work the program had
  already picked up is not promised those five seconds, and may be cut off. Today it gets the full shutdown time
  (30 seconds unless you change it).
- An ordinary shutdown still lets our agent parts finish what they are doing, within the shutdown time. For that, each
  of five parts separates "getting ready", which the stop request can end, from "doing its work", which only shutdown
  ends. A shorter change in one place exists; it leaves a trap for whoever changes startup next.
- There is no time limit on starting. A start that hangs with nobody watching stays hung, reporting "not ready",
  until someone or something stops it. We add a limit only when a deployment needs one.
- A start that was interrupted ends with an error status, not success, because the program never ran. Today the same
  request ends with success, after the start completes.

## Why

A part that cannot finish starting (for example, NATS stops answering after the first connection) holds the whole
program: a stop request is only looked at once every part has started, so the only way out is to kill the process.
SemEngine lets us end the start early, but our absorbed agent parts still tie their ongoing work to the start context,
so using it today would cut them off on every ordinary shutdown before they finish what they are doing.

## What changes

- `cmd/semteams/main.go`: the services start under the stop signal; shutdown keeps its own fresh time limits.
- `agentic-loop`, `agentic-dispatch`, `agentic-model`, `agentic-tools` and the agent-run milestone subscriber: setup
  uses the start context, and ongoing work uses one of their own that only clean-up ends. The issue named the first
  four; the fifth has the same fault. `agentic-loop` also stops reporting "running" before its start has succeeded.
- Tests for each of the five, for the interrupted boot, and for the interrupted boot on the real composition.
- Documents that say boot is not bounded (#467) say what is true now.

## Non-goals

- A start time limit, or a new flag or setting.
- Changing how long an ordinary shutdown waits, or the order it stops things in.
- The steps before the services start (connecting to NATS, configuration, stored rules): a stop signal already ends
  the program there.
- Moving the absorbed components onto SemEngine's shared lifecycle helper.
- Any change in SemEngine.

Closes #467 (PR #515). Merges after #494 (PR #511).
