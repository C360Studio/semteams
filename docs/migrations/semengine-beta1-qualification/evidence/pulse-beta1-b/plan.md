# Program Pulse: semteams and semengine latest changes

> Loop: `bb5f4e5f-9057-4636-83e9-125681eee30b`  ·  Revision: **1**  ·  Produced: 2026-12-31 23:50 UTC

## Goal

Produce an evidence-grounded Program Pulse (@pulse) summary of the latest changes in the configured `semteams` and `semengine` GitHub repositories using `github_read` (covering recent commits, pull requests, issues, and CI/workflow status where supported), strictly skipping releases and reading at most 5 items of each kind per repository.

## Context

Operators rely on Program Pulse (@pulse) to maintain concise situational awareness across the configured portfolio repositories `semteams` and `semengine` without exceeding read budgets. This work sits at the `github_read` integration boundary for those two configured GitHub repositories: GATHER collects bounded, primary GitHub activity evidence per repository in parallel, and SYNTHESIZE joins both snapshots into a single status artifact for `reviewer-research`. No unconfigured repositories or release endpoints are queried.

## Scope — In

- Inspect configured `semteams` repository via `github_read` for recent commits (max 5), pull requests (max 5), issues (max 5), and CI/workflow runs (max 5, if supported by `github_read`).
- Inspect configured `semengine` repository via `github_read` for recent commits (max 5), pull requests (max 5), issues (max 5), and CI/workflow runs (max 5, if supported by `github_read`).
- Record each repository's resolved `owner/repo` identifier from configured `github_read` access along with IDs/SHAs, titles, states, authors, and timestamps for every retrieved item, noting any empty sets or unsupported item kinds.
- Synthesize per-repository latest-change summaries and concise cross-repository highlights/health signals grounded exclusively in the retrieved GitHub data.

## Scope — Out

- Releases and release notes for `semteams` and `semengine` — explicitly excluded per user constraint ("skip releases").
- Reading more than 5 items of any single kind per repository — explicitly excluded per user constraint ("at most 5 items of each kind per repository").
- Any repositories beyond the configured `semteams` and `semengine` projects — not requested; do not infer or inspect unconfigured repositories.
- Deep code diffs, local repository clones, or external web searches — outside the requested `github_read` Program Pulse snapshot scope.
- Remediation plans, architecture specs, code changes, or GitHub mutations (issues/PRs) — research arc terminates at reviewer-research with a read-only synthesis artifact.

## Epics

1. Audit configured project `semteams` latest changes via `github_read`: read recent commits, pull requests, issues, and CI workflow status (if supported), strictly skipping releases and capping reads at 5 items of each kind; report resolved owner/repo, item details (IDs/SHAs, titles, states, timestamps), and notable activity or blockers.
2. Audit configured project `semengine` latest changes via `github_read`: read recent commits, pull requests, issues, and CI workflow status (if supported), strictly skipping releases and capping reads at 5 items of each kind; report resolved owner/repo, item details (IDs/SHAs, titles, states, timestamps), and notable activity or blockers.

