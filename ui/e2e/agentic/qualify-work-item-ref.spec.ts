import { test, expect } from "@playwright/test";
import type { APIRequestContext, Page } from "@playwright/test";

/**
 * Task 4.1 probe (semengine-workload-qualification, #408): a positive
 * work-scoped `work_item_ref` match.
 *
 * Judge ruling on PR #462 (issuecomment-7656324594): "Prove a run submitted
 * with a matching `[Work item: owner/repo#number …]` header resolves through
 * `work_item_ref` to that run and its stage. Retain the unmatched `partial` /
 * `unknown` assertion." work-board.spec.ts step 6 binds #312 by exact
 * coordinator prompt, a different branch of overlays.ts; #314 in the
 * board-mvp fixtures declares `{ by: "work_item_ref" }`, the branch the
 * GitHub source uses. No injected triple or harness: one run is started through
 * the dispatch API with the header ChatBar sends, the other from the chat bar
 * itself, and the backend writes run.issue.ref on both (#464).
 *
 * Stack: the work-board journey's (FIXTURE=ops-run-terminal.yaml,
 * AGENTIC_CONFIG=e2e-flow-bootstrap.json, ui WORK_SOURCE=fixture) on fresh
 * storage, so #314 starts with no matching run. The fixture answers one chain,
 * so each test needs its own fresh stack. From ui/, once per test title:
 *
 *   task test:e2e:agentic:work-board \
 *     PLAYWRIGHT_ARGS='e2e/agentic/qualify-work-item-ref.spec.ts --grep "sent from the chat bar"'
 */

const ITEM = "c360studio/semteams#314";
const HEADER = `[Work item: ${ITEM} — Stamp run.issue.ref when a run starts from a work item]`;
const QUESTION =
  "Compare MQTT vs NATS for IoT edge deployments — which has lower latency on constrained ARM devices?";
const PROMPT = `${HEADER}\n${QUESTION}`;
const CHAIN_TIMEOUT_MS = 210_000;

interface LoopSummary {
  loop_id: string;
  role: string;
  state: string;
  task_id: string;
}

async function startRun(request: APIRequestContext): Promise<string> {
  const deadline = Date.now() + 60_000;
  let last = "";
  while (Date.now() < deadline) {
    const sent = await request.post("/teams-dispatch/message", {
      data: { content: PROMPT },
    });
    last = `${sent.status()} ${await sent.text()}`;
    if (sent.ok()) {
      const body = JSON.parse(last.slice(last.indexOf(" ") + 1)) as {
        in_reply_to?: string;
      };
      expect(
        body.in_reply_to,
        `dispatch named no coordinator loop: ${last}`,
      ).toBeTruthy();
      return body.in_reply_to!;
    }
    // Only the cold-start 503 is retried (README §4.1); anything else fails.
    if (!(sent.status() === 503 && /loop state is not available/.test(last)))
      break;
    await new Promise((r) => setTimeout(r, 1_000));
  }
  throw new Error(`dispatch rejected the prompt: ${last}`);
}

async function openLinkedRuns(page: Page) {
  await page.goto(`/work?item=${encodeURIComponent(ITEM)}`);
  await expect(page.getByTestId("work-item-overview")).toHaveAttribute(
    "data-item",
    ITEM,
    {
      timeout: 60_000,
    },
  );
  const runs = page.getByTestId("work-linked-runs");
  await expect(runs).toHaveAttribute("data-lookup", "not-loaded");
  await page.getByTestId("load-linked-runs").click();
  await expect(runs).not.toHaveAttribute("data-lookup", "not-loaded", {
    timeout: 30_000,
  });
  await expect(runs).not.toHaveAttribute("data-lookup", "loading");
  return runs;
}

/**
 * Waits for the run to settle (the ops observer exists only once the run entity
 * is terminal), then checks the stored reference and the item's one linked run.
 */
async function expectRecordedRun(
  page: Page,
  request: APIRequestContext,
  coordinatorId: string,
) {
  const deadline = Date.now() + CHAIN_TIMEOUT_MS;
  let settled = false;
  while (!settled && Date.now() < deadline) {
    const resp = await request.get("/teams-dispatch/loops");
    if (resp.ok()) {
      const list = (await resp.json()) as LoopSummary[];
      settled = list.some(
        (l) =>
          l.role === "ops-chain-observer" &&
          l.task_id.includes(`.chain.agent.execution.${coordinatorId}-`) &&
          l.state === "complete",
      );
    }
    if (!settled) await new Promise((r) => setTimeout(r, 1_000));
  }
  expect(
    settled,
    `run ${coordinatorId} never reached a terminal phase observed by ops`,
  ).toBe(true);

  const stored = await request.get(
    "/graph/triples?predicate=run.issue.ref&limit=50",
  );
  expect(stored.ok()).toBe(true);
  const facts = (await stored.json()) as { subject: string; object: string }[];
  expect(
    facts.map((t) => [t.subject.split(".").slice(2).join("."), t.object]),
  ).toEqual([
    [`agentic-loop.agent.execution.${coordinatorId}`, ITEM],
    [`chain.agent.execution.${coordinatorId}`, ITEM],
  ]);

  const runs = await openLinkedRuns(page);
  await expect(runs).toHaveAttribute("data-lookup", "complete");
  await expect(page.getByTestId("linked-runs-summary")).toHaveText(
    "1 run recorded for this item.",
  );
  const row = page.getByTestId("linked-run-row");
  await expect(row, "exactly the run this probe submitted").toHaveCount(1);
  await expect(row).toHaveAttribute(
    "data-run",
    new RegExp(`\\.chain\\.agent\\.execution\\.${coordinatorId}$`),
  );
  const stage = row.getByTestId("overlay-execution-stage");
  await expect(stage).toHaveAttribute("data-state", "known");
  await expect(stage).toHaveAttribute("data-value", "completed");
  await expect(page.getByTestId("linked-runs-unknown")).toHaveCount(0);
}

test.describe("qualify #408: work_item_ref binds a work-scoped run", () => {
  test.setTimeout(CHAIN_TIMEOUT_MS + 120_000);

  // spec: openspec/specs/observable-work/spec.md#Requirement: Explicit unknown overlays over scoped reads
  test("unmatched #314 is partial/unknown; a run sent with its header resolves to that run and stage", async ({
    page,
    request,
  }) => {
    // Unmatched: no run carries the header yet, so the declared binding
    // degrades to partial with zero rows, never "no linked run".
    const runs = await openLinkedRuns(page);
    await expect(runs).toHaveAttribute("data-lookup", "partial");
    await expect(page.getByTestId("linked-run-row")).toHaveCount(0);
    await expect(page.getByTestId("no-linked-run")).toHaveCount(0);
    await expect(page.getByTestId("linked-runs-unknown")).toBeVisible();

    await expectRecordedRun(page, request, await startRun(request));
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Explicit unknown overlays over scoped reads
  test("a run sent from the chat bar with #314 open is recorded for it", async ({
    page,
    request,
  }) => {
    await openLinkedRuns(page);
    await expect(page.getByTestId("work-chat-ref")).toContainText(ITEM);
    await page.getByTestId("chat-input").fill(QUESTION);
    const answered = page.waitForResponse(
      (r) => r.url().endsWith("/teams-dispatch/message") && r.ok(),
    );
    await page.getByTestId("send-button").click();
    const body = (await (await answered).json()) as { in_reply_to?: string };
    expect(body.in_reply_to, "dispatch named no coordinator loop").toBeTruthy();

    await expectRecordedRun(page, request, body.in_reply_to!);
  });
});
