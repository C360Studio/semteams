# Record which work item a run was started for (#464)

Approved-by: Coby Leuschke (2027-01-01) sha256:a5f2a09382be

Track: `design`. It adds a spec Requirement and touches two capabilities (`observable-work` and `work-vocabulary`).
Closes #464 (PR #529), part of #492. It changes no gate file (protocol § 2 *Gate files*), and `tasks.md` names none.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- **Your work item is remembered with the run.** When you start work from an item, the chat already puts a line naming the
  item at the top of your message. The system will store that item with the agent that reads the message and with the run
  it starts. A line you type yourself counts. A message added to an agent that is still working does not change its item
  (D1).
- **Restarted work stays on the item.** If you retry a failed run, or the agent plans again after a question, the new run
  is stored with the same item. Today those runs are missing from it (D2).
- **Capitals do not matter.** The item is stored in lower case, which replaces the spelling rule from #490 (D3).
- **Each run is its own row on the Work page, and you can open each one whose agent is known (D4).** An answer that names an
  item no longer takes over the run it answered. A message that started no run keeps a row but is not counted as one.
  "2 runs recorded for this item." appears only when all of them could be read.
- **One limit to know about:** from 25 runs on one item, the page says its list is cut short. At 50 or more it can show
  only messages and no runs, where today it would still show a few (D4).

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
- `ui/`: the run lookup asks only for the stored reference, and makes one row per run or message. The read of past messages
  and the unused "no writer is wired" text go.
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

Nothing is waited for but approval. PR #527 (#522) has merged as `b0e3e44d`.
