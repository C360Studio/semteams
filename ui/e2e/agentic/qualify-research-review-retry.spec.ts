import { test, expect } from "@playwright/test";
import type { APIRequestContext } from "@playwright/test";

/**
 * Task 4.1 probe (semengine-workload-qualification, #408): research review
 * retry. The first reviewer-research loop answers decide(insufficient);
 * configs/rules/research/05-reviewer-rejected-retry.json re-spawns the planner,
 * the second plan -> gather -> synthesize -> review pass is approved, and the
 * run completes with one terminal reply.
 *
 * Oracle: loop results and task prompts from /teams-dispatch/loops and
 * /message-logger, and agent.run.phase from the graph, read independently.
 *
 * Required fixture: test/fixtures/journeys/qualify-research-review-retry.yaml
 * Required config:  configs/e2e-flow-bootstrap.json
 */

type Loop = {
  loop_id: string;
  task_id: string;
  role?: string;
  state: string;
  result?: string;
};
type Entry = {
  subject: string;
  message_type: string;
  raw_data?: {
    payload?: {
      task_id?: string;
      role?: string;
      prompt?: string;
      in_reply_to?: string;
      type?: string;
    };
  };
};
type Triple = { subject: string; object: unknown };

const PROMPT =
  "Compare MQTT vs NATS for IoT edge deployments — which has lower latency on constrained ARM devices?";

async function triples(
  request: APIRequestContext,
  predicate: string,
): Promise<Triple[]> {
  const resp = await request.get(
    `/graph/triples?predicate=${encodeURIComponent(predicate)}&limit=50`,
  );
  expect(resp.ok(), `GET /graph/triples?predicate=${predicate}`).toBe(true);
  return (await resp.json()) as Triple[];
}

const action = (l: Loop) =>
  l.result ? (JSON.parse(l.result) as { action?: string }).action : undefined;

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
test("a rejected research review re-plans once and the run still completes", async ({
  request,
}, testInfo) => {
  test.setTimeout(300_000);

  let coordinatorId = "";
  await expect
    .poll(
      async () => {
        const sent = await request.post("/teams-dispatch/message", {
          data: { content: PROMPT },
        });
        if (!sent.ok()) return false;
        coordinatorId =
          ((await sent.json()) as { in_reply_to?: string }).in_reply_to ?? "";
        return coordinatorId !== "";
      },
      {
        timeout: 60_000,
        message: "dispatch never accepted the research prompt",
      },
    )
    .toBe(true);

  let loops: Loop[] = [];
  await expect
    .poll(
      async () => {
        const resp = await request.get("/teams-dispatch/loops");
        if (!resp.ok()) return "loops unavailable";
        loops = (await resp.json()) as Loop[];
        return (
          loops.find((l) => l.role === "ops-chain-observer")?.state ??
          "no observer"
        );
      },
      { timeout: 240_000, message: "the run never reached a terminal phase" },
    )
    .toBe("complete");

  const forRole = (role: string) =>
    loops.filter((l) => (l.role || "coordinator") === role);
  const reviewers = forRole("reviewer-research");
  expect(
    reviewers.map(action).sort(),
    "one rejection, then one approval",
  ).toEqual(["approved", "insufficient"]);
  const rejected = reviewers.find((l) => action(l) === "insufficient")!;
  for (const role of [
    "researcher-research-plan",
    "researcher-research-gather",
    "researcher-research-synthesize",
  ]) {
    const ls = forRole(role);
    expect(
      ls,
      `${role}: one pass before and one after the rejection`,
    ).toHaveLength(2);
    for (const l of ls)
      expect(l.state, `${role} ${l.loop_id}`).toBe("complete");
  }

  const entries = (await (
    await request.get("/message-logger/entries?limit=1000")
  ).json()) as Entry[];
  const planTasks = entries.filter(
    (e) =>
      e.message_type === "agentic.task.v1" &&
      e.raw_data?.payload?.role === "researcher-research-plan",
  );
  const retryTasks = planTasks.filter((e) =>
    e.raw_data?.payload?.prompt?.includes(
      `The reviewer-research at loop ${rejected.loop_id} rejected the prior research arc`,
    ),
  );
  expect(
    retryTasks,
    "research/05 re-spawned the planner from the rejecting reviewer",
  ).toHaveLength(1);

  const run = (await triples(request, "agent.run.phase")).filter((t) =>
    t.subject.endsWith(`.chain.agent.execution.${coordinatorId}`),
  );
  expect(run.map((t) => t.object)).toEqual(["completed"]);

  const terminal = forRole("coordinator").find(
    (l) => action(l) === "respond_direct",
  );
  expect(terminal, "the chain-terminal coordinator answered").toBeDefined();
  await expect
    .poll(
      async () =>
        (
          (await (
            await request.get("/message-logger/entries?limit=1000")
          ).json()) as Entry[]
        ).filter(
          (e) =>
            e.message_type === "agentic.user_response.v1" &&
            e.raw_data?.payload?.type === "result" &&
            e.raw_data?.payload?.in_reply_to === terminal!.loop_id,
        ).length,
      {
        timeout: 15_000,
        message: "the terminal coordinator delivered one typed result",
      },
    )
    .toBe(1);

  await testInfo.attach("review-retry-proof", {
    contentType: "application/json",
    body: JSON.stringify(
      { loops, run, retryTask: retryTasks[0].raw_data?.payload?.task_id },
      null,
      2,
    ),
  });
});
