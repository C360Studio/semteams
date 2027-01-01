# Record which work item a run was started for (#464)

Approved-by:

Track: `design`. It adds a spec Requirement and touches two capabilities (`observable-work` and `work-vocabulary`).
Closes #464 (PR #529), part of #492. It changes no gate file (protocol § 2 *Gate files*), and `tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- When you send a message with a Work item open, the chat bar also sends the item's reference as its own field. The line
  the agent reads stays as it is. A reference that is not written as owner, repository and number is refused with a
  message, and no agent starts (D1).
- The reference is stored on the run as the run is created. A run that restarts the work, because you retried a failed
  one or because the agent planned again after a question, carries the same reference. Today those runs are missing from
  the item (D2).
- The Work page finds an item's runs by that stored reference only, and stops reading the text of past messages. Runs
  started before this change, and runs started by typing the Work item line by hand, no longer appear on the item. In
  return the answer stays complete as the system fills up; today it starts missing runs after about six research runs in
  the whole deployment (D3).

## Why

The Work page can look a run up by its stored work item, but nothing stores one. It falls back to reading the opening
line of past messages. That read stops at 50 agents across the whole deployment, and one research run uses seven to ten.
Past that point the page says the lookup is incomplete on every item, and may not show a run that exists.

#490 declared the name on 2027-01-01 (`70599910`), so only the writer is left. Later steps of #492 that add up cost or
report on a goal need to know which item a run belongs to.

## What changes

- `internal/agentic/`: an optional issue reference on the chat request, the user message and the task, checked in one
  place; stored on the coordinator's loop and on the run it starts; carried to runs that restart the work.
- `cmd/semteams/chainpause/`: a retry run takes the reference of the run that failed.
- `ui/`: the chat bar sends the reference; the run lookup uses only the stored one. The unused "no writer is wired" text
  goes.
- Generated API files, and two documents that say nothing writes it.
- Review: a cross-agent review covering both the `go-reviewer` and `svelte-reviewer` lanes.

## Non-goals

- Work items as graph entities, or a link from a run to one. That is the next step of #492.
- References to anything but a GitHub issue.
- Saying "no linked run" when nothing matches. The Work page keeps saying unknown.
- A reference on scheduled status reports, which are about no single item.
- Checking that the issue exists, or that its repository is in the portfolio.

## Order

PR #527 (#522) also changes `ChatBar.svelte` and `internal/agentic/dispatch/`. Implementation starts after it merges.
The spec text it edits is not edited here.
