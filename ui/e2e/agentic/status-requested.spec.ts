import { test, expect } from "@playwright/test";
import type { APIRequestContext } from "@playwright/test";
import {
  expectFinishedStatusReport,
  triples,
  type Entry,
  type Loop,
} from "./status_report";

/**
 * Journey: an operator asks for a status report with `/status` and gets one.
 *
 * teamhint rewrites `/status <request>` to `@status <request>`, the coordinator
 * routes it to the research pack, and the run finishes with a report that cites
 * GitHub evidence. The command goes through the dispatch front door and the
 * test checks the exact text the coordinator received, because a command mapped
 * to the wrong hint in cmd/semteams/product_commands.go still starts a research
 * run.
 *
 * Stack: FIXTURE=status-report.yaml, AGENTIC_CONFIG=e2e-flow-bootstrap.json
 * (the scheduled status report rule ships disabled), fresh storage. Run it with
 * `task ui:test:e2e:agentic:status-requested`.
 */

const REQUEST = "status report across semteams and semengine";
const COMMAND = `/status ${REQUEST}`;
const EXPECTED_PROMPT = `@status ${REQUEST}`;

async function send(request: APIRequestContext): Promise<void> {
  const deadline = Date.now() + 60_000;
  let last = "";
  while (Date.now() < deadline) {
    const sent = await request.post("/teams-dispatch/message", {
      data: { content: COMMAND },
    });
    last = `${sent.status()} ${await sent.text()}`;
    if (sent.ok()) return;
    // Only the cold-start 503 is retried (loop projection catching up, #420); anything else fails.
    if (!(sent.status() === 503 && /loop state is not available/.test(last)))
      break;
    await new Promise((r) => setTimeout(r, 1_000));
  }
  throw new Error(`dispatch rejected ${COMMAND}: ${last}`);
}

async function tasks(request: APIRequestContext): Promise<Entry[]> {
  const resp = await request.get("/message-logger/entries?limit=1000");
  if (!resp.ok()) return [];
  return ((await resp.json()) as Entry[]).filter(
    (e) => e.message_type === "agentic.task.v1",
  );
}

// spec: openspec/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
test("/status reaches the coordinator as @status and its research run finishes with an evidence-backed report", async ({
  request,
}) => {
  test.setTimeout(420_000);
  await send(request);

  // The coordinator task carries exactly the rewritten hint.
  let coordinatorTask: Entry | undefined;
  await expect
    .poll(
      async () => {
        coordinatorTask = (await tasks(request)).find(
          (e) =>
            e.raw_data?.payload?.role === "coordinator" &&
            e.raw_data?.payload?.prompt === EXPECTED_PROMPT,
        );
        return coordinatorTask !== undefined;
      },
      {
        timeout: 60_000,
        message: `no coordinator task with prompt ${JSON.stringify(EXPECTED_PROMPT)}`,
      },
    )
    .toBe(true);
  const coordinatorTaskId = coordinatorTask!.raw_data!.payload!.task_id!;

  // That coordinator's loop routes to research and spawns the planner, whose
  // task names the coordinator loop as its parent (research/01 properties).
  let coordinatorLoopId = "";
  let plannerTask: Entry | undefined;
  await expect
    .poll(
      async () => {
        const resp = await request.get("/teams-dispatch/loops");
        if (!resp.ok()) return false;
        const loops = (await resp.json()) as Loop[];
        coordinatorLoopId =
          loops.find((l) => l.task_id === coordinatorTaskId)?.loop_id ?? "";
        if (!coordinatorLoopId) return false;
        plannerTask = (await tasks(request)).find(
          (e) =>
            e.raw_data?.payload?.role === "researcher-research-plan" &&
            JSON.stringify(e.raw_data?.payload).includes(coordinatorLoopId),
        );
        return plannerTask !== undefined;
      },
      {
        timeout: 90_000,
        message:
          "the @status coordinator never spawned a researcher-research-plan task",
      },
    )
    .toBe(true);

  const decisions = await triples(
    request,
    "coordinator.decision.next-action",
  );
  expect(
    decisions
      .filter((t) => t.subject.endsWith(`.${coordinatorLoopId}`))
      .map((t) => t.object),
    "the @status coordinator routed to research",
  ).toEqual(["research"]);

  await expectFinishedStatusReport(request, 200_000);
});
