import { test, expect } from "@playwright/test";
import type { APIRequestContext } from "@playwright/test";

/**
 * Task 4.1 probe (semengine-workload-qualification, #408): the SCHEDULED
 * status report runs to a terminal phase.
 *
 * The shipped rule configs/rules/research/10-scheduled-status-report.json is
 * disabled on disk (cmd/semteams/cron_containment_integration_test.go,
 * TestScheduledCronPatternBKillSwitch). The probe config
 * configs/qualify-scheduled-pulse.gen.json (git ignored) drops that file from
 * rules_files and carries the same rule inline with `enabled: true` and
 * `schedule: "@every 20s"`; the shipped `cooldown: "20h"` is kept, so the
 * scheduler admits exactly one fire for the life of the stack.
 *
 * This spec sends NOTHING to dispatch. Every loop it sees is started by the
 * cron tick, which is the property under test.
 *
 * Required fixture: test/fixtures/journeys/status-report.yaml
 * Required config:  configs/qualify-scheduled-pulse.gen.json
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
      name?: string;
      loop_id?: string;
      error?: string;
      content?: string;
    };
  };
};
type Triple = { subject: string; object: unknown };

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

// spec: openspec/specs/research-containment/spec.md#Requirement: Scheduled cron inflight, cooldown, and Pattern-B kill-switch containment
test("an enabled scheduled status report rule starts one research run that completes with its artifact", async ({
  request,
}, testInfo) => {
  test.setTimeout(240_000);

  // The run completes only after reviewer approval (research/07 ->
  // agent-run/03), and the ops observer only after the run is terminal.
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
      {
        timeout: 200_000,
        message: "the scheduled status report run never reached a terminal phase",
      },
    )
    .toBe("complete");

  const runPhases = (await triples(request, "agent.run.phase")).filter((t) =>
    t.subject.includes(".chain.agent.execution."),
  );
  expect(
    runPhases.map((t) => t.object),
    "exactly one run, completed",
  ).toEqual(["completed"]);

  const entries = (await (
    await request.get("/message-logger/entries?limit=1000")
  ).json()) as Entry[];
  const tasks = entries.filter((e) => e.message_type === "agentic.task.v1");
  const coordinatorTasks = tasks.filter(
    (e) => e.raw_data?.payload?.role === "coordinator",
  );
  const cronTasks = coordinatorTasks.filter((e) =>
    e.raw_data?.payload?.prompt?.startsWith(
      "@status Run the scheduled incremental status report",
    ),
  );
  // One fire only: the 20h cooldown holds every later 20s tick.
  expect(
    cronTasks,
    "exactly one cron-started @status coordinator task",
  ).toHaveLength(1);

  const forRole = (role: string) =>
    loops.filter((l) => (l.role || "coordinator") === role);
  for (const role of [
    "researcher-research-plan",
    "researcher-research-gather",
    "researcher-research-synthesize",
    "reviewer-research",
  ]) {
    expect(forRole(role).length, `${role} loops`).toBeGreaterThanOrEqual(1);
    for (const l of forRole(role))
      expect(l.state, `${role} ${l.loop_id}`).toBe("complete");
  }
  const terminal = forRole("coordinator").find(
    (l) =>
      l.result &&
      (JSON.parse(l.result) as { action?: string }).action === "respond_direct",
  );
  expect(
    terminal,
    "the chain-terminal coordinator answered with respond_direct",
  ).toBeDefined();

  const toolResults = entries.filter((e) =>
    e.subject.startsWith("tool.result."),
  );
  const githubReads = toolResults.filter(
    (e) => e.raw_data?.payload?.name === "github_read",
  );
  expect(
    githubReads.length,
    "gather read GitHub evidence via github_read",
  ).toBeGreaterThanOrEqual(1);
  for (const r of githubReads)
    expect(r.raw_data?.payload?.error ?? "").toBe("");

  const synth = forRole("researcher-research-synthesize")[0];
  const artifact = toolResults.filter(
    (e) =>
      e.raw_data?.payload?.name === "emit_research_artifact" &&
      e.raw_data?.payload?.loop_id === synth.loop_id,
  );
  expect(
    artifact,
    "the synthesize loop received one emit_research_artifact result",
  ).toHaveLength(1);
  expect(
    artifact[0].raw_data?.payload?.error ?? "",
    "emit_research_artifact must succeed",
  ).toBe("");
  const paths = await triples(request, "research.artifact.path");
  expect(paths.map((t) => t.subject.endsWith(`.${synth.loop_id}`))).toEqual([
    true,
  ]);
  expect(String(paths[0].object)).toMatch(
    /(?:^|\/)\.?artifacts\/research\/.+\.md$/,
  );

  await testInfo.attach("scheduled-status-proof", {
    contentType: "application/json",
    body: JSON.stringify(
      {
        loops,
        runPhases,
        cronTask: cronTasks[0].raw_data?.payload,
        artifactPath: paths[0],
        userResponses: entries.filter((e) =>
          e.subject.startsWith("user.response."),
        ).length,
      },
      null,
      2,
    ),
  });
});
