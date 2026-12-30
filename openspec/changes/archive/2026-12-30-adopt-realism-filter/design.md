# Design: adopt the realism filter (#501)

## Context

Read at `aa7af41c`:

- `.agents/protocol.md:105-110`: a defect the change does not fix "is always filed". `:112-117`: other findings are routed
  first, and an architectural one "becomes an issue".
- `.agents/protocol.md:27`: milestones gate a tag. Nothing names the `later` milestone (#16), created 2026-12-29.
- `AGENTS.md:163` and `.agents/rules-index.md:66`: the "any defect ... is filed" row, review only.
- `.agents/contracts/reviewer.md:9`: "the author files each one as a follow-up issue before merge". `coordinator.md:7` and
  `.agents/skills/coordinate/SKILL.md:51,77` say the rest is filed as follow-up issues. All three files are
  byte-identical to a fresh `ateam init` at v0.7.2 (compared 2026-12-30).
- `.agents/contracts/go-developer.md:88`, `svelte-developer.md:84`: report unfixed defects "for filing as GitHub issues".
- `.agents/skills/preflight/SKILL.md:55` and `.agents/protocol.md:224-226`: an unexplained red is filed. It has failed a
  run, so it passes the filter; no edit.
- `AGENTS.md` is 23,976 bytes; the limit is under 24,000.
- Open issues with no milestone on 2026-12-30: #412 and #492 (epics) and #502.

## Goals / Non-Goals

Goals: one filter, stated once in the protocol and pointed to elsewhere, with no line left contradicting it.
Non-goals: see `proposal.md`.

## Decisions

### D1. What enforces it — recommended: A

A: review only, named as such in both rule rows. Cost: a miss is caught by a person or not at all.
B: a required issue section and a script. Cost: a new check and issue template, and it proves the section exists, not that
its answers are true. It forecloses filing by hand without the form.
Adopter seam: an agent that never read this files as before, and the reviewer reports it.

### D2. Security faults — recommended: A

A: an exposed secret, or access or an action without the required approval, passes without a routine user.
B: #501's wording alone. Cost: such a fault gets one line in a review record that nobody rereads.
Adopter seam: an agent unsure whether a fault is a security fault files it.

### D3. Epics — recommended: A

A: a `type:epic` issue needs no milestone; its children carry placement. `ateam state queue-check` still lists it (Q4), as
it does today. B: place every epic. Cost: an epic spans milestones, so any one placement is wrong; #492 covers three.

### D4. Files that ateam ships — recommended: A

A: leave them and override them from the protocol and the SemTeams reviewer contracts, which are already authoritative
where they differ. B: edit `reviewer.md`, `coordinator.md` and the `coordinate` skill. Cost: three files stop matching the
template, and each upgrade must merge them by hand.
Adopter seam: a reviewer who reads only the base contract is caught by the protocol sections that contract names.

### D5. The `AGENTS.md` row — recommended: A

A: replace the defect row, so the row counts do not change, and shorten the Clarify row to "run the **Clarify** gate below".
The four boundaries stay in full under *Shared work protocol* in the same file. B: add a second row. Cost: more bytes to
trim, and two rows that must be read together.

### D6. Gate approval — recommended: A

`.agents/protocol.md` § 2 *Gate files* lists `.agents/review-policy.json`, `.agents/hosts/`, `scripts/merge-check.sh` and
`.github/workflows/`. This change touches none of them. #501 calls `AGENTS.md` and `.agents/` gate files and asks for
`gate-change-approved`. A: follow #501 for this pull request and leave the list alone. B: follow the list and skip the
second approval. A costs one more owner reply. It is asked for after the archive commit, so it is not a task.

## Text

Protocol § 2 step 3, replacing the first paragraph (`:105-110`):

> **File:** an issue is filed, and stays open, only when it answers three questions (the realism filter, #501):
> 1. **Who hits it.** A named user doing something routine: an operator of the first deployment (#492), or a sister
>    repository's agent.
> 2. **What it costs them.** A wrong answer, lost work, a hang, money spent unseen, or something the replacement bar in
>    #492 says they must be able to do and cannot.
> 3. **Why now.** It is on the path of an open milestone, or a named event will make it needed.
>
> A study ("evaluate X") passes only when someone is waiting for its answer. A fault in a test, CI or tooling passes when
> it has failed a run or blocks a merge. An exposed secret, or access or an action without the required approval, passes
> without a routine user. What does not pass gets one line where it was found (the review record or the pull request) and
> no issue. This wins wherever a contract or skill says to file a finding or follow-up.
>
> An open issue sits in a work milestone, or in `later` with a comment naming the event it waits for. One that fits
> neither waits for the owner to place or close it. An epic needs no milestone; its children carry one. The filter closes
> nothing: step 5 *Close* still applies.
>
> A defect in code in this repository that passes and that the active change does not fix is filed, whether the code was
> carried, extracted, or written here.

The rest of that paragraph (search first, `status:blocked`, sister repositories) stays. In the next one, an architectural
finding becomes an issue "when it passes the filter". § 1 `:27` gains: "`later` gates nothing (§ 2 *File*)."

Reviewer contracts (Go and Svelte), one new audit bullet:

> **The filter on issues (protocol § 2 *File*):** the author files the `Non-blocking:` findings that pass; your record
> keeps the rest, one line each. A defect that passes and was not filed is a finding, and so is an issue the change filed
> that does not pass. A fix that the pull request's own claim needs is made there, not filed.

Developer contracts: "unfixed defects found in repo code, each marked as passing the protocol's *File* filter or not". The
writer contract's handoff gains the same clause.

`AGENTS.md` and `.agents/rules-index.md` row:

> An issue is filed and stays open only if it says who routinely hits it, the cost and why now (test, study and security
> cases: protocol *File*); an unfixed defect that passes is filed (`status:blocked` while its code is only on a PR
> branch), the rest get one line in the review record or PR

With D5, `AGENTS.md` comes to 23,998 bytes.

## Risks / Trade-offs

- A real defect may be judged not worth filing and be lost. The line in the review record is the only trace.
- "Routine" is a judgement. Two reviewers may differ; the owner settles it, as for any finding.
- PR #351 is the only other open pull request and touches none of these files.

## Migration Plan

One pull request. No existing issue is moved or closed.

## Open Questions

None beyond D1 to D6, which the approval settles.
