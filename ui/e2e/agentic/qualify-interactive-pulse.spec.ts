import { test, expect } from "@playwright/test";
import type { APIRequestContext } from "@playwright/test";

/**
 * Task 4.1 probe (semengine-workload-qualification, #408): the interactive
 * `/status` operator command, as openspec/specs/status-report-github-read
 * "Status report execution via the research pack and `/status` operator
 * command" states it: teamhint rewrites `/status <request>` to
 * `@status <request>`, and the coordinator routes it to the research pack,
 * spawning researcher-research-plan.
 *
 * Review round 1 on PR #462 (issuecomment-7656871393): the chip spec sends no
 * message and the scheduled probe starts from a formed @status prompt, so a
 * mis-mapped token (e.g. status -> @research in
 * cmd/semteams/product_commands.go) passed both. This probe sends the slash
 * command through the dispatch front door and checks the exact text the
 * coordinator received.
 *
 * Stack: FIXTURE=status-report.yaml, AGENTIC_CONFIG=e2e-flow-bootstrap.json
 * (the scheduled status report rule ships disabled), fresh storage.
 */

const REQUEST = "qualify-408 interactive status report across semteams and semengine";
const COMMAND = `/status ${REQUEST}`;
const EXPECTED_PROMPT = `@status ${REQUEST}`;

type Loop = { loop_id: string; task_id: string; role?: string; state: string };
type Entry = {
  message_type: string;
  raw_data?: {
    payload?: Record<string, unknown> & {
      role?: string;
      prompt?: string;
      task_id?: string;
    };
  };
};

async function send(request: APIRequestContext): Promise<void> {
  const deadline = Date.now() + 60_000;
  let last = "";
  while (Date.now() < deadline) {
    const sent = await request.post("/teams-dispatch/message", {
      data: { content: COMMAND },
    });
    last = `${sent.status()} ${await sent.text()}`;
    if (sent.ok()) return;
    // Only the cold-start 503 is retried (README §4.1); anything else fails.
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
test("/status reaches the coordinator as @status and spawns that coordinator's research planner", async ({
  request,
}) => {
  test.setTimeout(180_000);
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

  const decisions = (await (
    await request.get(
      `/graph/triples?predicate=${encodeURIComponent("coordinator.decision.next-action")}&limit=50`,
    )
  ).json()) as { subject: string; object: unknown }[];
  expect(
    decisions
      .filter((t) => t.subject.endsWith(`.${coordinatorLoopId}`))
      .map((t) => t.object),
    "the @status coordinator routed to research",
  ).toEqual(["research"]);
});
