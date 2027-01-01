# Record which work item a run was started for (#464)

Approved-by:

Track: `design`. It adds a spec Requirement and touches two capabilities (`observable-work` and `work-vocabulary`).
Closes #464 (PR #529), part of #492. It changes no gate file (protocol § 2 *Gate files*), and `tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- When a message that opens with the Work item line starts an agent, the system stores that item on the agent's record.
  The chat bar already sends the line, and a line you type yourself counts too. Nothing changes in how you send a
  message (D1).
- The item is also stored on the run as the run is created. A run that restarts the work, because you retried a failed one
  or because the agent planned again after a question, carries the same item. Today those runs are missing from the
  item (D2).
- The stored reference is in lower case, so a line typed with other capitals still finds its item. This replaces the
  spelling rule that came with #490 (D3).
- **Waits for the owner:** whether runs started before this change stay listed on their item. The choice is in `design.md`
  § Open Questions (Q1). Whatever the answer, the page never calls a list complete while leaving such a run out without
  the owner having decided that.

## Why

The Work page can look a run up by its stored work item, but nothing stores one. It falls back to reading the opening
line of past messages. That read stops at 50 agents across the whole deployment, and one research run uses seven to ten.
Past that point the page says the lookup is incomplete on every item, and may not show a run that exists.

#490 declared the name on 2027-01-01 (`70599910`), so only the writer is left. Later steps of #492 that add up cost or
report on a goal need to know which item a run belongs to.

## What changes

- `internal/agentic/`: one parser for the Work item line, used when a coordinator's loop is created; the reference stored on
  that loop and on the run it starts, and carried to runs that restart the work.
- `cmd/semteams/chainpause/`: a retry run takes the reference of the run that failed.
- `ui/`: the run lookup asks for the stored reference. What happens to the read of past messages follows Q1. The unused
  "no writer is wired" text goes.
- The name's description, and two documents that say nothing writes it.
- Review: a cross-agent review covering both the `go-reviewer` and `svelte-reviewer` lanes.

## Non-goals

- Work items as graph entities, or a link from a run to one. That is the next step of #492.
- References to anything but a GitHub issue.
- Saying "no linked run" when nothing matches. The Work page keeps saying unknown.
- A reference on scheduled status reports, which are about no single item.
- Checking that the issue exists, or that its repository is in the portfolio.

- A separate field for the item in the chat request. The line is the one source.

## Order

Nothing is waited for but approval. PR #527 (#522) merged as `b0e3e44d`. It keeps the Work item line on `/status`,
`/research` and `/optimize`, and off `/loop`, `/loops` and `/help`, which start no agent.
