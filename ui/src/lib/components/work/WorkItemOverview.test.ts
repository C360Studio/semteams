import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/svelte";
import userEvent from "@testing-library/user-event";
import type { LoopTrajectory } from "$lib/types/agent";
import type { TaskInfo } from "$lib/types/task";

function makeEmptyTrajectory(loopId: string): LoopTrajectory {
  return {
    schema_version: "v1",
    loop_id: loopId,
    coverage: "observed",
    terminal_observed: false,
    observed_totals: {
      facts: 0,
      tokens_in: 0,
      tokens_out: 0,
      elapsed_ms: 0,
      message_count: 0,
      tool_count: 0,
      url_count: 0,
      model_requests: 0,
      model_completions: 0,
      tool_requests: 0,
      tool_completions: 0,
      context_compactions: 0,
      terminal_observations: 0,
      requested_observations: 0,
      completed_observations: 0,
      failed_observations: 0,
      cancelled_observations: 0,
    },
    facts: [],
  };
}

const mockTaskStore = vi.hoisted(() => ({
  tasks: [] as TaskInfo[],
}));

vi.mock("$lib/stores/taskStore.svelte", () => ({
  taskStore: mockTaskStore,
}));

vi.mock("$lib/services/agentApi", () => ({
  agentApi: {
    sendMessage: vi.fn().mockResolvedValue({ content: "ok" }),
    cancelLoop: vi.fn().mockResolvedValue({ loop_id: "loop-1", signal: "pause", status: "sent" }),
    submitApproval: vi.fn().mockResolvedValue({
      loop_id: "loop-1",
      decision: "approve",
      accepted: true,
      timestamp: "2026-04-29T11:00:00Z",
    }),
    getLoopTrajectory: vi.fn().mockImplementation((loopId: string) => Promise.resolve(makeEmptyTrajectory(loopId))),
  },
  AgentApiError: class AgentApiError extends Error {
    statusCode: number;
    constructor(message: string, statusCode: number) {
      super(message);
      this.name = "AgentApiError";
      this.statusCode = statusCode;
    }
  },
}));

vi.mock("$lib/services/runStatusApi", () => ({
  getTriples: vi.fn().mockResolvedValue([]),
}));

vi.mock("$lib/services/messageLoggerApi", () => ({
  messageLoggerApi: {
    fetchEntries: vi.fn().mockResolvedValue([]),
  },
  entryMentionsLoop: vi.fn(() => false),
  classifyEntry: vi.fn(() => "other"),
}));

import WorkItemOverview from "./WorkItemOverview.svelte";
import { agentApi } from "$lib/services/agentApi";
import { getTriples } from "$lib/services/runStatusApi";
import { makeItem, makeRun } from "../../../test-utils/work";
import type { LinkedRunsState } from "$lib/utils/workView";
import type { WorkItem } from "$lib/types/work";

beforeEach(() => {
  mockTaskStore.tasks = [];
  vi.clearAllMocks();
});

function renderOverview(
  overrides: { item?: WorkItem; linkedRuns?: LinkedRunsState; onloadruns?: () => void; onclose?: () => void } = {},
) {
  const props = {
    item: overrides.item ?? makeItem(),
    linkedRuns: overrides.linkedRuns ?? ({ status: "idle" } as LinkedRunsState),
    onloadruns: overrides.onloadruns ?? vi.fn(),
    onclose: overrides.onclose ?? vi.fn(),
  };
  return { ...render(WorkItemOverview, { props }), props };
}

describe("WorkItemOverview facts", () => {
  it("shows purpose, owner, priority, milestone and labels", () => {
    renderOverview({
      item: makeItem({
        ref: "acme/widgets#7",
        number: 7,
        title: "Ship the widget",
        body_excerpt: "Customers keep asking for widgets.",
        assignees: ["coby"],
        priority: "P1",
        milestone: "v0.3.0",
        labels: ["type:feature", "area:ui"],
      }),
    });

    expect(screen.getByRole("heading", { name: "acme/widgets#7" })).toBeInTheDocument();
    expect(screen.getByText("Ship the widget")).toBeInTheDocument();
    expect(screen.getByTestId("overview-purpose")).toHaveTextContent("Customers keep asking for widgets.");
    expect(screen.getByTestId("overview-owner")).toHaveTextContent("coby");
    expect(screen.getByTestId("overview-priority")).toHaveTextContent("P1");
    expect(screen.getByTestId("overview-milestone")).toHaveTextContent("v0.3.0");
    expect(screen.getByTestId("overview-labels")).toHaveTextContent("type:feature, area:ui");
  });

  it("says so when owner, priority and milestone are not set", () => {
    renderOverview();

    expect(screen.getByTestId("overview-owner")).toHaveTextContent("unassigned");
    expect(screen.getByTestId("overview-priority")).toHaveTextContent("not set");
    expect(screen.getByTestId("overview-milestone")).toHaveTextContent("none");
  });

  it("lists dependencies with where each came from", () => {
    renderOverview({
      item: makeItem({
        dependencies: [
          { ref: "acme/widgets#3", source: "blocked-by" },
          { ref: "acme/widgets#4", source: "task-list" },
        ],
      }),
    });

    const dependencies = screen.getByTestId("overview-dependencies");
    expect(dependencies).toHaveTextContent("acme/widgets#3 (blocked by)");
    expect(dependencies).toHaveTextContent("acme/widgets#4 (task list)");
  });

  it("renders delivery context as pull requests, none, or unknown with its reason", () => {
    const { unmount } = renderOverview({
      item: makeItem({
        delivery: {
          state: "known",
          value: [{ ref: "acme/widgets#20", title: "feat: widget", state: "open" }],
        },
      }),
    });
    expect(screen.getByTestId("overview-delivery")).toHaveTextContent("acme/widgets#20");
    expect(screen.getByTestId("overview-delivery")).toHaveTextContent("feat: widget");
    unmount();

    const none = renderOverview({ item: makeItem({ delivery: { state: "none" } }) });
    expect(screen.getByTestId("overview-delivery")).toHaveTextContent("no linked pull requests");
    none.unmount();

    renderOverview({
      item: makeItem({ delivery: { state: "unknown", reason: "source does not supply linked pull requests" } }),
    });
    const delivery = screen.getByTestId("overview-delivery");
    expect(delivery).toHaveAttribute("data-state", "unknown");
    expect(delivery).toHaveTextContent("unknown");
    expect(delivery).toHaveTextContent("source does not supply linked pull requests");
  });

  it("renders builder baton, review SHA parity, and decision/hold gates with known, none, and unknown states", () => {
    const { unmount } = renderOverview({
      item: makeItem({
        labels: ["status:needs-decision"],
        dependencies: [{ ref: "acme/widgets#3", source: "blocked-by" }],
        delivery: {
          state: "known",
          value: [
            {
              ref: "acme/widgets#20",
              state: "open",
              draft: true,
              branch: "claude/gh7-widget",
              head_sha: "a1b2c3d",
              implemented_by: "claude",
              stop_point: "Awaiting owner ruling on API shape",
              review_request: { sha: "9988776", reviewer_lane: "svelte-reviewer" },
              review_record: {
                sha: "9988776",
                verdict: "pass",
                reviewer_lane: "svelte-reviewer",
                reviewed_by: "codex (svelte-reviewer)",
              },
            },
          ],
        },
      }),
    });

    const claim = screen.getByTestId("overview-claim");
    expect(claim).toHaveAttribute("data-state", "known");
    expect(claim).toHaveTextContent("claude (claude draft PR)");
    expect(claim).toHaveTextContent("acme/widgets#20");
    expect(screen.getByTestId("overview-claim-stop-point")).toHaveTextContent("Awaiting owner ruling on API shape");

    const review = screen.getByTestId("overview-review");
    expect(review).toHaveAttribute("data-state", "known");
    expect(review).toHaveTextContent("stale");
    expect(screen.getByTestId("overview-review-shas")).toHaveTextContent("HEAD a1b2c3d");
    expect(screen.getByTestId("overview-review-shas")).toHaveTextContent("recorded 9988776");
    expect(review).toHaveTextContent("codex (svelte-reviewer)");

    const gate = screen.getByTestId("overview-gate");
    expect(gate).toHaveAttribute("data-state", "known");
    expect(gate).toHaveTextContent("status:needs-decision (owner docket)");
    expect(gate).toHaveTextContent("blocked by acme/widgets#3");
    unmount();

    renderOverview({ item: makeItem({ delivery: { state: "none" } }) });
    expect(screen.getByTestId("overview-claim")).toHaveTextContent("unclaimed");
    expect(screen.getByTestId("overview-review")).toHaveTextContent("no active pull request review");
    expect(screen.getByTestId("overview-gate")).toHaveTextContent("no hold gate");
  });

  it("closes from its button, which names the item it closes", async () => {
    const user = userEvent.setup();
    const { props } = renderOverview();

    await user.click(screen.getByRole("button", { name: /^Close\s*overview of acme\/widgets#1$/ }));

    expect(props.onclose).toHaveBeenCalledOnce();
  });
});

describe("WorkItemOverview linked runs", () => {
  it("reads nothing until asked, then asks once", async () => {
    const user = userEvent.setup();
    const { props } = renderOverview();

    const section = screen.getByTestId("work-linked-runs");
    expect(section).toHaveAttribute("data-lookup", "not-loaded");
    expect(screen.queryByTestId("linked-run-row")).not.toBeInTheDocument();
    expect(props.onloadruns).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Load linked runs" }));
    expect(props.onloadruns).toHaveBeenCalledOnce();
  });

  it("can be requested from the keyboard", async () => {
    const user = userEvent.setup();
    const { props } = renderOverview();

    const button = screen.getByTestId("load-linked-runs");
    button.focus();
    await user.keyboard("{Enter}");

    expect(props.onloadruns).toHaveBeenCalledOnce();
  });

  it("shows a loading status while the runs are read", () => {
    renderOverview({ linkedRuns: { status: "loading" } });

    expect(screen.getByRole("status")).toHaveTextContent(/loading linked runs/i);
    expect(screen.getByTestId("work-linked-runs")).toHaveAttribute("data-lookup", "loading");
  });

  it("shows a failed read with its code and a way to retry", async () => {
    const user = userEvent.setup();
    const { props } = renderOverview({
      linkedRuns: { status: "error", code: "ITEM_NOT_FOUND", message: "acme/widgets#1 does not exist" },
    });

    expect(screen.getByRole("alert")).toHaveTextContent("ITEM_NOT_FOUND");
    expect(screen.getByRole("alert")).toHaveTextContent("acme/widgets#1 does not exist");
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(props.onloadruns).toHaveBeenCalledOnce();
  });

  it('says "no linked run" for a complete lookup that found none', () => {
    renderOverview({ linkedRuns: { status: "loaded", lookup: "complete", runs: [] } });

    expect(screen.getByTestId("work-linked-runs")).toHaveAttribute("data-lookup", "complete");
    expect(screen.getByTestId("no-linked-run")).toHaveTextContent("no linked run");
    expect(screen.queryByTestId("work-linked-runs-lookup")).not.toBeInTheDocument();
  });

  it.each(["partial", "failed", "unsupported"] as const)(
    'never says "no linked run" for a %s lookup; it says unknown with the reason',
    (lookup) => {
      renderOverview({
        linkedRuns: { status: "loaded", lookup, reason: "no run.issue.ref writer is wired", runs: [] },
      });

      const section = screen.getByTestId("work-linked-runs");
      expect(section).toHaveAttribute("data-lookup", lookup);
      expect(screen.queryByTestId("no-linked-run")).not.toBeInTheDocument();
      expect(section).not.toHaveTextContent(/^no linked run$/m);
      expect(screen.getByTestId("linked-runs-unknown")).toHaveTextContent("unknown");
      expect(screen.getByTestId("work-linked-runs-lookup")).toHaveTextContent("no run.issue.ref writer is wired");
    },
  );

  it("renders one row per run with separate stage, needs-you and verification badges", () => {
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "complete",
        runs: [
          makeRun({ execution_stage: { state: "known", value: "awaiting_approval" }, needs_you: { state: "known", value: true } }),
          makeRun({
            run_entity_id: "acme.platform.chain.agent.execution.run-2",
            coordinator_loop_id: "loop-2",
            execution_stage: { state: "known", value: "completed" },
          }),
        ],
      },
    });

    const rows = screen.getAllByTestId("linked-run-row");
    expect(rows).toHaveLength(2);
    const first = within(rows[0]);
    expect(first.getByTestId("overlay-execution-stage")).toHaveTextContent("awaiting_approval");
    expect(first.getByTestId("overlay-needs-you")).toHaveTextContent("yes");
    expect(first.getByTestId("overlay-verification")).toHaveAttribute("data-state", "unknown");
    expect(within(rows[1]).getByTestId("overlay-execution-stage")).toHaveTextContent("completed");
  });

  it("shows a partial run as unknown with its reason, not as none", () => {
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "partial",
        reason: "run entity c360.x.chain.agent.execution.dead has no facts",
        runs: [
          makeRun({
            run_entity_id: "c360.x.chain.agent.execution.dead",
            coordinator_loop_id: null,
            lookup: "partial",
            reason: "run entity c360.x.chain.agent.execution.dead has no facts",
            execution_stage: { state: "unknown", reason: "run entity c360.x.chain.agent.execution.dead has no facts" },
            needs_you: { state: "unknown", reason: "coordinator loop id unknown" },
          }),
        ],
      },
    });

    const row = within(screen.getByTestId("linked-run-row"));
    expect(row.getByTestId("overlay-execution-stage")).toHaveAttribute("data-state", "unknown");
    expect(row.getByTestId("overlay-needs-you")).toHaveAttribute("data-state", "unknown");
    expect(row.getByTestId("overlay-execution-stage")).toHaveAttribute(
      "title",
      "run entity c360.x.chain.agent.execution.dead has no facts",
    );
    expect(screen.getAllByText(/has no facts/).length).toBeGreaterThan(0);
  });

  it("does not trust a none overlay from an incomplete run lookup", () => {
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "partial",
        reason: "loop unreadable",
        runs: [makeRun({ lookup: "partial", reason: "loop unreadable", execution_stage: { state: "none" } })],
      },
    });

    expect(screen.getByTestId("overlay-execution-stage")).toHaveAttribute("data-state", "unknown");
    expect(screen.getByTestId("overlay-execution-stage")).not.toHaveTextContent("no linked run");
  });

  it("links to the runs lens only for a run with a coordinator loop id", () => {
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "complete",
        runs: [
          makeRun({ coordinator_loop_id: "loop-abc" }),
          makeRun({ run_entity_id: "acme.platform.chain.agent.execution.run-2", coordinator_loop_id: null }),
        ],
      },
    });

    const [withLoop, withoutLoop] = screen.getAllByTestId("linked-run-row");
    const link = within(withLoop).getByTestId("work-drill-in");
    expect(link).toHaveAttribute("href", "/?task=loop-abc");
    expect(within(withoutLoop).queryByTestId("work-drill-in")).not.toBeInTheDocument();
    expect(within(withoutLoop).getByTestId("work-drill-in-unavailable")).toHaveTextContent(
      /coordinator loop .* could not be resolved/,
    );
  });

  it("reloads from the loaded state", async () => {
    const user = userEvent.setup();
    const { props } = renderOverview({
      linkedRuns: { status: "loaded", lookup: "complete", runs: [makeRun()] },
    });

    await user.click(screen.getByRole("button", { name: "Reload linked runs" }));

    expect(props.onloadruns).toHaveBeenCalledOnce();
  });
});

describe("WorkItemOverview focus", () => {
  it("moves focus to its heading when it opens, so keyboard and screen reader users land on the panel", () => {
    renderOverview({ item: makeItem({ ref: "acme/widgets#7", number: 7 }) });

    const heading = screen.getByRole("heading", { name: "acme/widgets#7" });
    expect(heading).toHaveFocus();
    // Focusable by script only: it must not become a tab stop.
    expect(heading).toHaveAttribute("tabindex", "-1");
  });

  it("moves focus to the heading again when a different item opens in the same panel", async () => {
    const { rerender } = renderOverview({ item: makeItem({ ref: "acme/widgets#7", number: 7 }) });
    screen.getByTestId("load-linked-runs").focus();

    await rerender({ item: makeItem({ ref: "acme/widgets#8", number: 8 }) });

    expect(screen.getByRole("heading", { name: "acme/widgets#8" })).toHaveFocus();
  });

  it("does not take focus back when the same item is re-read, e.g. after a refresh", async () => {
    const { rerender } = renderOverview({ item: makeItem({ ref: "acme/widgets#7", number: 7 }) });
    const button = screen.getByTestId("load-linked-runs");
    button.focus();

    await rerender({ item: makeItem({ ref: "acme/widgets#7", number: 7, title: "Retitled" }) });

    expect(button).toHaveFocus();
  });

  it("tabs from the heading to Close and then to the runs button", async () => {
    const user = userEvent.setup();
    renderOverview();

    await user.tab();
    expect(screen.getByTestId("work-overview-close")).toHaveFocus();
    await user.tab();
    expect(screen.getByTestId("load-linked-runs")).toHaveFocus();
  });
});

describe("WorkItemOverview linked-runs control and live region", () => {
  it("keeps the same button mounted, focused and unavailable while runs load, and ignores activation", async () => {
    const user = userEvent.setup();
    const { props, rerender } = renderOverview();
    const button = screen.getByTestId("load-linked-runs");
    button.focus();

    await rerender({ linkedRuns: { status: "loading" } });

    expect(screen.getByTestId("load-linked-runs")).toBe(button);
    expect(button).toHaveFocus();
    expect(button).toHaveAttribute("aria-busy", "true");
    expect(button).toHaveAttribute("aria-disabled", "true");
    await user.click(button);
    await user.keyboard("{Enter}");
    expect(props.onloadruns).not.toHaveBeenCalled();
  });

  it("keeps the same button through loading, loaded, reload and failure, and is available again afterwards", async () => {
    const user = userEvent.setup();
    const { props, rerender } = renderOverview();
    const button = screen.getByTestId("load-linked-runs");
    button.focus();

    await rerender({ linkedRuns: { status: "loading" } });
    await rerender({ linkedRuns: { status: "loaded", lookup: "complete", runs: [makeRun()] } });
    expect(screen.getByTestId("load-linked-runs")).toBe(button);
    expect(button).toHaveFocus();
    expect(button).not.toHaveAttribute("aria-busy", "true");
    expect(button).not.toHaveAttribute("aria-disabled", "true");
    expect(button).toHaveAccessibleName("Reload linked runs");

    await user.click(button);
    expect(props.onloadruns).toHaveBeenCalledOnce();

    await rerender({ linkedRuns: { status: "loading" } });
    await rerender({ linkedRuns: { status: "error", code: "HTTP_500", message: "boom" } });
    expect(screen.getByTestId("load-linked-runs")).toBe(button);
    expect(button).toHaveFocus();
    expect(button).toHaveAccessibleName("Try again");
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Explicit unknown overlays over scoped reads
  it("announces the result through one live region that is mounted before anything is loaded", async () => {
    const { rerender } = renderOverview();
    const region = screen.getByRole("status");
    expect(region.textContent?.trim()).toBe("");

    await rerender({ linkedRuns: { status: "loading" } });
    expect(screen.getByRole("status")).toBe(region);
    expect(region).toHaveTextContent(/loading linked runs/i);

    await rerender({ linkedRuns: { status: "loaded", lookup: "complete", runs: [] } });
    expect(screen.getByRole("status")).toBe(region);
    expect(region).toHaveTextContent("no linked run");

    await rerender({
      linkedRuns: { status: "loaded", lookup: "partial", reason: "one run unreadable", runs: [makeRun()] },
    });
    expect(screen.getAllByRole("status")).toHaveLength(1);
    expect(region).not.toHaveTextContent(/recorded for this item/);
    expect(region).toHaveTextContent("partial result");
    expect(region).toHaveTextContent("one run unreadable");
  });
});

describe("WorkItemOverview visible reasons and wording", () => {
  it("shows the reason for every unknown run fact as visible text, not only in a title", () => {
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "complete",
        runs: [
          makeRun({
            needs_you: { state: "unknown", reason: "coordinator loop unreadable" },
            verification: { state: "unknown", reason: "no verification fact for research runs" },
          }),
        ],
      },
    });

    const row = within(screen.getByTestId("linked-run-row"));
    expect(row.getByTestId("overlay-needs-you-reason")).toBeVisible();
    expect(row.getByTestId("overlay-needs-you-reason")).toHaveTextContent("coordinator loop unreadable");
    expect(row.getByTestId("overlay-verification-reason")).toHaveTextContent(
      "no verification fact for research runs",
    );
  });

  it('says "not recorded", not "no linked run", for a none fact inside a linked run', () => {
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "complete",
        runs: [makeRun({ verification: { state: "none" } })],
      },
    });

    const badge = within(screen.getByTestId("linked-run-row")).getByTestId("overlay-verification");
    expect(badge).toHaveAttribute("data-state", "none");
    expect(badge).toHaveTextContent("not recorded");
    expect(badge).not.toHaveTextContent("no linked run");
  });

  // dom-accessibility-api trims the hidden span's text, so \s* stands in for the
  // single space a browser keeps between the visible and the hidden part.
  // spec: openspec/specs/observable-work/spec.md#Requirement: Explicit unknown overlays over scoped reads
  it("names the run in each drill-in link so several links are distinguishable", () => {
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "complete",
        runs: [
          makeRun({ run_entity_id: "acme.platform.chain.agent.execution.loop-1", coordinator_loop_id: "loop-1" }),
          makeRun({ run_entity_id: "acme.platform.chain.agent.execution.loop-2", coordinator_loop_id: "loop-2" }),
        ],
      },
    });

    expect(screen.getByRole("link", { name: /^Open this run in the runs lens\s*\(loop-1\)$/ })).toHaveAttribute(
      "href",
      "/?task=loop-1",
    );
    expect(screen.getByRole("link", { name: /^Open this run in the runs lens\s*\(loop-2\)$/ })).toHaveAttribute(
      "href",
      "/?task=loop-2",
    );
  });
});

/** Live state of coordinator loop-1, whose run waits for an answer. */
function waitingTask(): TaskInfo {
  return {
    id: "loop-1",
    shortRef: 1,
    aliases: [],
    titleEdited: false,
    title: "Coordinator research run",
    state: "executing",
    column: "needs_you",
    role: "coordinator",
    iterations: 2,
    maxIterations: 10,
    childLoops: [
      {
        loop_id: "child-1",
        task_id: "task-child-1",
        state: "complete",
        role: "researcher-research-plan",
        iterations: 1,
        max_iterations: 5,
        user_id: "u1",
        channel_type: "web",
        parent_loop_id: "loop-1",
        outcome: "done",
        error: "",
      },
    ],
    controls: [],
    controlsTruncated: false,
    childNeedsAttention: false,
    childAttentionCount: 0,
    primaryLoop: {
      loop_id: "loop-1",
      task_id: "dispatch-1",
      state: "executing",
      role: "coordinator",
      iterations: 2,
      max_iterations: 10,
      user_id: "u1",
      channel_type: "web",
      parent_loop_id: "",
      outcome: "",
      error: "",
      prompt: "Compare MQTT vs NATS",
    },
    runPause: {
      cause: "clarification",
      askingLoopId: "loop-1",
      question: "Target constrained ARM Cortex-M or Cortex-A?",
    },
    runHealth: {
      state: "waiting",
      label: "Waiting on you",
      currentGate: "clarification",
      nextAction: "Answer the clarification question",
      evidenceFreshness: "fresh",
      activeLoopCount: 0,
      detail: "Run is paused awaiting user clarification.",
      runEntityId: "acme.platform.chain.agent.execution.loop-1",
      signals: [],
      metrics: undefined,
    },
  };
}

describe("WorkItemOverview inline run workbench", () => {
  // spec: openspec/specs/observable-work/spec.md#Requirement: Inline agentic run workbench in the work item drawer
  it("renders inline Activity story and switches to Evidence tab when a resolved linked run is loaded", async () => {
    const user = userEvent.setup();
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "complete",
        runs: [
          makeRun({
            run_entity_id: "acme.platform.chain.agent.execution.loop-1",
            coordinator_loop_id: "loop-1",
          }),
        ],
      },
    });

    const workbench = screen.getByTestId("work-inline-run-workbench");
    expect(workbench).toHaveAttribute("data-loop-id", "loop-1");
    expect(screen.getByTestId("work-inline-panel-activity")).toBeInTheDocument();
    expect(screen.getByTestId("task-story")).toBeInTheDocument();
    expect(agentApi.getLoopTrajectory).toHaveBeenCalledWith("loop-1");

    await user.click(screen.getByTestId("work-run-tab-evidence"));
    expect(screen.getByTestId("work-inline-panel-evidence")).toBeInTheDocument();
    expect(screen.getByTestId("run-evidence-panel")).toBeInTheDocument();
    await waitFor(() =>
      expect(getTriples).toHaveBeenCalledWith({
        subject: "acme.platform.chain.agent.execution.loop-1",
        limit: 250,
      }),
    );
  });

  it("does not render the inline workbench when no linked run resolves a coordinator loop id", () => {
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "partial",
        reason: "run entity has no facts",
        runs: [
          makeRun({
            run_entity_id: "acme.platform.chain.agent.execution.dead",
            coordinator_loop_id: null,
          }),
        ],
      },
    });

    expect(screen.queryByTestId("work-inline-run-workbench")).not.toBeInTheDocument();
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Inline agentic run workbench in the work item drawer
  it("lets the operator switch between multiple resolved linked runs inline", async () => {
    const user = userEvent.setup();
    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "complete",
        runs: [
          makeRun({ run_entity_id: "acme.platform.chain.agent.execution.loop-1", coordinator_loop_id: "loop-1" }),
          makeRun({ run_entity_id: "acme.platform.chain.agent.execution.loop-2", coordinator_loop_id: "loop-2" }),
        ],
      },
    });

    const selector = screen.getByTestId("work-inline-run-selector");
    const options = within(selector).getAllByTestId("work-inline-run-option");
    expect(options).toHaveLength(2);
    expect(options[0]).toHaveAttribute("aria-pressed", "true");
    expect(options[1]).toHaveAttribute("aria-pressed", "false");

    await user.click(options[1]);
    expect(screen.getByTestId("work-inline-run-workbench")).toHaveAttribute("data-loop-id", "loop-2");
    expect(agentApi.getLoopTrajectory).toHaveBeenCalledWith("loop-2");
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Inline agentic run workbench in the work item drawer
  it("surfaces live RunHealthPanel, RunWaitingSection, sub-tasks, and focus breadcrumb from taskStore", async () => {
    const user = userEvent.setup();
    mockTaskStore.tasks = [waitingTask()];

    renderOverview({
      linkedRuns: {
        status: "loaded",
        lookup: "complete",
        runs: [
          makeRun({
            run_entity_id: "acme.platform.chain.agent.execution.loop-1",
            coordinator_loop_id: "loop-1",
          }),
        ],
      },
    });

    expect(screen.getByTestId("run-health-panel")).toHaveTextContent("Waiting on you");
    expect(screen.getByText("Target constrained ARM Cortex-M or Cortex-A?")).toBeInTheDocument();

    const childItem = screen.getByTestId("work-inline-child-item");
    expect(childItem).toHaveTextContent("researcher-research-plan");
    await user.click(childItem);

    expect(screen.getByTestId("work-inline-focus-breadcrumb")).toHaveTextContent("researcher-research-plan");
    expect(agentApi.getLoopTrajectory).toHaveBeenCalledWith("child-1");

    await user.click(screen.getByTestId("work-inline-focus-back"));
    expect(screen.queryByTestId("work-inline-focus-breadcrumb")).not.toBeInTheDocument();
  });
});

describe("WorkItemOverview rows by identity", () => {
  const entity = (id: string) => `acme.platform.chain.agent.execution.${id}`;
  const first = makeRun({ run_entity_id: entity("loop-1"), coordinator_loop_id: "loop-1" });
  /** A retry shares the first run's coordinator. */
  const retry = (id: string) => makeRun({ run_entity_id: entity(id), coordinator_loop_id: "loop-1" });
  /** A coordinator that answered directly, or whose run was not read. */
  const noRun = (id: string) =>
    makeRun({ run_entity_id: null, coordinator_loop_id: id, lookup: "partial", reason: "run entity not yet stamped" });
  const loaded = (
    runs: ReturnType<typeof makeRun>[],
    rest: { lookup: "complete" | "partial"; reason?: string } = { lookup: "complete" },
  ) => ({ status: "loaded" as const, runs, ...rest });
  const options = () => screen.getAllByTestId("work-inline-run-option");
  const pressed = () => options().map((o) => o.getAttribute("aria-pressed"));
  const workbenchLoop = () => screen.getByTestId("work-inline-run-workbench").getAttribute("data-loop-id");

  // spec: openspec/specs/observable-work/spec.md#Requirement: Inline agentic run workbench in the work item drawer
  it.each([
    ["one retry", ["retry-1"]],
    ["two retries", ["retry-1", "retry-2"]],
  ])("gives a failed run and %s an option each, and reads the chosen run's graph facts", async (_name, retries) => {
    const user = userEvent.setup();
    renderOverview({ linkedRuns: loaded([first, ...retries.map(retry)]) });
    await user.click(screen.getByTestId("work-run-tab-evidence"));

    expect(options()).toHaveLength(retries.length + 1);
    for (const [index, id] of ["loop-1", ...retries].entries()) {
      await user.click(options()[index]);
      expect(pressed()).toEqual(options().map((_, i) => String(i === index)));
      await waitFor(() => expect(getTriples).toHaveBeenLastCalledWith({ subject: entity(id), limit: 250 }));
    }
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Inline agentic run workbench in the work item drawer
  it("shows the first run's health, approval and waiting panels for that run only, not for its retry", async () => {
    const user = userEvent.setup();
    const task = waitingTask();
    task.state = "awaiting_approval";
    task.primaryLoop.pending_approval = {
      execution_id: "exec-1",
      call_id: "call-1",
      tool_name: "bash",
      requested_at: "2026-04-29T11:00:00Z",
    };
    mockTaskStore.tasks = [task];
    renderOverview({ linkedRuns: loaded([first, retry("retry-1")]) });
    const panels = () =>
      ["run-health-panel", "run-waiting-section", "pending-approval-section"].map(
        (id) => screen.queryByTestId(id) !== null,
      );
    expect(panels()).toEqual([true, true, true]);

    await user.click(options()[1]);
    expect(panels()).toEqual([false, false, false]);

    await user.click(options()[0]);
    expect(panels()).toEqual([true, true, true]);
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Inline agentic run workbench in the work item drawer
  it("opens a run and a reply to it on their own loop, trajectory and link", async () => {
    const user = userEvent.setup();
    renderOverview({ linkedRuns: loaded([first, noRun("reply-1")], { lookup: "partial", reason: "r" }) });

    expect(screen.getAllByTestId("work-drill-in").map((a) => a.getAttribute("href"))).toEqual([
      "/?task=loop-1",
      "/?task=reply-1",
    ]);
    await user.click(options()[1]);
    expect(workbenchLoop()).toBe("reply-1");
    expect(agentApi.getLoopTrajectory).toHaveBeenLastCalledWith("reply-1");
    await user.click(options()[0]);
    expect(workbenchLoop()).toBe("loop-1");
    expect(agentApi.getLoopTrajectory).toHaveBeenLastCalledWith("loop-1");
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Inline agentic run workbench in the work item drawer
  it("keeps a chosen row with no run chosen when a reload gives it one", async () => {
    const user = userEvent.setup();
    const { rerender } = renderOverview({
      linkedRuns: loaded([first, noRun("loop-2")], { lookup: "partial", reason: "r" }),
    });
    await user.click(options()[1]);

    await rerender({ linkedRuns: { status: "loading" } });
    await rerender({
      linkedRuns: loaded([first, makeRun({ run_entity_id: entity("loop-2"), coordinator_loop_id: "loop-2" })]),
    });
    expect(pressed()).toEqual(["false", "true"]);
    expect(workbenchLoop()).toBe("loop-2");
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Explicit unknown overlays over scoped reads
  it("counts the runs recorded for the item only when the lookup is complete", async () => {
    const { rerender } = renderOverview({ linkedRuns: loaded([first]) });
    const status = screen.getByTestId("linked-runs-status");
    expect(status).toHaveTextContent("1 run recorded for this item.");

    await rerender({ linkedRuns: loaded([first, retry("retry-1")]) });
    expect(status).toHaveTextContent("2 runs recorded for this item.");

    for (const reason of ["run entity not yet stamped", "run.issue.ref lookup: read truncated at 50 triples"]) {
      await rerender({ linkedRuns: loaded([first, noRun("loop-2")], { lookup: "partial", reason }) });
      expect(screen.getAllByTestId("linked-run-row")).toHaveLength(2);
      expect(status).toHaveTextContent(reason);
      expect(status).not.toHaveTextContent(/recorded for this item|linked runs? read/);
    }
  });

  // spec: openspec/specs/observable-work/spec.md#Requirement: Explicit unknown overlays over scoped reads
  it("names two rows with no run apart, in the row, the option and the link", () => {
    renderOverview({
      linkedRuns: loaded([noRun("reply-1"), noRun("reply-2")], { lookup: "partial", reason: "r" }),
    });

    const names = ["no run read, coordinator reply-1", "no run read, coordinator reply-2"];
    expect(options().map((o) => o.textContent?.trim())).toEqual(names);
    for (const [index, row] of screen.getAllByTestId("linked-run-row").entries()) {
      expect(row).toHaveTextContent(names[index]);
      expect(within(row).getByTestId("work-drill-in")).toHaveTextContent(`(${names[index]})`);
    }
  });
});
