import { test, expect } from "@playwright/test";
import type { APIRequestContext } from "@playwright/test";
import { expectRetryDelivered } from "./retry-probe";

/**
 * Planner retry probe (#465, openspec/changes/chainpause-retry-run task 4.1;
 * first written for #408): a paused failed run can be retried, the retry runs
 * in a new linked run that completes, and its answer is delivered.
 *
 * run-failed.spec.ts proves the pause: the wedged planner fails at its
 * iteration budget and research/08 stamps chain.paused.marker. The product's
 * retry path is POST /teams-loop/chain-pause/decide with verb=retry
 * (cmd/semteams/chainpause/http.go, decision_handler.go retry): it re-publishes
 * a task for the paused role and stamps chain.decision.resumed-task-id on the
 * run entity. The fixture's planner bucket then serves emit_plan and
 * decide(gather), so the retried planner can complete.
 *
 * Oracle: the decision endpoint's answer, the resumed-task-id triple, and the
 * loop list, each read independently.
 *
 * Required fixture: test/fixtures/journeys/qualify-run-failed-retry.yaml
 * Required config:  configs/e2e-flow-bootstrap.json
 */

type Loop = {
  loop_id: string;
  task_id: string;
  role?: string;
  state: string;
  result?: string;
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

async function listLoops(request: APIRequestContext): Promise<Loop[]> {
  const resp = await request.get("/teams-dispatch/loops");
  return resp.ok() ? ((await resp.json()) as Loop[]) : [];
}

// spec: openspec/changes/chainpause-retry-run/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
test("an operator retry of a paused failed planner completes a linked run and delivers the answer", async ({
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

  // Step 1 — the wedged planner fails and is paused (run-failed's proof).
  let failedPlanner: Loop | undefined;
  await expect
    .poll(
      async () => {
        failedPlanner = (await listLoops(request)).find(
          (l) =>
            l.role === "researcher-research-plan" &&
            l.state !== "complete" &&
            l.state !== "executing",
        );
        if (!failedPlanner) return false;
        return (await triples(request, "chain.paused.marker")).some((t) =>
          t.subject.endsWith(`.${failedPlanner!.loop_id}`),
        );
      },
      { timeout: 120_000, message: "the planner never failed and paused" },
    )
    .toBe(true);

  // Step 2 — operator retry through the product endpoint.
  const decided = await request.post("/teams-loop/chain-pause/decide", {
    data: {
      failed_loop_id: failedPlanner!.loop_id,
      verb: "retry",
      reason: "qualify probe retry",
    },
    headers: { "X-User-Id": "qualify-probe" },
  });
  const decidedBody = await decided.text();
  expect(decided.status(), `chain-pause decide: ${decidedBody}`).toBe(200);
  expect(JSON.parse(decidedBody)).toMatchObject({
    verb: "retry",
    accepted: true,
  });

  let resumedTaskId = "";
  await expect
    .poll(
      async () => {
        const t = (
          await triples(request, "chain.decision.resumed-task-id")
        ).find((x) =>
          x.subject.endsWith(`.chain.agent.execution.${coordinatorId}`),
        );
        resumedTaskId = t ? String(t.object) : "";
        return resumedTaskId !== "";
      },
      {
        timeout: 15_000,
        message: "no chain.decision.resumed-task-id on the run entity",
      },
    )
    .toBe(true);

  // Step 3 — the retried planner is a new loop for the same role that
  // completes with decide(gather), and a gather loop follows it.
  let loops: Loop[] = [];
  await expect
    .poll(
      async () => {
        loops = await listLoops(request);
        return (
          loops.find((l) => l.task_id === resumedTaskId)?.state ?? "not spawned"
        );
      },
      {
        timeout: 120_000,
        message: `retried task ${resumedTaskId} never completed`,
      },
    )
    .toBe("complete");
  const retried = loops.find((l) => l.task_id === resumedTaskId)!;
  expect(retried.role).toBe("researcher-research-plan");
  expect(retried.loop_id).not.toBe(failedPlanner!.loop_id);
  expect((JSON.parse(retried.result!) as { action?: string }).action).toBe(
    "gather",
  );

  await testInfo.attach("retry-loops-before-gather", {
    contentType: "application/json",
    body: JSON.stringify({ loops, failedPlanner, resumedTaskId }, null, 2),
  });

  await expect
    .poll(
      async () =>
        (await listLoops(request)).filter(
          (l) => l.role === "researcher-research-gather",
        ).length,
      {
        timeout: 60_000,
        message:
          "the retried planner's decide(gather) spawned no gather loop (research/02)",
      },
    )
    .toBeGreaterThanOrEqual(1);

  // Step 4 — the retried planner's loop id keys the retry run (design D1).
  // That run completes, stays linked to the failed run, and the coordinator's
  // answer reaches the original channel (#465).
  await expectRetryDelivered(request, {
    coordinatorId,
    failedRunLoopId: coordinatorId,
    failedLoopId: failedPlanner!.loop_id,
    retryLoopId: retried.loop_id,
    answerText: "For IoT edge deployments",
  });
});
