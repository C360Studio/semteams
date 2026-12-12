import { test, expect } from "@playwright/test";

/**
 * Task 4.1 probe (semengine-workload-qualification, #408): /work against the
 * LIVE GitHub WorkSource.
 *
 * The compose ui service runs WORK_SOURCE=fixture
 * (ui/docker-compose.agentic-e2e.yml). For this probe the ui container is
 * recreated with a compose override kept outside the repository that sets
 * WORK_SOURCE=github and SEMTEAMS_PORTFOLIO_PATH to a one-repository
 * portfolio (C360Studio/semteams, no project_board, so no GraphQL read and no
 * token is needed). GITHUB_TOKEN is unset: every read is anonymous REST
 * against a public repository.
 *
 * Oracle: the spec reads the open issues of the same repository straight from
 * api.github.com, independently of the SvelteKit server route, and requires
 * the board to carry the newest one with its live title and state.
 *
 * Opt-in: skipped unless QUALIFY_LIVE_GITHUB=1, because it needs network and
 * the recreated ui container; the fixture-source journeys must not run it.
 */

const REPOSITORY = "C360Studio/semteams";

test.skip(
  process.env.QUALIFY_LIVE_GITHUB !== "1",
  "needs the github-source ui (QUALIFY_LIVE_GITHUB=1)",
);

// spec: openspec/specs/observable-work/spec.md#Requirement: Work lens over GitHub issue-backed work items
test("the live GitHub source serves real open issues through /api/work and /work", async ({
  page,
  request,
}) => {
  test.setTimeout(120_000);

  const live = await request.get(
    `https://api.github.com/repos/${REPOSITORY}/issues?state=open&per_page=30`,
    { headers: { Accept: "application/vnd.github+json" } },
  );
  expect(live.ok(), `anonymous GitHub read: ${live.status()}`).toBe(true);
  const issues = (
    (await live.json()) as Array<{
      number: number;
      title: string;
      pull_request?: unknown;
    }>
  ).filter((i) => !i.pull_request);
  expect(
    issues.length,
    "the oracle repository has open issues",
  ).toBeGreaterThan(0);
  const newest = issues[0];

  const resp = await request.get(
    `/api/work/items?repository=${encodeURIComponent(REPOSITORY)}`,
  );
  expect(
    resp.ok(),
    `/api/work/items: ${resp.status()} ${await resp.text()}`,
  ).toBe(true);
  const body = (await resp.json()) as {
    lookup: string;
    reason?: string;
    columns: string[];
    items: Array<{
      ref: string;
      number: number;
      title: string;
      state: string;
      column: string;
      pm_status?: string;
    }>;
  };
  // A partial read (for example capped PR comment reads) is honest; a failed one is not a board.
  expect(body.lookup, `lookup reason: ${body.reason ?? ""}`).not.toBe("failed");
  expect(
    body.columns,
    "no project_board: the documented fallback columns",
  ).toEqual(["Todo", "In Progress", "Done"]);
  const item = body.items.find((i) => i.number === newest.number);
  expect(item, `live issue #${newest.number} on the board`).toBeDefined();
  expect(item!.title).toBe(newest.title);
  expect(item!.state).toBe("open");
  expect(item!.pm_status, "no Project: PM status stays unset").toBeUndefined();
  // Not the board-mvp fixture set (#311..#314 with fixture titles).
  expect(
    body.items.some(
      (i) =>
        i.title === "Stamp run.issue.ref when a run starts from a work item",
    ),
  ).toBe(false);

  await page.goto("/work");
  const card = page
    .getByTestId("work-item-card")
    .and(page.locator(`[data-item="${item!.ref}"]`));
  await expect(card).toBeVisible({ timeout: 60_000 });
  await expect(card).toContainText(newest.title);
  await expect(card).toHaveAttribute("data-column", item!.column);
});
