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
- The Work page says how many runs are **recorded for this item**, and only when it could read all of them. It does not
  claim to show every run ever started. A failed run and its retry can each be opened (D4).

**Already decided by the owner, 2027-01-01:** "yes, drop links for older runs we are greenfield"
([record](https://github.com/C360Studio/semteams/pull/529#issuecomment-8289698293)). Runs started before this
change are no longer listed on their item, and the read of past messages is removed.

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
- `ui/`: the run lookup asks only for the stored reference. The read of past messages and the unused "no writer is wired"
  text go. The run count, and choosing between a run and its retries, follow D4.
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
