# Design: record which work item a run was started for (#464)

## Context

Read at `70599910`, SemEngine at the pin `v0.1.0-beta.1`, and PR #527 at `9d6e7304`.

- **The chat bar sends the item as text.** `outboundMessage` puts `[Work item: owner/repo#n (Program / Project) — title]`
  in front of the message (`ui/src/lib/components/layout/ChatBar.svelte:103`, `workContext.svelte.ts:41-47`). A selected
  task drops it. `sendMessage` can carry only a run id and a reply id besides the text (`agentApi.ts:224-233`).
- **Dispatch copies named fields.** `HTTPMessageRequest` to `UserMessage` (`internal/agentic/dispatch/http.go:171-182`) to
  `TaskMessage` (`component.go:1047-1065`), for the HTTP and the channel lane alike. On redelivery each field is compared
  with the retained task (`task_recovery.go:183-215`). Nothing copies `UserMessage.Metadata` to the task.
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
- **Dead text:** nothing uses `GITHUB_RUNS_UNSUPPORTED` (`ui/src/lib/server/work/source.ts:56-57`).
- **Probe** (`go test -overlay`, nothing committed): a run field tagged with `run.issue.ref` fails
  `lifecycle` registration with "not declared" in packages that do not load `cmd/semteams/vocab`. With the name added to
  the list `agentrun` declares in `init()` (`agentrun.go:95-107`), the `agentrun`, `chainpause`, `vocab` and
  `publish_agent` contract tests pass.

**Framework alignment** (`cmd/semteams/tools/README.md`): no new tool, rule action, payload type, bucket or stream. Two
payloads gain an optional field. Loops, runs and dispatch are the agent runtime, which SemTeams owns (ADR-061).

## Goals / Non-Goals

Goal: every run started for a work item names that item, from the moment the run exists. Non-goals are in the proposal.

## Decisions

### D1. How the reference arrives

- **A (recommended): its own field, `issue_ref`.** The chat bar sends it whenever it sends the Work item line, and the line
  stays for the model. `UserMessage.Validate` refuses a value that is not `owner/repo#number`, which covers both lanes.
  Cost: one optional field on two payloads and the HTTP request, and the generated API files.
- **B: dispatch reads it out of the line.** No UI change, and a hand-typed line also counts. But the wording of a prompt
  becomes an interface between two programs, and any later edit to it silently unlinks runs.
- **C: the existing `metadata` map.** No new request field, but a misspelled key is dropped without an error.
- **Adopter seam:** another client that starts work for an issue sends `issue_ref`. Do nothing and its run is unlinked. The
  value is the caller's claim; dispatch checks its form, not that the issue exists.

### D2. Where it is stored

- **A (recommended): on the coordinator's loop at birth, and on the run at birth.** `AgentRun` gains the field, and `Mint`
  takes the value. The rule handler reads it from the firing loop; when that loop has none and belongs to a run, it reads
  that run through the lifecycle manager it already holds. A retry copies it from the failed run. Cost: `Mint`'s signature
  changes for its 2 callers and its tests.
- **B: on the coordinator's loop only.** About half the code, and `/work` already follows a loop to its run. Retried and
  replanned runs stay missing, and every later reader of a run's item needs a second read.
- **C: a rule copies it from loop to run.** Configuration only, but the run exists for a moment without it, and retry and
  replanning each need a rule of their own.
- **If that run cannot be read,** the new run starts without a reference and an error is logged, as `Mint`'s own failure is
  handled today (`publish_agent.go:301-307`): losing the link is better than losing the work.
- **Adopter seam:** anything new that mints a run must pass the reference; the parameter makes the compiler ask. The name
  is declared in `agentrun`'s `init()` with the other run predicates, next to its entry in the vocabulary table.

### D3. What `/work` reads

- **A (recommended): the stored reference only.** The listing of past messages goes, with `extractScopedWorkItemRef`. The
  match is exact and filtered by the server, so the limit of 50 counts one item's facts: two for a first run, one for a
  later one, so about 25 runs per item. Cost: earlier runs and hand-typed lines are not found. No stored state is kept
  across this milestone's upgrades, so there is nothing to convert.
- **B: keep both.** Nothing disappears, but the unfiltered listing keeps marking every item incomplete after 50 loops,
  even when the exact match found every run.
- **C: read the run entity only, and ignore the loop.** Simpler, but a request the coordinator is still deciding on, or
  answered itself, would vanish from the item. It is shown today.
- **Adopter seam:** the match is on the exact text. Changing the spelling of a repository in the portfolio file unlinks its
  earlier runs.

## Risks / Trade-offs

- A question the coordinator answers itself starts no run, and its row stays "run entity not yet stamped", as today.
- The caller's claim is not verified. The chat line has the same weakness, and `/work` shows the link, not a permission.

## Migration Plan

None. Both fields are optional, so a retained task without one still decodes. Rollback is a revert.

## Open Questions

None.
