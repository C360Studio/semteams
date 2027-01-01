# Call the status report "Status", not "Pulse"

Approved-by:
Judged-by: codex (gpt-6.3-astra, high) sha256:5d84968655a9

Track: `design`: the change touches three capabilities under `openspec/specs/`. It touches no gate file (protocol § 2
*Gate files*: `.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh`, `.github/workflows/`), and
`tasks.md` names none. Closes #517 (PR #519). The owner ruled on 2026-12-31 that "pulse" goes and "status" replaces it.

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another.

- Typing `/status` starts the status report. That name is taken today by a command that shows the state of one agent
  loop, so that command becomes `/loop`, next to the existing `/loops` list. The other options are to delete it, or to
  call the report `/report`.
- The command `/status` with nothing after it reports on every configured project. Today the Pulse button followed by Send
  gives "Unknown command". The cost: a bare `/status` was a free, instant lookup, and now starts a research run that takes
  time and makes model calls. The help text says so and names `/loop` as the free lookup. The other option is to answer
  with a usage line.
- With a work item selected, `/status` asks about that item only, not every project. The plain word "status" in chat gets
  no special rule: the coordinator reads it in context, as it does today.
- In the command menu on the graph page, `/status` is also a second name for the system health command. It stops being
  one there; `/health` and `/h` still work. The other option leaves two entries that answer to "status".
- Everything else takes the same word: the button says "Status", and the report, its schedule, prompts, tests and current
  documents say "status report". `/pulse` stops working, with no alias. A leftover setting that nothing fills in is
  deleted, not renamed.
- The living specs change name in the same commit as the code, not in the archive step at the end. This avoids a second
  review made necessary only by moved references. Apart from the command behavior above, they change in wording only.

## Why

An operator sees a "Pulse" button and a `/pulse` command and cannot tell what they do. #507 is about to add browser tests
for this report, so renaming later would mean changing those too.

A plain rename would fail without an error: dispatch keeps its own `/status` and drops ours with only a log line. I ran
that case: `/status semteams` is refused as a bad loop ID, and a longer request gets "Unknown command".

## What changes

- **Commands:** `/status`, `/loop`, the chat button, the command menus and help text.
- **Schedule:** the scheduled rule's file, id, name and prompt, in both bootstrap configs. It still ships switched off.
- **Prompts:** the coordinator and research fragments.
- **Tests:** the contract tests, mock journey and fixtures. New tests fail if `/status` stops reaching the research flow.
- **Documents and specs:** `README.md`, `AGENTS.md`, the product docs and three living specs.

**Who renames what with #507 (PR #518), which merges after this:** this change edits the text inside the two
`qualify-*-pulse` browser specs, which would break otherwise, and renames the journey file they load to
`status-report.yaml`. #507 renames the two spec files and the generated config one of them uses. Until #507 lands, those
names are the only current use of the old word.

## Non-goals

- Archived OpenSpec changes, ADRs, `docs/migrations/` and the v0.4.0 release notes keep the old word, as records of their
  time. So does the CSS animation called `pulse`, which has nothing to do with the report.
- The Status page and per-project status (#487), and any change to what the report contains or when it runs.
- Making dispatch refuse to start when two commands share a name. A test covers the names we ship.
- Moving stored data: NATS starts fresh.

Merges after #494 (PR #511) and #467 (PR #515), before #507.
