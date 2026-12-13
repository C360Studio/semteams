import { expect, type APIRequestContext } from "@playwright/test";

/**
 * Shared steps for the chain-pause retry probes (#465,
 * openspec/changes/archive/2026-12-12-chainpause-retry-run, design.md D4). An operator retry
 * starts a new run R keyed by the retry loop's own id, linked to the failed
 * run F by agent.run.parent-entity-id. Each probe proves, from independent
 * reads (graph triples, the loop list, the message logger), that R completes,
 * F stays failed, and the coordinator's answer reaches the original channel as
 * a typed result distinct from the earlier failure message.
 */

export type Loop = {
  loop_id: string;
  task_id: string;
  role?: string;
  state: string;
  result?: string;
};
type Triple = { subject: string; object: unknown };
type Entry = {
  subject: string;
  message_type: string;
  raw_data?: {
    payload?: { type?: string; content?: string; in_reply_to?: string };
  };
};

export async function triples(
  request: APIRequestContext,
  predicate: string,
): Promise<Triple[]> {
  const resp = await request.get(
    `/graph/triples?predicate=${encodeURIComponent(predicate)}&limit=200`,
  );
  expect(resp.ok(), `GET /graph/triples?predicate=${predicate}`).toBe(true);
  return (await resp.json()) as Triple[];
}

export async function listLoops(request: APIRequestContext): Promise<Loop[]> {
  const resp = await request.get("/teams-dispatch/loops");
  return resp.ok() ? ((await resp.json()) as Loop[]) : [];
}

const runSuffix = (loopId: string) => `.chain.agent.execution.${loopId}`;

async function runFact(
  request: APIRequestContext,
  predicate: string,
  runLoopId: string,
): Promise<string> {
  const t = (await triples(request, predicate)).find((x) =>
    x.subject.endsWith(runSuffix(runLoopId)),
  );
  return t ? String(t.object) : "";
}

/** Sends prompt through dispatch and returns the coordinator loop id. */
export async function sendPrompt(
  request: APIRequestContext,
  prompt: string,
): Promise<string> {
  let coordinatorId = "";
  await expect
    .poll(
      async () => {
        const sent = await request.post("/teams-dispatch/message", {
          data: { content: prompt },
        });
        if (!sent.ok()) return false;
        coordinatorId =
          ((await sent.json()) as { in_reply_to?: string }).in_reply_to ?? "";
        return coordinatorId !== "";
      },
      { timeout: 60_000, message: "dispatch never accepted the prompt" },
    )
    .toBe(true);
  return coordinatorId;
}

/** Waits for a loop of role to fail and be paused; returns it. */
export async function waitForPausedFailure(
  request: APIRequestContext,
  role: string,
): Promise<Loop> {
  let failed: Loop | undefined;
  await expect
    .poll(
      async () => {
        failed = (await listLoops(request)).find(
          (l) =>
            l.role === role && l.state !== "complete" && l.state !== "executing",
        );
        if (!failed) return false;
        return (await triples(request, "chain.paused.marker")).some((t) =>
          t.subject.endsWith(`.${failed!.loop_id}`),
        );
      },
      { timeout: 180_000, message: `no ${role} loop failed and paused` },
    )
    .toBe(true);
  return failed!;
}

/** Posts verb=retry for failedLoopId and returns the decision body. */
export async function postRetry(
  request: APIRequestContext,
  failedLoopId: string,
): Promise<void> {
  const decided = await request.post("/teams-loop/chain-pause/decide", {
    data: { failed_loop_id: failedLoopId, verb: "retry", reason: "retry probe" },
    headers: { "X-User-Id": "retry-probe" },
  });
  const body = await decided.text();
  expect(decided.status(), `chain-pause decide: ${body}`).toBe(200);
  expect(JSON.parse(body)).toMatchObject({ verb: "retry", accepted: true });
}

/**
 * Waits for the retry loop (the first new loop of entryRole after the
 * failure) and returns its id, which is also the retry run's key.
 */
export async function retryEntryLoop(
  request: APIRequestContext,
  entryRole: string,
  before: Set<string>,
): Promise<string> {
  let id = "";
  await expect
    .poll(
      async () => {
        id =
          (await listLoops(request)).find(
            (l) => l.role === entryRole && !before.has(l.loop_id),
          )?.loop_id ?? "";
        return id !== "";
      },
      { timeout: 60_000, message: `no retry ${entryRole} loop was spawned` },
    )
    .toBe(true);
  return id;
}

/**
 * Asserts the retry outcome: R is linked to F and completes, F stays failed,
 * and exactly one typed result carrying answerText reaches the original
 * channel, in reply to a coordinator other than the original one and distinct
 * from any message about the failed loop.
 */
export async function expectRetryDelivered(
  request: APIRequestContext,
  opts: {
    coordinatorId: string;
    failedRunLoopId: string;
    failedLoopId: string;
    retryLoopId: string;
    answerText: string;
  },
): Promise<void> {
  const { coordinatorId, failedRunLoopId, failedLoopId, retryLoopId, answerText } =
    opts;
  await expect
    .poll(() => runFact(request, "agent.run.phase", retryLoopId), {
      timeout: 180_000,
      message: `retry run ${retryLoopId} never reached completed`,
    })
    .toBe("completed");
  expect(await runFact(request, "agent.run.parent-entity-id", retryLoopId)).toMatch(
    new RegExp(`${runSuffix(failedRunLoopId).replace(/\./g, "\\.")}$`),
  );
  expect(await runFact(request, "agent.run.phase", failedRunLoopId)).toBe(
    "failed",
  );

  let results: Entry[] = [];
  let channel = "";
  await expect
    .poll(
      async () => {
        const resp = await request.get("/message-logger/entries?limit=1000");
        if (!resp.ok()) return 0;
        const responses = ((await resp.json()) as Entry[]).filter(
          (e) =>
            e.subject.startsWith("user.response.") &&
            e.message_type === "agentic.user_response.v1",
        );
        // The original channel: where dispatch answered the original
        // coordinator ("Task submitted"), user.response.{channel_type}.{id}.
        channel =
          responses.find((e) => e.raw_data?.payload?.in_reply_to === coordinatorId)
            ?.subject ?? "";
        results = responses.filter(
          (e) =>
            e.raw_data?.payload?.type === "result" &&
            (e.raw_data?.payload?.content ?? "").includes(answerText),
        );
        return results.length;
      },
      {
        timeout: 60_000,
        message: "the retried chain's answer was never delivered as a typed result",
      },
    )
    .toBe(1);
  const replyTo = results[0].raw_data?.payload?.in_reply_to ?? "";
  expect(replyTo, "the answer comes from the retry's coordinator").not.toBe(
    coordinatorId,
  );
  expect(replyTo, "the answer is not the failure message").not.toBe(failedLoopId);
  expect(channel, "the original request's channel is known").not.toBe("");
  expect(results[0].subject, "delivered on the original channel").toBe(channel);
}
