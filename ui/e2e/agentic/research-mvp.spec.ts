import { test, expect } from "@playwright/test";
import { assertAnchorBornFirst, RUN_ANCHOR, LOOP_ANCHOR } from "./born_first";

/**
 * Journey: ADR-042 MVP-5 — coordinator → research-category arc →
 * coordinator return path, end-to-end against the MVP roster.
 *
 * Validates the substrate-plus-overlays architecture introduced by
 * ADR-042 §Phase 2 redesign:
 *
 *   - MVP-1 (PR #172): substrate singletons wired by
 *     configs/flow-bootstrap.json (clone: e2e-flow-bootstrap.json).
 *   - MVP-2 (PR #173): category-keyed rule pack in
 *     configs/rules/research/.
 *   - MVP-3 (PR #174): named persona bundles
 *     researcher-research-{plan,gather,synthesize}.
 *   - MVP-4 (PR #175): coordinator persona emits
 *     decide(action="research") instead of legacy delegate_research.
 *   - MVP-5 (this PR): mock-LLM Playwright journey closing the loop.
 *
 * Loop sequence:
 *
 *   Loop 0: coordinator (dispatch) → decide(research)
 *           → rule 01 fires → spawn researcher-research-plan
 *
 *   Loop A: researcher-research-plan → emit_plan → decide(gather)
 *           → rule 02 fires → spawn researcher-research-gather
 *
 *   Loop B: researcher-research-gather → read_loop_result →
 *           web_search → decide(synthesize)
 *           → rule 03 fires → spawn researcher-research-synthesize
 *
 *   Loop C: researcher-research-synthesize → read_loop_result →
 *           emit_research_artifact (rev 1 FULL) → decide(emit)
 *           → rule 04 fires → spawn reviewer-research
 *
 *   Loop D: reviewer-research → read_loop_result → decide(approved)
 *           → rule 07 fires → spawn coordinator (wake-up)
 *
 *   Loop E: coordinator (wake-up) → read_loop_result on Loop D →
 *           decide(respond_direct) → typed dispatch on user.response.*
 *           + rule 03b stamps coordinator.clarification.reply triple.
 *           Terminal — no further rules fire.
 *
 * Validates:
 *   - All SIX loops reach terminal complete state. Recovery rules
 *     05 (reviewer-rejected) and 06 (needs-clarification) are
 *     loaded but do NOT fire (reviewer-research approves rev 1
 *     directly).
 *   - Role distribution proves every rule fired in order:
 *       2 × coordinator                   (Loop 0 + Loop E)
 *       1 × researcher-research-plan      (Loop A — rule 01)
 *       1 × researcher-research-gather    (Loop B — rule 02)
 *       1 × researcher-research-synthesize (Loop C — rule 03)
 *       1 × reviewer-research             (Loop D — rule 04)
 *   - Wire-shape: Loop 0 is dispatch-spawned (default_role=coordinator
 *     resolves it; LoopInfo.role is empty on the wire per
 *     [[feedback_loopinfo_role_omitempty]]); every other loop carries
 *     an explicit role from its publish_agent spawn.
 *   - No approval gate on the research arc.
 *   - No seventh loop appears (settle assertion against accidental
 *     re-fire of rule 07 on the wake-up coordinator's terminal, or
 *     rule 05 on the reviewer's approved terminal).
 *
 * Required fixture: test/fixtures/journeys/research-mvp.yaml
 * Required config: configs/e2e-flow-bootstrap.json (mock-LLM clone
 *   of flow-bootstrap.json — same rule + persona wiring).
 * Compose profile: none beyond the agentic-e2e baseline.
 */

test.describe("ADR-042 MVP-5 — Research category mock-LLM journey", () => {
  test.beforeAll(async ({ request }) => {
    const health = await request.get("/health");
    expect(health.ok(), "Backend not healthy — stack not running?").toBe(true);
  });

  // Six loops, autonomous chain (no approval gate, no recovery). 3
  // minutes covers mock-LLM scheduling jitter; budget kept generous
  // to absorb cold-start latency on slower CI.
  test.setTimeout(180_000);

  // spec: sign-in / Every backend request has a verified person and role
  test("user prompt → full research-category arc → coordinator delivers reply", async ({
    page,
    request,
  }) => {
    // -----------------------------------------------------------------
    // Step 1 — open the Board so the SSE activity stream is connected
    // before any loops appear.
    // -----------------------------------------------------------------
    await page.goto("/");

    await expect(page.getByTestId("connection-status")).toHaveAttribute(
      "data-summary",
      "healthy",
      { timeout: 15000 },
    );
    await expect(page.getByTestId("kanban-board")).toBeVisible();

    // -----------------------------------------------------------------
    // Step 2 — send a research-worthy prompt. The coordinator's decide
    // tool will classify it as action="research" and the rule chain
    // takes over.
    // -----------------------------------------------------------------
    await page.getByTestId("chat-input").fill(
      "Compare MQTT vs NATS for IoT edge deployments — which has lower latency on constrained ARM devices?",
    );
    await page.getByTestId("send-button").click();

    // -----------------------------------------------------------------
    // Step 3 — wait for all SIX loops to reach terminal complete
    // state. Rules involved:
    //   01 (coordinator → researcher-research-plan)
    //   02 (plan → gather)
    //   03 (gather → synthesize)
    //   04 (synthesize → reviewer-research)
    //   07 (reviewer-research approved → wake-up coordinator)
    //   03b (wake-up coordinator respond_direct → audit prose; no spawn)
    // Recovery rules 05 + 06 are loaded but do not fire (reviewer
    // approves rev 1 directly).
    // -----------------------------------------------------------------
    const allTerminal = await pollUntil(async () => {
      const resp = await request.get("/teams-dispatch/loops");
      if (!resp.ok()) return null;
      const list = (await resp.json()) as Array<{ state: string }>;
      // 6 chain loops + 1 ops-chain-observer. The ops rule (ADR-027) fires on
      // the RUN entity reaching a terminal phase, so it spawns after the chain
      // settles and rides in the same loop list.
      if (list.length !== 7) return null;
      return list.every((l) => l.state === "complete") ? list : null;
    }, { timeoutMs: 120_000 });

    expect(
      allTerminal,
      "expected all 6 loops to reach terminal complete state (coordinator dispatch + research arc ×4 + wake-up coordinator)",
    ).toBeTruthy();

    // -----------------------------------------------------------------
    // Step 4 — role distribution proves every rule fired in order.
    //
    // Wire-shape note: dispatch-spawned loops ride on
    // dispatch.default_role and don't get their role stamped back
    // onto the LoopInfo wire JSON; rule-spawned loops do. So Loop 0
    // (the dispatch coordinator) has empty role on the wire, and the
    // wake-up coordinator (Loop E — rule 07 publish_agent) carries
    // role="coordinator" explicitly.
    //
    // Expected role distribution (after default_role resolution to
    // "coordinator" for the empty-role dispatch loop):
    //   2 × coordinator                    (Loop 0 dispatch + Loop E rule 07)
    //   1 × researcher-research-plan       (Loop A — rule 01)
    //   1 × researcher-research-gather     (Loop B — rule 02)
    //   1 × researcher-research-synthesize (Loop C — rule 03)
    //   1 × reviewer-research              (Loop D — rule 04)
    // -----------------------------------------------------------------
    const finalLoops = await request
      .get("/teams-dispatch/loops")
      .then((r) => r.json()) as Array<{
        loop_id: string;
        task_id: string;
        role: string;
        state: string;
        result?: string;
        pending_approval?: { tool_name?: string } | null;
      }>;

    const dispatchLoops = finalLoops.filter((l) => l.task_id.startsWith("dispatch-"));
    expect(
      dispatchLoops.length,
      `expected exactly 1 dispatch-spawned coordinator loop (Loop 0); got ${dispatchLoops.length}`,
    ).toBe(1);

    const expectedDefaultRole = "coordinator";
    const roles = finalLoops.map((l) => l.role || expectedDefaultRole);
    const coordinatorCount = roles.filter((r) => r === "coordinator").length;
    const planCount = roles.filter((r) => r === "researcher-research-plan").length;
    const gatherCount = roles.filter((r) => r === "researcher-research-gather").length;
    const synthesizeCount = roles.filter((r) => r === "researcher-research-synthesize").length;
    const reviewerCount = roles.filter((r) => r === "reviewer-research").length;

    expect(
      coordinatorCount,
      `expected 2 coordinator loops (Loop 0 dispatch + Loop E rule 07 wake-up), got roles=${JSON.stringify(roles)}. Missing → rule 07 (research/07-reviewer-approved-to-coordinator) did not fire on reviewer-research(approved).`,
    ).toBe(2);
    expect(
      planCount,
      `expected 1 researcher-research-plan loop (Loop A via rule 01), got roles=${JSON.stringify(roles)}. Missing → rule 01 (research/01-coordinator-research-spawn) did not fire on coordinator(research).`,
    ).toBe(1);
    expect(
      gatherCount,
      `expected 1 researcher-research-gather loop (Loop B via rule 02), got roles=${JSON.stringify(roles)}. Missing → rule 02 (research/02-plan-to-gather) did not fire.`,
    ).toBe(1);
    expect(
      synthesizeCount,
      `expected 1 researcher-research-synthesize loop (Loop C via rule 03), got roles=${JSON.stringify(roles)}. Missing → rule 03 (research/03-gather-to-synthesize) did not fire.`,
    ).toBe(1);
    expect(
      reviewerCount,
      `expected 1 reviewer-research loop (Loop D via rule 04), got roles=${JSON.stringify(roles)}. Missing → rule 04 (research/04-synthesize-to-reviewer) did not fire.`,
    ).toBe(1);

    // -----------------------------------------------------------------
    // Step 5 — no approval gate. The research arc is fully
    // autonomous: chain reaches terminal → coordinator wakes →
    // delivers reply. No human-in-the-loop step.
    // -----------------------------------------------------------------
    const stillPendingAny = finalLoops.find(
      (l) => l.pending_approval != null,
    );
    expect(
      stillPendingAny,
      "no loop should ever require approval — research-category arc is autonomous under the MVP roster",
    ).toBeUndefined();

    // -----------------------------------------------------------------
    // Step 6 — settle assertion: no seventh loop appears. Two
    // regressions this catches:
    //   (a) rule 07 accidentally re-firing on its own wake-up
    //       coordinator's terminal — would loop infinitely;
    //   (b) rule 05 mis-firing on reviewer-research approved (rather
    //       than insufficient) — would spawn a recovery
    //       researcher-research-plan and produce 7+ loops.
    // -----------------------------------------------------------------
    await new Promise((r) => setTimeout(r, 2000));
    const settledList = await request
      .get("/teams-dispatch/loops")
      .then((r) => r.json()) as unknown[];
    expect(
      settledList.length,
      "no eighth loop should appear — rule 07 must not re-fire on the wake-up coordinator's terminal, rule 05 must not fire on approved (only on insufficient), and the ops observer must fire exactly once per run rather than once per terminal loop",
    ).toBe(7);

    // The ops observer must be present and clean. A truncated one means the
    // mock served it an off-allowlist decide (its fixture bucket is missing or
    // its match fingerprint drifted), which would also mean it burned its full
    // iteration budget on every journey in the suite.
    const opsLoops = (settledList as Array<{ role?: string; state?: string }>)
      .filter((l) => l.role === "ops-chain-observer");
    expect(
      opsLoops.length,
      "expected exactly one ops-chain-observer loop — the ops rule fires once per run, on the run entity's terminal phase",
    ).toBe(1);
    expect(
      opsLoops[0]?.state,
      "ops-chain-observer must reach complete. `failed` with reason=max_iterations means it never called decide and burned its whole budget hydrating — that is how the framework surfaces exhaustion (NOT `truncated`), and it is what the real-LLM smoke on 2026-08-20 hit",
    ).toBe("complete");

    // -----------------------------------------------------------------
    // Step 7 — emit_research_artifact proof + origin-coordinator terminal
    // delivery proof.
    //   (a) The synthesize loop must receive a succeeding ToolResult from
    //       emit_research_artifact and stamp research.artifact.path +
    //       research.artifact.revision on its loop entity.
    //   (b) The wake-up coordinator (rule 07) must inherit the origin
    //       run_id, correlate to the reviewer loop via parent_loop_id and
    //       related_loops.terminal, and publish exactly one typed
    //       agentic.user_response.v1 result back onto the origin HTTP
    //       channel (user.response.<channel_type>.<channel_id>) with no
    //       intermediate loop leaking onto that channel.
    // -----------------------------------------------------------------
    const rootCoordinator = dispatchLoops[0];
    expect(rootCoordinator?.loop_id, "expected dispatch root coordinator loop_id").toBeTruthy();
    const synthesisLoop = finalLoops.find((l) => l.role === "researcher-research-synthesize");
    expect(synthesisLoop?.loop_id, "expected researcher-research-synthesize loop").toBeTruthy();
    const reviewerLoop = finalLoops.find((l) => l.role === "reviewer-research");
    expect(reviewerLoop?.loop_id, "expected reviewer-research loop").toBeTruthy();
    const terminalCoordinator = finalLoops.find(
      (loop) =>
        loop.role === "coordinator" &&
        !loop.task_id.startsWith("dispatch-") &&
        loop.result?.includes('"action":"respond_direct"'),
    );
    expect(
      terminalCoordinator?.loop_id,
      "expected the terminal respond_direct coordinator loop",
    ).toBeTruthy();

    type LoggedMessageEntry = {
      subject: string;
      message_type: string;
      raw_data?: {
        payload?: {
          loop_id?: string;
          task_id?: string;
          role?: string;
          run_id?: string;
          parent_loop_id?: string;
          channel_type?: string;
          channel_id?: string;
          user_id?: string;
          type?: string;
          content?: string;
          in_reply_to?: string;
          name?: string;
          error?: string;
          metadata?: {
            "agent.decide.action_allowlist"?: string[];
            "agent.related_loops"?: Record<string, string>;
          };
        };
      };
    };

    const allMessages = await pollUntil(async () => {
      const respResp = await request.get("/message-logger/entries?limit=500");
      expect(respResp.ok(), "/message-logger/entries returned non-OK").toBe(true);
      const entries = (await respResp.json()) as LoggedMessageEntry[];
      return entries.some(
        (entry) =>
          entry.subject.startsWith("user.response.") &&
          entry.raw_data?.payload?.in_reply_to === terminalCoordinator?.loop_id,
      )
        ? entries
        : null;
    }, { timeoutMs: 10_000 });
    expect(
      allMessages,
      "expected at least one typed dispatch.user.response publish correlated to the terminal coordinator",
    ).toBeTruthy();
    const messages = allMessages!;

    // (7a) Artifact emission proof on researcher-research-synthesize.
    const artifactResults = messages.filter(
      (entry) =>
        entry.subject.startsWith("tool.result.") &&
        entry.raw_data?.payload?.name === "emit_research_artifact" &&
        entry.raw_data?.payload?.loop_id === synthesisLoop?.loop_id,
    );
    expect(
      artifactResults,
      "the synthesize loop must receive its emit_research_artifact ToolResult",
    ).toHaveLength(1);
    const artifactResult = artifactResults[0].raw_data!.payload!;
    expect(artifactResult.error ?? "", "emit_research_artifact must succeed").toBe("");
    const artifactMeta = JSON.parse(artifactResult.content!) as {
      loop_id: string;
      loop_entity_id: string;
      revision: number;
      payload_subject: string;
    };
    expect(artifactMeta.revision).toBe(1);
    expect(artifactMeta.loop_entity_id.endsWith(`.${synthesisLoop!.loop_id}`)).toBe(true);
    const artifactPaths = await fetchTriples(request, {
      predicate: "research.artifact.path",
      limit: 10,
    });
    expect(artifactPaths).toHaveLength(1);
    expect(artifactPaths[0].subject).toBe(artifactMeta.loop_entity_id);
    expect(String(artifactPaths[0].object)).toMatch(/(?:^|\/)\.?artifacts\/research\/.+\.md$/);

    // (7b) Origin-coordinator task lineage & terminal channel delivery proof.
    const taskEntries = messages.filter((entry) => entry.message_type === "agentic.task.v1");
    const rootTasks = taskEntries.filter(
      (entry) => entry.raw_data?.payload?.task_id === rootCoordinator.task_id,
    );
    const terminalTasks = taskEntries.filter(
      (entry) => entry.raw_data?.payload?.task_id === terminalCoordinator!.task_id,
    );
    expect(rootTasks, "expected root dispatch task message").toHaveLength(1);
    expect(terminalTasks, "expected exactly one terminal wake-up task message").toHaveLength(1);
    const rootTask = rootTasks[0].raw_data!.payload!;
    const terminalTask = terminalTasks[0].raw_data!.payload!;
    expect(rootTask.loop_id).toBe(rootCoordinator.loop_id);
    expect(rootTask.channel_type).toBe("http");
    expect(rootTask.channel_id).toBeTruthy();
    expect(rootTask.user_id).toMatch(/\.semteams\.work\.person\.local-operator$/);
    expect(terminalTask.run_id).toBe(rootCoordinator.loop_id);
    expect(terminalTask.parent_loop_id).toBe(reviewerLoop!.loop_id);
    expect(terminalTask.metadata?.["agent.decide.action_allowlist"]).toEqual([
      "respond_direct",
      "ask_user",
    ]);
    expect(terminalTask.metadata?.["agent.related_loops"]?.terminal).toBe(reviewerLoop!.loop_id);

    const delivered = messages.filter((entry) => entry.subject.startsWith("user.response."));
    expect(delivered.every((entry) => entry.message_type === "agentic.user_response.v1")).toBe(true);
    const results = delivered.filter((entry) => entry.raw_data?.payload?.type === "result");
    expect(
      results,
      "only the terminal coordinator may produce a result; submission status remains separate",
    ).toHaveLength(1);
    const terminalReply = results[0];
    const replyPayload = terminalReply.raw_data!.payload!;
    expect(replyPayload).toMatchObject({
      type: "result",
      in_reply_to: terminalCoordinator!.loop_id,
      channel_type: rootTask.channel_type,
      channel_id: rootTask.channel_id,
      user_id: rootTask.user_id,
    });
    expect(terminalReply.subject).toBe(
      `user.response.${rootTask.channel_type}.${rootTask.channel_id}`,
    );
    expect(
      replyPayload.content,
      "the response correlated to the terminal coordinator must carry its user-facing result",
    ).toContain("For IoT edge deployments");
    const routedResults = messages.filter(
      (entry) =>
        entry.subject === terminalReply.subject &&
        ["result", "prompt"].includes(entry.raw_data?.payload?.type ?? ""),
    );
    expect(
      routedResults,
      "no intermediate loop or duplicate result may leak onto the original channel",
    ).toHaveLength(1);
    expect(routedResults[0].raw_data?.payload?.in_reply_to).toBe(terminalCoordinator!.loop_id);

    // -----------------------------------------------------------------
    // Step 8 — ADR-053 Phase 4a: the single run entity reached `completed`
    // and carries agent.run.origin-entity-id pointing to the root
    // coordinator loop entity.
    // -----------------------------------------------------------------
    const runPhaseTriples = await pollUntil(async () => {
      const phases = await fetchTriples(request, {
        predicate: "agent.run.phase",
        limit: 20,
      });
      const chainPhases = phases.filter((t) =>
        String(t.subject ?? "").includes("chain.agent.execution."),
      );
      const objs = chainPhases.map((t) => String(t.object));
      if (objs.includes("completed") || objs.includes("failed")) return chainPhases;
      return null;
    }, { timeoutMs: 30_000 });
    expect(
      runPhaseTriples,
      "agent.run.phase never reached a terminal on the run entity (run stuck in dispatched/executing)",
    ).toBeTruthy();
    expect(
      runPhaseTriples,
      "terminal handoff reuses the single run anchor instead of minting another",
    ).toHaveLength(1);
    const runSubject = String(runPhaseTriples![0].subject);
    expect(String(runPhaseTriples![0].object), "run must reach completed (ADR-053 Phase 4a)").toBe(
      "completed",
    );
    const runParts = runSubject.split(".");
    expect(runParts).toHaveLength(6);
    expect(runParts.slice(2)).toEqual(["chain", "agent", "execution", rootCoordinator.loop_id]);

    const origins = await fetchTriples(request, {
      predicate: "agent.run.origin-entity-id",
      limit: 20,
    });
    expect(origins).toHaveLength(1);
    expect(origins[0]).toMatchObject({
      subject: runSubject,
      object: [...runParts.slice(0, 2), "agentic-loop", "agent", "execution", rootCoordinator.loop_id].join("."),
    });

    // BORN-FIRST gate (ADR-055/056 must-exist flip, semteams#222) — TWO anchors.
    // (1) Run anchor: research/07 stamps agent.run.outcome=success on the
    //     chain.execution run anchor; prove it was born by the lifecycle Manager
    //     (carries agent.run.phase), not auto-vivified by the outcome marker.
    await assertAnchorBornFirst(request, {
      markerPredicate: "agent.run.outcome",
      markerObject: "success",
      envelopePredicate: RUN_ANCHOR.envelope,
      anchorSubstr: RUN_ANCHOR.substr,
      label: "research/07 run-outcome marker (run anchor)",
    });
    // (2) Plan-loop anchor: research/03a stamps research.gather.completed-subtopic
    //     onto the PLANNER's loop entity (agent.lineage.plan-loop-entity-id →
    //     agentic-loop.agent.execution.*); prove that loop was born by the
    //     agentic-loop graph writer (carries agent.loop.role spawn-identity), not
    //     auto-vivified by the gather marker.
    await assertAnchorBornFirst(request, {
      markerPredicate: "research.gather.completed-subtopic",
      envelopePredicate: LOOP_ANCHOR.envelope,
      anchorSubstr: LOOP_ANCHOR.substr,
      label: "research/03a gather.completed_subtopic (plan-loop anchor)",
    });

    // -----------------------------------------------------------------
    // Step 9 — Raw-evidence UI inspection (RunEvidencePanel). Proves the
    // terminal user.response payload is inspectable from the root task's
    // child loop evidence drawer in the UI.
    // -----------------------------------------------------------------
    await page.goto(`/?task=${rootCoordinator.loop_id}`);
    await expect(page.getByTestId("task-detail-panel")).toBeVisible();
    const child = page.locator(
      `[data-testid="child-item"][data-loop-id="${terminalCoordinator!.loop_id}"]`,
    );
    await expect(child).toBeVisible({ timeout: 10_000 });
    await child.click();
    await expect(child).toHaveAttribute("aria-pressed", "true");
    await page.getByRole("tab", { name: "Evidence", exact: true }).click();
    const panel = page.getByTestId("run-evidence-panel");
    await panel.locator("summary", { hasText: "Message log" }).click();
    const row = panel.getByTestId("trace-row").filter({ hasText: terminalReply.subject });
    await expect(row).toHaveCount(1, { timeout: 10_000 });
    await row.getByRole("button").click();
    const body = row.getByTestId("trace-row-expanded");
    await expect(body).toBeVisible();
    const rendered = JSON.parse(await body.innerText()) as { payload: unknown };
    expect(rendered.payload).toEqual(replyPayload);
  });
});

/**
 * fetchTriples — read graph triples via GET /graph/triples (ADR-053 Phase 4a
 * run-phase assertion). Mirrors the helper in the other agentic journeys.
 */
async function fetchTriples(
  request: import("@playwright/test").APIRequestContext,
  params: { subject?: string; predicate?: string; limit?: number },
): Promise<Array<{ subject?: string; object?: unknown }>> {
  const query = new URLSearchParams();
  if (params.subject) query.set("subject", params.subject);
  if (params.predicate) query.set("predicate", params.predicate);
  if (params.limit) query.set("limit", String(params.limit));
  const resp = await request.get(`/graph/triples?${query.toString()}`);
  if (!resp.ok()) {
    throw new Error(
      `GET /graph/triples?${query.toString()} returned ${resp.status()}`,
    );
  }
  return (await resp.json()) as Array<{ subject?: string; object?: unknown }>;
}

/**
 * pollUntil — race a polling fn against a deadline.
 * Returns the fn's value on success, or null on deadline.
 */
async function pollUntil<T>(
  fn: () => Promise<T | null>,
  opts: { timeoutMs: number; intervalMs?: number },
): Promise<T | null> {
  const deadline = Date.now() + opts.timeoutMs;
  const interval = opts.intervalMs ?? 250;
  while (Date.now() < deadline) {
    const result = await fn();
    if (result != null) return result;
    await new Promise((r) => setTimeout(r, interval));
  }
  return null;
}
