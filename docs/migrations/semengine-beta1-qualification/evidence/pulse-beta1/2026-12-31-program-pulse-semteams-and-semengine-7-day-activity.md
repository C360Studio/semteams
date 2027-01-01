# Program Pulse: semteams and semengine 7-day activity

> Loop: `500735d0-eb82-4093-9cd4-ab0df5a26dad`  ·  Revision: **1**  ·  Produced: 2026-12-31 19:35 UTC

## Goal

Produce an evidence-backed Program Pulse status summary for the semteams and semengine repositories covering the rolling 7-day UTC window ending at gather time, verifiable against GitHub records across four categories per repo: (1) completed work (merged PRs, default-branch commits, closed issues, releases/tags), (2) active work (open PRs and recently updated open issues), (3) waiting or at-risk items (PRs awaiting review/merge/checks, failing or degraded CI workflows, blocked or stale open issues), and (4) notable status or attention points (major changes, breaking updates, regressions, release readiness, and explicit cross-repo references).

## Context

The @pulse stakeholder requested a 7-day Program Pulse covering the semteams and semengine repositories. The work sits at the boundary of each repository's GitHub activity surface (commits, releases/tags, pull requests, issues, and CI workflow runs) so operators can distinguish shipped progress from active work, surface waiting or at-risk items, and flag notable cross-repo or operational attention points using verified repository evidence. Because no GitHub owner prefix was specified in the prompt, gatherers must resolve the configured <owner>/<repo> identifiers rather than inventing unconfigured repositories.

## Scope — In

- Resolve exact configured <owner>/<repo> identifiers for semteams and semengine via available GitHub tooling and record the exact UTC 7-day reporting window (now - 7d through now).
- semteams completed work in the 7-day window: merged PRs, default-branch commits, closed issues, and published releases or tags, with citations (PR/issue numbers, commit SHAs, dates, URLs).
- semteams active work in the 7-day window: open PRs (draft vs. ready-for-review, recent activity) and recently updated open issues.
- semteams waiting or at-risk items and attention points: PRs waiting on review, merge conflicts, or failing checks; CI workflow health and recent failures; blocked, labeled-risk, or stalled open items; notable/breaking changes and release-readiness notes.
- semengine completed work in the 7-day window: merged PRs, default-branch commits, closed issues, and published releases or tags, with citations (PR/issue numbers, commit SHAs, dates, URLs).
- semengine active work in the 7-day window: open PRs (draft vs. ready-for-review, recent activity) and recently updated open issues.
- semengine waiting or at-risk items and attention points: PRs waiting on review, merge conflicts, or failing checks; CI workflow health and recent failures; blocked, labeled-risk, or stalled open items; notable/breaking changes and release-readiness notes.
- Cross-repo linkage capture: record any explicit references between semteams and semengine appearing in PRs, issues, commits, dependency bumps, or release notes during the window so SYNTHESIZE can highlight coordination points.

## Scope — Out

- Repositories other than semteams and semengine — excluded per Program Pulse discipline to never infer or invent unconfigured repositories.
- Historical activity older than 7 days — excluded except where needed to give context on currently open blocked, stale, or at-risk items.
- Code-level deep dives, architectural redesigns, or implementation/remediation work — excluded because this research arc terminates at reviewer-research with a synthesized status artifact.
- Off-GitHub sources (Slack, email, private trackers, external docs) — excluded because the request scopes status to repository changes accessible through read tooling.
- Forward schedule commitments, owner assignments, or remediation prescriptions — excluded; report verified status, risks, and attention points only.

## Epics

1. Audit the configured semteams repository over the rolling 7-day UTC window via github_read: confirm the exact <owner>/semteams identifier and date range, then gather completed work (merged PRs, default-branch commits, closed issues, releases/tags), active work (open PRs and recently updated issues), waiting or at-risk items (review-waiting, conflicted, or check-failing PRs, CI workflow statuses and recent failures, blocked or high-priority stale issues), notable status or attention points, and any explicit references to semengine.
2. Audit the configured semengine repository over the rolling 7-day UTC window via github_read: confirm the exact <owner>/semengine identifier and date range, then gather completed work (merged PRs, default-branch commits, closed issues, releases/tags), active work (open PRs and recently updated issues), waiting or at-risk items (review-waiting, conflicted, or check-failing PRs, CI workflow statuses and recent failures, blocked or high-priority stale issues), notable status or attention points, and any explicit references to semteams.

