import { test } from "@playwright/test";
import {
  expectRetryDelivered,
  listLoops,
  postRetry,
  retryEntryLoop,
  sendPrompt,
  waitForPausedFailure,
} from "./retry-probe";

/**
 * Autoresearch retry probe (#465, openspec/changes/chainpause-retry-run task 4.3).
 *
 * A propose loop fails at its iteration budget; autoresearch/11 pauses it and
 * the original coordinator answers the failure (rule 19). The retry restarts at
 * autoresearch-baseline in a linked run R whose baseline writes cap and
 * baseline to run(R), so the iteration loop runs on R. The reviewer's approval
 * is stamped on loop(R) (rule 14) and only rule 15b, keyed on the self-rooted
 * baseline, wakes a coordinator for it: without 15b R never completes and no
 * answer is delivered.
 *
 * Oracle: the loop list, graph triples and the message logger, each read
 * independently of the decision handler.
 *
 * Required fixture: test/fixtures/journeys/qualify-autoresearch-failed-retry.yaml
 * Required config:  configs/e2e-flow-bootstrap.json
 */

const PROMPT =
  "Optimize the wallclock of go test ./... on this repo, cap 2 iterations.";

// spec: openspec/changes/chainpause-retry-run/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
test("an operator retry of a paused failed propose restarts at baseline in a linked run and delivers the answer", async ({
  request,
}, testInfo) => {
  test.setTimeout(420_000);

  const coordinatorId = await sendPrompt(request, PROMPT);
  const failedPropose = await waitForPausedFailure(request, "autoresearch-propose");
  const before = new Set((await listLoops(request)).map((l) => l.loop_id));

  await postRetry(request, failedPropose.loop_id);
  const retryBaseline = await retryEntryLoop(
    request,
    "autoresearch-baseline",
    before,
  );

  await expectRetryDelivered(request, {
    coordinatorId,
    failedRunLoopId: coordinatorId,
    failedLoopId: failedPropose.loop_id,
    retryLoopId: retryBaseline,
    answerText: "Optimized `go test ./...` from 1.20s to 0.85s",
  });

  await testInfo.attach("autoresearch-retry-loops", {
    contentType: "application/json",
    body: JSON.stringify(
      { loops: await listLoops(request), failedPropose, retryBaseline },
      null,
      2,
    ),
  });
});
