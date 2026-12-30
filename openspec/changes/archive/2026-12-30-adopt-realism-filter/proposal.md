# Adopt the realism filter

Approved-by: Coby Leuschke (2026-12-30) sha256:506f3ced60ad

Track: `design`, as #501 sets it. The change edits `AGENTS.md`, `.agents/protocol.md`, `.agents/rules-index.md` and five
files under `.agents/contracts/`. It changes no spec Requirement (`skip_specs: true`). Closes #501 (PR #504).

## Decisions you are making by approving

Approving accepts the recommended option of each decision unless you name another. The three questions, the study and
tooling rules, and the close rule are your wording in #501; these are the choices it leaves open.

- Reviewers apply the filter; no script checks it. An issue filed without passing, or a passing defect left unfiled,
  becomes a review finding. The other option is a required section in every issue, checked by a command.
- A security fault passes even when nobody hits it in routine use. This adds to your wording: read strictly, the first
  question would drop a leaked credential or an access hole until someone was harmed.
- Epics stay open without a milestone, because their child issues carry the placement. This also adds to your wording:
  without it the two open epics (#412 and #492) would break the rule on the day it lands.
- The shared role files that come from ateam stay as shipped. One sentence in our protocol says the filter wins wherever
  they say to file every follow-up, and our own reviewer files repeat it. The other option is to edit the shared files,
  which makes each ateam upgrade a hand merge.
- The new rule replaces the old "every defect is filed" row instead of sitting beside it. To make room under the size
  limit, the row about unclear prompts points to the Clarify section in the same file instead of repeating it.
- You approve this pull request a second time, at its final commit, as #501 asks. Our protocol's own list of gate files
  does not include any file this change touches, so by that list the second approval would not be needed. The list
  itself is not changed.

## Why

30 issues were unplaced on 2026-12-29 and 19 were closed in one pass, because none named a user, a cost or a reason to
act (#501). The rule that produced them says every defect a change does not fix is filed (`AGENTS.md:163`,
`.agents/protocol.md:105`). SemEngine adopted a filter for defects the same day (SemEngine #1213, `3fbc6eb3`); it does not
cover features or studies.

## What changes

- `.agents/protocol.md`: "File" carries the filter and says where an open issue sits; § 1 names `later`.
- `.agents/contracts/go-reviewer.md` and `svelte-reviewer.md`: how a reviewer applies it.
- `.agents/contracts/go-developer.md`, `svelte-developer.md` and `technical-writer.md`: what a developer or writer reports.
- `AGENTS.md` and `.agents/rules-index.md`: the narrowed row, naming review as what enforces it.

The exact text is in `design.md`.

## Non-goals

- Re-sorting or closing existing issues, including #502, which is open and unplaced today.
- Changes to ateam, to the gate-file list, or to who may close an issue.
- Runtime, pack, `configs/`, `ui/` or product documentation changes.
