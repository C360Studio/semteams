import { test, expect } from "@playwright/test";
import { expectFinishedStatusReport } from "./status_report";

/**
 * Journey: the schedule alone starts a status report, and it finishes.
 *
 * The shipped rule configs/rules/research/10-scheduled-status-report.json is
 * disabled on disk (cmd/semteams/cron_containment_integration_test.go,
 * TestScheduledCronPatternBKillSwitch). The task
 * `ui:test:e2e:agentic:status-scheduled` derives
 * configs/e2e-status-scheduled.gen.json (git ignored), which drops that file
 * from rules_files and carries the same rule inline with `enabled: true` and
 * `schedule: "@every 20s"`. The shipped `cooldown: "20h"` is kept, so the
 * scheduler admits exactly one fire for the life of the stack.
 *
 * This spec sends NOTHING to dispatch. Every loop it sees is started by the
 * cron tick, which is the property under test.
 *
 * Required fixture: test/fixtures/journeys/status-report.yaml
 */

// spec: openspec/specs/research-containment/spec.md#Requirement: Scheduled cron inflight, cooldown, and Pattern-B kill-switch containment
test("an enabled scheduled status report rule starts one research run that completes with its artifact", async ({
  request,
}, testInfo) => {
  test.setTimeout(240_000);

  const { loops, entries, runPhases, artifactPath } =
    await expectFinishedStatusReport(request, 200_000);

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

  await testInfo.attach("scheduled-status-proof", {
    contentType: "application/json",
    body: JSON.stringify(
      {
        loops,
        runPhases,
        cronTask: cronTasks[0].raw_data?.payload,
        artifactPath,
        userResponses: entries.filter((e) =>
          e.subject.startsWith("user.response."),
        ).length,
      },
      null,
      2,
    ),
  });
});
