import { test, expect } from "@playwright/test";
import {
  expectRetryDelivered,
  listLoops,
  postRetry,
  retryEntryLoop,
  sendPrompt,
  triples,
  waitForPausedFailure,
} from "./retry-probe";

/**
 * Gather retry probe (#465, openspec/changes/chainpause-retry-run task 4.2).
 *
 * A research gather fails at its iteration budget and research/08 pauses it.
 * Retrying the gather alone could not join a plan in a new run (research/02,
 * 03a, 03b key the join on the plan loop), so the retry restarts at planning
 * in a linked run: a new planner fans out, its gather records the completed
 * subtopic on that planner (03a), synthesis and review follow, and the
 * coordinator's answer is delivered.
 *
 * Oracle: the loop list, graph triples and the message logger, each read
 * independently of the decision handler.
 *
 * Required fixture: test/fixtures/journeys/qualify-gather-failed-retry.yaml
 * Required config:  configs/e2e-flow-bootstrap.json
 */

const PROMPT =
  "Compare MQTT vs NATS for IoT edge deployments — which has lower latency on constrained ARM devices?";

// spec: openspec/changes/chainpause-retry-run/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
test("an operator retry of a paused failed gather restarts from planning in a linked run and delivers the answer", async ({
  request,
}, testInfo) => {
  test.setTimeout(420_000);

  const coordinatorId = await sendPrompt(request, PROMPT);
  const failedGather = await waitForPausedFailure(
    request,
    "researcher-research-gather",
  );
  const before = new Set((await listLoops(request)).map((l) => l.loop_id));

  await postRetry(request, failedGather.loop_id);
  const retryPlanner = await retryEntryLoop(
    request,
    "researcher-research-plan",
    before,
  );

  // The retry planner's own fan-out joins on it: its gather stamps the
  // completed subtopic on the retry planner (research/03a).
  await expect
    .poll(
      async () =>
        (await triples(request, "research.gather.completed-subtopic")).filter(
          (t) => t.subject.endsWith(`.${retryPlanner}`),
        ).length,
      {
        timeout: 120_000,
        message: "the retry planner's gather never joined on it (research/03a)",
      },
    )
    .toBe(1);

  await testInfo.attach("gather-retry-loops", {
    contentType: "application/json",
    body: JSON.stringify(
      { loops: await listLoops(request), failedGather, retryPlanner },
      null,
      2,
    ),
  });

  await expectRetryDelivered(request, {
    coordinatorId,
    failedRunLoopId: coordinatorId,
    failedLoopId: failedGather.loop_id,
    retryLoopId: retryPlanner,
    answerText: "For IoT edge deployments",
  });
});
