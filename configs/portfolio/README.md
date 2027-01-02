# Portfolio document

Operator-authored program, project and repository membership for the read-only
work board. Membership is never inferred from activity.

- `portfolio.example.json`: copy it and set `SEMTEAMS_PORTFOLIO_PATH`
  (read when `WORK_SOURCE=github`). The backend reads the same document when the setting is there, to copy programs, projects and
  issues into the graph ([Work items in the graph](../../docs/getting-started.md#work-items-in-the-graph)).
- `portfolio.schema.json`: hand-authored JSON Schema (`schemas/` is generated).

When a repository is renamed on GitHub, put the new name here and restart. Until then the backend copies nothing from it and says so;
after that its items keep their IDs and links. Changing the `id` of a program or project makes a new entry and leaves the old one.

Shape and validation: `openspec/changes/archive/2026-10-08-work-board-read-only/design.md` D4.
