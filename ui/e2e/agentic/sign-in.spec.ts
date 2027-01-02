import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

// Journey: sign-in on, against the stand-in provider in the mock server.
//
//   task ui:test:e2e:agentic:sign-in
//
// The accounts are in test/fixtures/sign-in/sign-in.json: Ada writes on all
// programs, Ben reads one program, and "Someone else" is not listed.

// The stand-in provider makes its own certificate. Only the browser skips the
// check; the backend trusts that one certificate and checks it.
test.use({ ignoreHTTPSErrors: true });

const status = async (page: Page, path: string) => (await page.request.get(path)).status();

async function chooseAccount(page: Page, name: string) {
  await expect(page.getByRole("heading", { name: "Choose an account" })).toBeVisible();
  await page.getByRole("link", { name, exact: true }).click();
}

// spec: sign-in / Only a listed account gets a session
test("a refused account, then sign in, chat and sign out", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByTestId("sign-in")).toBeFocused();
  await expect(page.getByTestId("chat-input")).toHaveCount(0);
  for (const path of ["/teams-dispatch/loops", "/teams-dispatch/activity", "/graph/triples", "/api/work/portfolio"]) {
    expect(await status(page, path), path).toBe(401);
  }

  await page.getByTestId("sign-in").click();
  await chooseAccount(page, "Someone else");
  await expect(page.getByText("This account is not on the list.")).toBeVisible();
  await expect(page.getByText("https://mock-llm:8443", { exact: true })).toBeVisible();
  await expect(page.getByText("9999", { exact: true })).toBeVisible();
  expect(await status(page, "/auth/session")).toBe(401);

  await page.goto("/?from=here");
  await page.getByTestId("sign-in").click();
  await chooseAccount(page, "Ada");
  await expect(page).toHaveURL("/?from=here");
  await expect(page.getByTestId("person-name")).toHaveText("Ada Example");
  await expect(page.getByTestId("sign-in-off")).toHaveCount(0);
  await expect(page.getByTestId("connection-status")).toHaveAttribute("data-summary", "healthy", { timeout: 30_000 });

  await page.getByTestId("chat-input").fill("Look up the status of the temperature sensor.");
  await page.getByTestId("send-button").click();
  await expect(page.locator("[data-testid='task-card'][data-column='done']")).toBeVisible({ timeout: 30_000 });
  const loops = await (await page.request.get("/teams-dispatch/loops")).json();
  expect(loops).toHaveLength(1);
  expect(loops[0].user_id).toMatch(/\.semteams\.work\.person\.ada$/);

  const session = (await page.context().cookies()).find((cookie) => cookie.name === "semteams_session")!;
  expect(session).toMatchObject({ httpOnly: true, sameSite: "Lax" });
  await page.getByTestId("sign-out").click();
  await expect(page.getByTestId("sign-in")).toBeFocused();
  await expect(page.getByTestId("task-card")).toHaveCount(0);
  await page.context().addCookies([session]);
  expect(await status(page, "/teams-dispatch/loops"), "the old cookie sent again").toBe(401);
});

// spec: sign-in / Work shows only the programs a person may read
test("a person with one program gets Work and no runs", async ({ page }) => {
  await page.goto("/work");
  await page.getByTestId("sign-in").click();
  await chooseAccount(page, "Ben");
  await expect(page).toHaveURL("/work");
  await expect(page.getByTestId("person-name")).toHaveText("Ben Example");
  await expect(page.getByTestId("work-item-card").first()).toBeVisible();
  await expect(page.getByTestId("chat-input")).toHaveCount(0);

  const runs = await page.request.get("/api/work/items/c360studio/semteams/311/runs");
  expect(await runs.json()).toEqual({ lookup: "failed", reason: "seeing runs needs a role on all programs", runs: [] });
  expect(await status(page, "/teams-dispatch/loops")).toBe(403);

  await page.getByTestId("nav-runs").click();
  await expect(page.getByTestId("needs-all-programs")).toBeVisible();
});
