// Work API configuration (design D1). Read from the environment at request
// time, not module load, so the source can change without a rebuild and tests
// can set it per case.

import { env } from "$env/dynamic/private";
import { DEFAULT_BACKEND_HOST } from "$lib/server/session/check";
import type { PortfolioIssue } from "$lib/types/work";

export type WorkSourceMode = "fixture" | "github" | "unconfigured";

export interface WorkConfig {
  source: WorkSourceMode;
  /** Fixture set name; only meaningful when source is "fixture". */
  fixtureSet: string;
  /** Portfolio document path; only read when source is "github". */
  portfolioPath?: string;
  /** Optional GitHub personal access token / installation token for server-side GitHub reads. */
  githubToken?: string;
  /** GitHub REST API base URL; defaults to https://api.github.com. */
  githubApiUrl: string;
  /** Backend `host:port` for server-side run reads. */
  backendHost: string;
}

/**
 * The work API cannot serve: the environment, the portfolio document or the
 * fixture set is wrong. Surfaces as 503 with `code` (and `issues` for a
 * document problem) so the board can show what to fix.
 *
 * `message` is sent to the browser, so it must never carry a filesystem path or
 * a raw exception message. Put those in `detail`, which is logged server-side
 * only.
 */
export class WorkConfigError extends Error {
  readonly code: string;
  readonly issues?: PortfolioIssue[];
  readonly detail?: string;

  constructor(
    message: string,
    code = "WORK_CONFIG_INVALID",
    issues?: PortfolioIssue[],
    detail?: string,
  ) {
    super(message);
    this.name = "WorkConfigError";
    this.code = code;
    this.issues = issues;
    this.detail = detail;
  }
}

export const DEFAULT_FIXTURE_SET = "board-mvp";
export const DEFAULT_GITHUB_API_URL = "https://api.github.com";

function nonEmpty(value: string | undefined): string | undefined {
  const trimmed = value?.trim();
  return trimmed ? trimmed : undefined;
}

/** Throws WorkConfigError for an unrecognised WORK_SOURCE rather than guessing. */
export function readWorkConfig(): WorkConfig {
  const rawSource = nonEmpty(env.WORK_SOURCE);
  if (
    rawSource !== undefined &&
    rawSource !== "fixture" &&
    rawSource !== "github"
  ) {
    throw new WorkConfigError(
      'WORK_SOURCE must be "fixture" or "github" (or unset)',
      "WORK_CONFIG_INVALID",
      undefined,
      `got "${rawSource}"`,
    );
  }
  return {
    source: rawSource ?? "unconfigured",
    fixtureSet: nonEmpty(env.WORK_FIXTURE_SET) ?? DEFAULT_FIXTURE_SET,
    portfolioPath: nonEmpty(env.SEMTEAMS_PORTFOLIO_PATH),
    githubToken: nonEmpty(env.GITHUB_TOKEN),
    githubApiUrl: (nonEmpty(env.GITHUB_API_URL) ?? DEFAULT_GITHUB_API_URL).replace(/\/+$/, ""),
    backendHost: nonEmpty(env.BACKEND_HOST) ?? DEFAULT_BACKEND_HOST,
  };
}
