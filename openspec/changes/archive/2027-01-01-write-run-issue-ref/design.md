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
- **Parser probe:** a Go expression without lookahead agrees with the reader's (`overlays.ts:312-320`) on 11 headers.

**Framework alignment:** no new tool, rule action, payload, bucket or stream. SemTeams owns loops and runs (ADR-061).

## Decisions

### D1. How the reference arrives

- **A (recommended): read from the Work item line when a coordinator's loop is created.** `LoopExecutionEntity.Triples()`
  has the full prompt and the role. It accepts what the reader accepts today: only at the start of the message, with or
  without the lineage and title. Any other text, or any other role, stores nothing. Cost: the wording of the line is an
  interface, so the Go parser and `formatWorkScopeHeader` share test cases.
- **B: a separate `issue_ref` field** on the request, the user message and the task. Checked by type, but requests with only
  the line lose their link, and the field and the line could name different items. The judge refused it on 2027-01-01.
- **A message to a loop that is still working adds nothing.** With `reply_to`, or with auto-continue on the same channel, it
  joins that loop (`dispatch/http.go:386-409`; `loop/handlers.go:935-945`). Facts are written once, when the loop is
  created (`graph_writer.go:132-141`), so the loop keeps the item it had, or none. `main` does the same. The chat bar and
  the answer form never continue a loop: neither sends `reply_to` or a channel (`agentApi.ts:224-235`).
- **Adopter seam:** another client that starts work for an issue puts the line first. Do nothing and its run is unlinked.
  The line is the sender's claim; nothing checks that the issue exists, and no permission depends on it.

### D2. Where it is stored

- **A (recommended): on the coordinator's loop at birth, and on the run at birth.** `AgentRun` gains the field, and `Mint`
  takes the value. The rule handler reads it from the firing loop; when that loop has none and belongs to a run, it reads
  that run through the lifecycle manager it already holds. A retry copies it from the failed run. Cost: `Mint`'s signature
  changes for its 2 callers and its tests.
- **B: on the coordinator's loop only.** About half the code, and `/work` already follows a loop to its run. Retried and
  replanned runs stay missing, and every later reader of a run's item needs a second read.
- **C: a rule copies it from loop to run.** The run exists for a moment without it, and each restart needs its own rule.
- **A run and its retries share one coordinator,** named by the retry's handoff (`retry.go:446`). D4 tells them apart.
- **If that run cannot be read,** the new run starts without a reference and an error is logged, as `Mint`'s own failure is
  handled today (`publish_agent.go:301-307`): losing the link is better than losing the work.
- **Adopter seam:** anything new that mints a run must pass the reference; the parameter makes the compiler ask.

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
So the lookup reads `run.issue.ref` only, and the listing of `agent.loop.description` goes. An older run is not listed.

Rulings 2 and 3 found faults in how the page pairs runs with coordinators. The outside read the owner asked for
(`notes/round-limit-read.md`) concludes that once a run stores its own reference, pairing through a loop's run anchors is
not needed: an anchor says which run a loop is in, not which run it started.

- **A (recommended by the read): rows by identity.** One filtered read, as in D3; no anchor and no loop facts are read.
  - A listed run is a run row. A listed loop is a row with no run, unless a listed run has the same instance (the last
    segment of its entity ID): then it is that run's coordinator and makes no row.
  - A run's coordinator is the listed loop with its instance, else its handoff, else unknown. The read had the handoff
    first, but when a reply's own run cannot be created, rule `agent-run/01` names the reply in the answered run's handoff.
  - A row has one ID, its instance, or its coordinator's ID when it has no run. The option's key, selection and pressed
    state use it, so a row stays chosen when its run appears. Links to the loop keep the coordinator ID, and the health and
    waiting panels show when the two are equal (`taskStore.svelte.ts:86-96`).
  - "1 run recorded for this item." shows only on a `complete` lookup. Counts take runs only, also the board's "at least N
    runs". Otherwise the rows and the reason stay. No match is unknown: "No matching run reference was found."
  - On a listing cut short, a row with no run says that none was read, not that none was started.
- **B: today's pairing, corrected.** Keep the read of each loop's facts, and accept an anchor only if it has the loop's own
  ID. It needs a two-part key and a rule for when that read fails. It shows the same as A, with two exceptions: a
  coordinator whose facts cannot be read shows twice, and on a listing cut short it still shows the run of each listed loop.

**Tried in a throwaway copy** against `main` (`notes/3.1.md`). A fixes the cases of rulings 2 and 3. It is worse than `main`
in one state: with 50 or more coordinators on one item, the 50 facts read are all loops, which sort before runs, so no run
shows. `main` found 5 of 60 there. At 25 and 30 runs, A showed more than `main`.

## Risks / Trade-offs

- A question the coordinator answers itself starts no run. Its row keeps the lookup partial, so that item shows no total.
- The limit of 50 stays as D3 has it. Asking for 200 would move the state above to about 200 messages on one item.

## Migration Plan

None: stored loops and runs are not converted, by the owner's decision in D4. Rollback is a revert.

## Open Questions

None.
