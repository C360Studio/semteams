# Design: record which work item a run was started for (#464)

## Context

Read at `b0e3e44d`, which includes #522 (PR #527), with SemEngine at the pin `v0.1.0-beta.1`.

- **The chat bar sends the item as text.** `outboundMessage` puts `[Work item: owner/repo#n (Program / Project) — title]`
  in front of the message (`ui/src/lib/components/layout/ChatBar.svelte:111`, `workContext.svelte.ts:41-47`). A selected
  task drops it. `sendMessage` can carry only a run id and a reply id besides the text (`agentApi.ts:224-233`).
- **Dispatch keeps the text whole.** The message becomes `TaskMessage.Prompt` unchanged (`component.go:1054`), and a redelivery
  is compared with it (`task_recovery.go:204`). A message that opens with the line is not a command (`http.go:241`), so
  `/status` after it reaches the coordinator too. An HTTP request with only the text links today
  (`ui/e2e/agentic/qualify-work-item-ref.spec.ts`), and the spec promises it for any coordinator with the line.
- **The loop is born with its facts.** `LoopExecutionEntity.Triples()` writes them in one create
  (`internal/agentic/loop_execution_entity.go:101-160`), and its contract lists them (`BirthPredicates`, same file).
- **The run is created later,** when the coordinator decides on research or autoresearch: a `publish_agent` rule action
  with `run_scope: new` calls `agentrun.Mint` (`rulefamily/publish_agent.go:299-313`). The handler holds the coordinator's
  stored facts (`ec.Entity`, read at `:336-345`). Mint writes the run's fields in one create, and on a repeat returns the
  stored run (`agentrun.go:299-349`).
- **Two paths start a second run for the same work.** A retry mints one from the failed loop (`chainpause/retry.go:430`)
  after reading the failed run (`:184-195`). After `needs_clarification`, `research/06` starts a coordinator inside the run
  that may decide `research` again, and `research/01` mints a new run for it. Neither prompt has the Work item line.
- **`/work` has the reader** (`ui/src/lib/server/work/overlays.ts:415-510`). It asks for an exact `run.issue.ref` match, and
  lists `agent.loop.description` with no filter, limit 50, matching the line in code. SemEngine answers in entity-ID order
  (`service/graph_triples_http.go:193-196`), and loop ids are random UUIDs, so past 50 loops the listing is an arbitrary
  50. A research run has 7 to 10 loops. Both sides take the spelling of a repository from the portfolio file
  (`githubSource.ts:1171`, `:1496`).
- **Probe** (`go test -overlay`, nothing committed): a run field tagged with `run.issue.ref` fails
  `lifecycle` registration with "not declared" in packages that do not load `cmd/semteams/vocab`. With the name added to
  the list `agentrun` declares in `init()` (`agentrun.go:95-107`), the `agentrun`, `chainpause`, `vocab` and
  `publish_agent` contract tests pass.
- **Parser probe:** a Go expression without lookahead gives the same answer as the reader's JavaScript one
  (`overlays.ts:312-320`) on 11 headers: the variants in `overlays.test.ts:506-526`, and malformed or misplaced ones.

**Framework alignment** (`cmd/semteams/tools/README.md`): no new tool, rule action, payload type, payload field, bucket or
stream. Loops and runs are the agent runtime, which SemTeams owns (ADR-061).

## Goals / Non-Goals

Goal: every run started for a work item names that item, from the moment the run exists. Non-goals are in the proposal.

## Decisions

### D1. How the reference arrives

- **A (recommended): read from the Work item line when a coordinator's loop is created.** `LoopExecutionEntity.Triples()`
  has the full prompt and the role. It accepts what the reader accepts today: only at the start of the message, with or
  without the lineage and title. Any other text, or any other role, stores nothing. Cost: the wording of the line is an
  interface, so the Go parser and `formatWorkScopeHeader` share test cases.
- **B: a separate `issue_ref` field** on the request, the user message and the task. Checked by type, but requests with only
  the line lose their link, and the field and the line could name different items. The judge refused it on 2027-01-01.
- **Adopter seam:** another client that starts work for an issue puts the line first. Do nothing and its run is unlinked.
  The line is the sender's claim; nothing checks that the issue exists.

### D2. Where it is stored

- **A (recommended): on the coordinator's loop at birth, and on the run at birth.** `AgentRun` gains the field, and `Mint`
  takes the value. The rule handler reads it from the firing loop; when that loop has none and belongs to a run, it reads
  that run through the lifecycle manager it already holds. A retry copies it from the failed run. Cost: `Mint`'s signature
  changes for its 2 callers and its tests.
- **B: on the coordinator's loop only.** About half the code, and `/work` already follows a loop to its run. Retried and
  replanned runs stay missing, and every later reader of a run's item needs a second read.
- **C: a rule copies it from loop to run.** Configuration only, but the run exists for a moment without it, and retry and
  replanning each need a rule of their own.
- **Several runs now share one coordinator.** A retry's handoff names the first run's coordinator (`retry.go:446`), so `/work`
  lists both with one coordinator ID. D4 says how the page tells them apart.
- **If that run cannot be read,** the new run starts without a reference and an error is logged, as `Mint`'s own failure is
  handled today (`publish_agent.go:301-307`): losing the link is better than losing the work.
- **Adopter seam:** anything new that mints a run must pass the reference; the parameter makes the compiler ask. The name
  is declared in `agentrun`'s `init()` with the other run predicates, next to its entry in the vocabulary table.

### D3. How the text is spelled

Today's match ignores case. The stored match is an exact filter in SemEngine (`service/graph_triples_http.go:106-120`),
which counts only matching facts toward the limit (`:231-250`).

- **A (recommended): store lower case, and ask in lower case.** GitHub ignores case in owner and repository names. The limit of
  50 then counts one item's facts: two for a first run, one for a later one, so about 25 runs per item. It replaces
  #490's D7 seam, which kept GitHub's spelling because `/work` matched the exact text. That seam's other use, finding an
  item through its alias, ignores case too (`work-vocabulary-pack` design, *Aliases*).
- **B: store the line's spelling, and compare in code.** Keeps #490's spelling, but the read must list every item's
  references, up to SemEngine's limit of 1000, so it fails for everyone once the deployment has about 500 runs.
- **Adopter seam:** a writer or reader of `run.issue.ref` uses lower case. Do nothing and the match finds nothing.

### D4. What `/work` says about the runs it finds

The owner decided on 2027-01-01: "yes, drop links for older runs we are greenfield" ([record](https://github.com/C360Studio/semteams/pull/529#issuecomment-8289698293)).
So the lookup reads `run.issue.ref` only, and the unfiltered listing of `agent.loop.description` goes. Call A a run stored
before this change, known only by its line, and B a new one on the same item: B is listed and A is not.

`WorkItemOverview.svelte` has two faults this brings out. It says "1 linked run read." for any row (`:380-383`). It also keys,
presses and finds the run options by coordinator ID (`:97-104`, `:456-464`), so a run and its retry stop the page with
Svelte's `each_key_duplicate` error in a component test, and only the first could be chosen.

- **A (recommended): say what was read, and tell runs apart by their own ID.**
  - "1 run recorded for this item." appears only on a `complete` lookup. `complete` means every recorded run was read. An
    incomplete one keeps its rows and reason, with no total. No match stays unknown: "No matching run reference was found."
  - An option's key, selection and pressed state use the run entity ID, or the coordinator ID for a row with no run. If a
    chosen row gains its run on a reload, it stays chosen. Links to the loop keep the coordinator ID.
  - The health and waiting panels come from the coordinator's card, which follows its own run. They show only when that is
    the chosen run: with the retry chosen, they would describe the failed one. Activity and trajectory are the
    coordinator's, and stay the same for both.
  - Rows with no run name their coordinator, and the board's "at least N runs" stops counting them (`workView.ts:114-118`).
- **B: keep the page as it is.** It fails on the first retry and counts answers as runs.

`notes/3.1.md` lists every state the rows can take, checked with a probe, and what the page shows in each.

## Risks / Trade-offs

- A question the coordinator answers itself starts no run. Its row keeps the lookup partial, so that item shows no total.
- The line is not verified, as today. `/work` shows a link from it, and no permission depends on it.

## Migration Plan

None: stored loops and runs are not converted, by the owner's decision in D4. Rollback is a revert.

## Open Questions

None.

## Round-limit read

- **Who read what.** An outside design read after three judge rulings of No, by `claude` (`claude-fable-5-2`, `high`). Implementer: `claude` (`opus`, `medium`). Judge: `codex` (`gpt-6.3-astra`, `high`). Read at `d733ee58` (base `b0e3e44d`; the diff is this change's seven files and no code): rulings [1](https://github.com/C360Studio/semteams/pull/529#issuecomment-8283778919), [2](https://github.com/C360Studio/semteams/pull/529#issuecomment-8289779930) and [3](https://github.com/C360Studio/semteams/pull/529#issuecomment-8289919597), the [owner's answer](https://github.com/C360Studio/semteams/pull/529#issuecomment-8289698293), and the files cited below. Lines 1 to 119 are untouched, so this file is past the 120-line limit and `task spec:check` warns until D4 is rewritten from this read. This section gives no verdict and decides nothing.
- **1. Do the open findings share a mechanism? Rulings 2 and 3 do.** A row on `/work` is a pair, a run ID and a coordinator ID, and either half may be missing (`ui/src/lib/types/work.ts:198-202`). The reader builds pairs from both ends: from a loop that carries the reference to "its" run through the loop's run anchors, the facts `agent.loop.run` and `agent.run.entity-id` (`overlays.ts:351-357`), and from a run to its coordinator through the run's handoff (`:252-259`). It merges them by run ID, and the first pair wins (`:495-498`, `:539-551`). The page then keys, names and counts rows by one half or the other (`WorkItemOverview.svelte:97-104`, `:380-383`, `:456-464`; `workView.ts:106`, `:114-118`). Each finding is a state where the halves are not one to one: two runs with one coordinator (ruling 2, first finding; `chainpause/retry.go:446`), a coordinator with no run counted as a run (ruling 2, second finding), and a coordinator inside a run it did not start (ruling 3: a reply's `run_id` becomes the new loop's anchor, `dispatch/component.go:1063`, `loop_execution_entity.go:136-141`). The four states the developer added to D4 in `d733ee58` are of the same kind. Ruling 1 was about something else, a second source for the item and an unproven empty store; D1-A and the owner's answer closed it.
- **Probe.** Node 22 importing today's `overlays.ts`, with `fetch` answered from an in-memory list of facts; local only, nothing committed. With prompt headers only, as on `main`: a reply that opens with the Work item line inside another run is returned as that run with the reply as its coordinator, `complete`, also when the run's own coordinator carries the line and is listed after it; a coordinator that answered directly is one `partial` row with no run; a retry is not listed. So ruling 3's fault is already on `main`, and the retry case is new with D2. With stored references: a run is returned with its coordinator, read from its own handoff, when no loop is listed at all.
- **2. Is the mechanism needed? Two kinds of row are. The pairing by anchor and the naming by coordinator are not.** A coordinator with no run is real content: `main` lists it and opens its activity (`WorkItemOverview.svelte:89-95`, `:443-448`), and its reference is how the item reaches `Mint` (D2; `publish_agent.go:299-301`). The loop-to-run pairing was needed on `main`, where the item was written only in a prompt (`overlays.ts:427-430`, `:482-488`), so a run could be reached only through a coordinator. Once D2 stores the reference on the run, the run is found by its own fact (`:461-467` already sorts subjects into runs and loops) and names its coordinator itself (`agent.run.handoff`: `configs/rules/agent-run/01-handoff-marker.json:41-43`, `01b-handoff-marker-redispatch.json:35-37`, `chainpause/retry.go:446`). Before the handoff is written, identity is enough: a run minted by a rule has the minting loop's ID as its instance, the last segment of its entity ID (`publish_agent.go:354-369`, `:301`; `agentrun.go:313`), and rule 01b already relies on that. An anchor says which run a loop is in (`loop_execution_entity.go:133-141`), never which run it started.
- **3. The simplest design that is never worse than `main`.** D1, D2, D3, the owner's decision on older runs, and D4's rule that a total shows only on a `complete` lookup all stand; the rulings accepted them. What changes is how D4 makes rows. Three options:
  - **A (this read recommends): rows by identity.** One filtered read, as in D3. A subject that is a run is a run row. A subject that is a loop is a row for a coordinator with no run, unless a listed run has the same instance: then it is that run's coordinator and makes no row of its own. No anchor is read, and the read of each loop's facts (`overlays.ts:327`) goes for this lookup. A run's coordinator is its handoff, or else the listed loop with its instance, or else unknown as today. Every row has one ID, its instance, which is never missing and stays the same when a coordinator gains its run: the option key, selection and pressed state use it, and loop links keep the coordinator ID. The health and waiting panels show when the row's ID equals its coordinator's ID, because a coordinator's card follows the run with its own ID (`taskStore.svelte.ts:86-96`). Counts take run rows only. On a listing cut short, a coordinator's row can say only that no run was read. Cost: D4, two scenarios and tasks 3.1 and 3.2 are rewritten, and the reader loses code. Blast radius: the files D4 already names. Forecloses: showing a run on an item only because a loop inside that run named the item.
  - **B: D4-A as written, plus ruling 3's replacement wording.** It reaches the same pairing rule as A. It keeps the two-part key with its fallback, the rule that a chosen row stays chosen across a reload, the read of each loop's facts, and the rows for when that read fails (`notes/3.1.md`, "Coordinator's facts unreadable"). Cost: the smallest edit to text that three rulings have read. Risk: the state table is still derived from the reader, and each round so far found a state it lacked.
  - **C: list runs only.** The least code, but worse than `main`: a direct answer, or a question asked before any run, disappears from its item.
- **A against `main`, state by state.** A coordinator with no run: the same `partial` row. A run whose handoff is not yet written: its coordinator is still known, now by ID. A reply that names an item: listed as a coordinator with no run, or as its own run if it starts one, and the run it answered appears only on the item that run recorded, with its own coordinator (better than `main`). A retry: its own row (new with D2). A loop whose facts cannot be read: no longer a state, because that read is gone. No state found is worse.
- **Adopter seam and ownership.** The `/api/work/items/.../runs` response keeps its shape, and a row with no run ID now always means a coordinator with no run. Whoever writes `run.issue.ref` on a loop declares a coordinator that a work-scoped message started, as the `work-vocabulary` delta says; under A nothing reads the loop's role to check, as `overlays.ts:349` does today. Fixture bindings by prompt (`fixtureSource.ts:201-202`) keep today's path. There is no new tool, rule action, payload, bucket, stream or name: the reader is product code in `ui/`, and the writers stay as D1 and D2 describe. Open pull requests #530 and #351 touch none of these files.
- **What the developer changes for A.** D4 and the proposal's D4 bullet. The scenarios of "Linked runs are the runs recorded for the item" gain ruling 3's two cases: a reply that names an item inside a run recorded for no item, and inside a run recorded for the same item with the reply listed first. The scenario "Live work item run linkage" says which entity makes which row. `notes/3.1.md` is rebuilt from the writers of the reference: a message with the line, with or without `run_id`; a run minted for a new, replying or replanning coordinator; and a retry. Tasks 3.1 and 3.2 follow. The hold on task 1.1 stays, and the new digest needs a fresh approval.
- **For the owner.** Choosing A or B is part of approving D4 at the new digest. As far as this read can tell, they show the operator the same thing in every state listed today, except that B can still show one coordinator twice when its facts cannot be read.
- **Not checked.** No browser, component test or Go test was run, and A is not prototyped: its states come from reading the writers. A continued loop (`reply_to`, `dispatch/component.go:1132-1133`) was not traced; if a header on a continuation can add a reference to an existing loop, task 2.2 should say what happens.
