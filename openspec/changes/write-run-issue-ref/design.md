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
