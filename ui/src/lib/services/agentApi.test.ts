import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { agentApi, AgentApiError } from "./agentApi";
import type { AgentLoop, LoopTrajectory } from "$lib/types/agent";

describe("agentApi", () => {
  const mockFetch = vi.fn();
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    mockFetch.mockClear();
    globalThis.fetch = mockFetch;
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.restoreAllMocks();
  });

  // Helper to create a mock AgentLoop
  const createMockLoop = (overrides?: Partial<AgentLoop>): AgentLoop => ({
    loop_id: "loop-1",
    task_id: "task-1",
    state: "exploring",
    role: "architect",
    iterations: 1,
    max_iterations: 10,
    user_id: "user-1",
    channel_type: "chat",
    parent_loop_id: "",
    outcome: "",
    error: "",
    ...overrides,
  });

  // Helper to build a trajectory page response body, matching the
  // agentic.TrajectoryPage wire shape the trajectory-gateway route answers. observed_totals defaults to zeros — tests override what they
  // need.
  const createMockTrajectoryPage = (
    overrides?: Partial<LoopTrajectory>,
  ): LoopTrajectory => ({
    schema_version: "v1",
    loop_id: "loop-1",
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
    ...overrides,
  });

  const pageOk = (trajectory: LoopTrajectory) => ({
    ok: true,
    status: 200,
    json: async () => trajectory,
  });

  const routeError = (status: number, error: string, errorClass: string) => ({
    ok: false,
    status,
    statusText: "Error",
    json: async () => ({ error, class: errorClass }),
  });

  // =========================================================================
  // sendMessage
  // =========================================================================

  describe("sendMessage", () => {
    it("should POST to /teams-dispatch/message with JSON body", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => ({ content: "Hello from agent" }),
      });

      const result = await agentApi.sendMessage("Hello");

      expect(mockFetch).toHaveBeenCalledWith("/teams-dispatch/message", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-User-Id": "ui-anonymous",
        },
        body: JSON.stringify({ content: "Hello", user_id: "ui-anonymous" }),
      });
      expect(result).toEqual({ content: "Hello from agent" });
    });

    it("should throw AgentApiError on failure", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 500,
        statusText: "Internal Server Error",
        json: async () => ({ error: "Backend down" }),
      });

      try {
        await agentApi.sendMessage("Hello");
        expect.fail("Should have thrown AgentApiError");
      } catch (error) {
        expect(error).toBeInstanceOf(AgentApiError);
        expect((error as AgentApiError).statusCode).toBe(500);
        expect((error as AgentApiError).details).toEqual({
          error: "Backend down",
        });
      }
    });

    it("should handle malformed error JSON gracefully", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 502,
        statusText: "Bad Gateway",
        json: async () => {
          throw new Error("Invalid JSON");
        },
      });

      await expect(agentApi.sendMessage("Hello")).rejects.toThrow(
        AgentApiError,
      );
    });

    it("includes run_id and in_reply_to when opts are provided", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => ({ content: "ok" }),
      });

      await agentApi.sendMessage("My reply", {
        runId: "run-abc",
        inReplyTo: "loop-ask-1",
      });

      const [, init] = mockFetch.mock.calls[0];
      expect(JSON.parse(init.body)).toEqual({
        content: "My reply",
        user_id: "ui-anonymous",
        run_id: "run-abc",
        in_reply_to: "loop-ask-1",
      });
    });

    it("omits run_id/in_reply_to when opts are absent", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => ({ content: "ok" }),
      });

      await agentApi.sendMessage("Hello no opts");

      const [, init] = mockFetch.mock.calls[0];
      const parsed = JSON.parse(init.body);
      expect(parsed).toEqual({ content: "Hello no opts", user_id: "ui-anonymous" });
      expect(parsed.run_id).toBeUndefined();
      expect(parsed.in_reply_to).toBeUndefined();
    });
  });

  // =========================================================================
  // listLoops
  // =========================================================================

  describe("listLoops", () => {
    it("should GET /teams-dispatch/loops", async () => {
      const loops = [createMockLoop(), createMockLoop({ loop_id: "loop-2" })];
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => loops,
      });

      const result = await agentApi.listLoops();

      expect(mockFetch).toHaveBeenCalledWith("/teams-dispatch/loops");
      expect(result).toEqual(loops);
    });

    it("should throw AgentApiError on failure", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 503,
        statusText: "Service Unavailable",
      });

      try {
        await agentApi.listLoops();
        expect.fail("Should have thrown AgentApiError");
      } catch (error) {
        expect(error).toBeInstanceOf(AgentApiError);
        expect((error as AgentApiError).statusCode).toBe(503);
        expect((error as AgentApiError).message).toContain(
          "Failed to list loops",
        );
      }
    });

    it("should return empty array for no loops", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => [],
      });

      const result = await agentApi.listLoops();
      expect(result).toEqual([]);
    });
  });

  // =========================================================================
  // getLoop
  // =========================================================================

  describe("getLoop", () => {
    it("should GET /teams-dispatch/loops/:id", async () => {
      const loop = createMockLoop();
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => loop,
      });

      const result = await agentApi.getLoop("loop-1");

      expect(mockFetch).toHaveBeenCalledWith("/teams-dispatch/loops/loop-1");
      expect(result).toEqual(loop);
    });

    it("should throw AgentApiError on 404", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 404,
        statusText: "Not Found",
      });

      try {
        await agentApi.getLoop("nonexistent");
        expect.fail("Should have thrown AgentApiError");
      } catch (error) {
        expect(error).toBeInstanceOf(AgentApiError);
        expect((error as AgentApiError).statusCode).toBe(404);
      }
    });
  });

  // =========================================================================
  // submitApproval
  // =========================================================================

  describe("submitApproval", () => {
    it("POSTs to /teams-dispatch/loops/{id}/approval with X-User-Id and JSON body", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        statusText: "OK",
        json: async () => ({
          loop_id: "loop-1",
          decision: "approve",
          execution_id: "execution-pending",
          accepted: true,
          message: "Approval 'approve' submitted for loop loop-1",
          timestamp: "2026-04-29T10:30:00Z",
        }),
      });

      const result = await agentApi.submitApproval("loop-1", {
        decision: "approve",
        execution_id: "execution-pending",
      });

      expect(mockFetch).toHaveBeenCalledTimes(1);
      const [url, init] = mockFetch.mock.calls[0];
      expect(url).toBe("/teams-dispatch/loops/loop-1/approval");
      expect(init.method).toBe("POST");
      expect(init.headers["Content-Type"]).toBe("application/json");
      // The default identity is "ui-anonymous" — both header and body
      // carry it so the request resolves with or without the product
      // middleware deployed.
      expect(init.headers["X-User-Id"]).toBe("ui-anonymous");
      expect(JSON.parse(init.body)).toEqual({
        decision: "approve",
        execution_id: "execution-pending",
        user_id: "ui-anonymous",
      });
      expect(result.accepted).toBe(true);
      expect(result.decision).toBe("approve");
    });

    it("forwards modified_arguments and reason for the modify path", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        statusText: "OK",
        json: async () => ({
          loop_id: "loop-2",
          decision: "modify",
          execution_id: "execution-pending",
          accepted: true,
          timestamp: "2026-04-29T10:31:00Z",
        }),
      });

      await agentApi.submitApproval("loop-2", {
        decision: "modify",
        execution_id: "execution-pending",
        modified_arguments: { path: "/tmp/safe" },
        reason: "narrow scope",
      });

      const [, init] = mockFetch.mock.calls[0];
      expect(JSON.parse(init.body)).toEqual({
        decision: "modify",
        execution_id: "execution-pending",
        modified_arguments: { path: "/tmp/safe" },
        reason: "narrow scope",
        user_id: "ui-anonymous",
      });
    });

    it("body honours explicit user_id; header always reflects the store (middleware seam wins downstream)", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        statusText: "OK",
        json: async () => ({
          loop_id: "loop-3",
          decision: "reject",
          execution_id: "execution-pending",
          accepted: true,
          timestamp: "2026-04-29T10:32:00Z",
        }),
      });

      await agentApi.submitApproval("loop-3", {
        decision: "reject",
        execution_id: "execution-pending",
        user_id: "alice@example.com",
      });

      const [, init] = mockFetch.mock.calls[0];
      // Header always reflects the store — the middleware lifts it
      // into ctx, which dominates the body per upstream
      // IdentityFromRequest precedence. Body fallback carries the
      // caller's explicit value for deployments that skip the
      // middleware (then the body becomes the resolution source).
      expect(init.headers["X-User-Id"]).toBe("ui-anonymous");
      expect(JSON.parse(init.body).user_id).toBe("alice@example.com");
    });

    it("treats an empty user_id as absent and falls back to the store value", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        statusText: "OK",
        json: async () => ({
          loop_id: "loop-empty",
          decision: "approve",
          execution_id: "execution-pending",
          accepted: true,
          timestamp: "2026-04-29T10:33:00Z",
        }),
      });

      await agentApi.submitApproval("loop-empty", {
        decision: "approve",
        execution_id: "execution-pending",
        user_id: "   ",
      });

      const [, init] = mockFetch.mock.calls[0];
      // Empty / whitespace-only caller user_id collapses to the
      // store value so body and header agree.
      expect(JSON.parse(init.body).user_id).toBe("ui-anonymous");
    });

    it("throws AgentApiError on 404 unknown loop", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 404,
        statusText: "Not Found",
        json: async () => ({ error: "loop not tracked" }),
      });

      await expect(
        agentApi.submitApproval("loop-unknown", {
          decision: "approve",
          execution_id: "execution-pending",
        }),
      ).rejects.toMatchObject({
        name: "AgentApiError",
        statusCode: 404,
        message: expect.stringContaining("Failed to submit approval"),
      });
    });

    it("throws AgentApiError on 409 stale state", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 409,
        statusText: "Conflict",
        json: async () => ({ error: "loop is not awaiting approval" }),
      });

      await expect(
        agentApi.submitApproval("loop-stale", {
          decision: "approve",
          execution_id: "execution-pending",
        }),
      ).rejects.toMatchObject({
        name: "AgentApiError",
        statusCode: 409,
      });
    });

    it("throws AgentApiError on 400 bad body", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 400,
        statusText: "Bad Request",
        json: async () => ({ error: "unknown decision value" }),
      });

      await expect(
        agentApi.submitApproval("loop-1", {
          decision: "approve",
          execution_id: "execution-pending",
        }),
      ).rejects.toBeInstanceOf(AgentApiError);
    });

    it("tolerates a non-JSON error body without throwing in the catch", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 500,
        statusText: "Internal Server Error",
        json: async () => {
          throw new Error("not json");
        },
      });

      await expect(
        agentApi.submitApproval("loop-1", {
          decision: "approve",
          execution_id: "execution-pending",
        }),
      ).rejects.toMatchObject({
        statusCode: 500,
      });
    });
  });

  // =========================================================================
  // getTrajectory / getLoopTrajectory — GET
  // /trajectory-gateway/trajectories/{loopId}?limit=&cursor= (#406). Both
  // names share the same underlying fetch/pagination path
  // (fetchFullTrajectory).
  // =========================================================================

  describe.each(["getTrajectory", "getLoopTrajectory"] as const)(
    "%s",
    (method) => {
      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("GETs the trajectory route with the loop ID and page limit", async () => {
        const page = createMockTrajectoryPage({
          facts: [
            {
              kind: "tool.completed",
              causal_iteration: 1,
              causal_phase: "tool_result",
              causal_ordinal: 0,
              status: "completed",
              tool_preview: "decide",
              capability_preview: "coordinator",
            },
          ],
        });
        mockFetch.mockResolvedValueOnce(pageOk(page));

        const result = await agentApi[method]("loop-1");

        expect(mockFetch).toHaveBeenCalledTimes(1);
        expect(mockFetch.mock.calls[0]).toEqual([
          "/trajectory-gateway/trajectories/loop-1?limit=100",
        ]);
        expect(result).toEqual(page);
      });

      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("URL-encodes the loop ID path segment", async () => {
        mockFetch.mockResolvedValueOnce(pageOk(createMockTrajectoryPage()));

        await agentApi[method]("org.plat/loop 1?x");

        expect(mockFetch.mock.calls[0][0]).toBe(
          "/trajectory-gateway/trajectories/org.plat%2Floop%201%3Fx?limit=100",
        );
      });

      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("throws AgentApiError carrying the route's error message and class", async () => {
        mockFetch.mockResolvedValueOnce(
          routeError(503, "trajectory store unavailable", "transient"),
        );

        await expect(agentApi[method]("loop-1")).rejects.toMatchObject({
          name: "AgentApiError",
          statusCode: 503,
          message: "trajectory store unavailable",
          details: { error: "trajectory store unavailable", class: "transient" },
        });
      });

      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("throws AgentApiError on a 400 that is not a missing trajectory", async () => {
        mockFetch.mockResolvedValueOnce(
          routeError(400, "invalid cursor", "invalid"),
        );

        await expect(agentApi[method]("loop-1")).rejects.toMatchObject({
          name: "AgentApiError",
          statusCode: 400,
          message: "invalid cursor",
        });
      });

      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("throws AgentApiError with the status text when the error body is not JSON", async () => {
        mockFetch.mockResolvedValueOnce({
          ok: false,
          status: 502,
          statusText: "Bad Gateway",
          json: async () => {
            throw new Error("not json");
          },
        });

        await expect(agentApi[method]("loop-1")).rejects.toMatchObject({
          name: "AgentApiError",
          statusCode: 502,
          message: "Failed to get trajectory: Bad Gateway",
        });
      });

      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("treats an HTTP 400 'trajectory not found' body as an empty page, not a thrown error", async () => {
        // The responder classifies "no facts recorded yet" as an invalid
        // request (errTrajectoryNotFound), which the route answers as HTTP
        // 400 with the message in the body. Surfacing that as an error
        // banner would regress the common "task just started" case.
        mockFetch.mockResolvedValueOnce(
          routeError(
            400,
            "trajectory not found: trajectory not found",
            "invalid",
          ),
        );

        const result = await agentApi[method]("loop-fresh");

        expect(result.loop_id).toBe("loop-fresh");
        expect(result.facts).toEqual([]);
        expect(result.terminal_observed).toBe(false);
      });

      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("walks next_cursor until the backend signals exhaustion", async () => {
        const page1 = createMockTrajectoryPage({
          facts: [
            {
              kind: "tool.completed",
              causal_iteration: 1,
              causal_phase: "tool_result",
              causal_ordinal: 0,
              tool_preview: "bash",
            },
          ],
          observed_totals: {
            ...createMockTrajectoryPage().observed_totals,
            facts: 1,
            tokens_in: 10,
          },
          next_cursor: "cursor-1",
        });
        const page2 = createMockTrajectoryPage({
          facts: [
            {
              kind: "loop.terminal",
              causal_iteration: 2,
              causal_phase: "terminal",
              causal_ordinal: 0,
              status: "completed",
            },
          ],
          terminal_observed: true,
          observed_totals: {
            ...createMockTrajectoryPage().observed_totals,
            facts: 1,
            tokens_in: 5,
            terminal_observations: 1,
          },
        });
        mockFetch
          .mockResolvedValueOnce(pageOk(page1))
          .mockResolvedValueOnce(pageOk(page2));

        const result = await agentApi[method]("loop-1");

        expect(mockFetch).toHaveBeenCalledTimes(2);
        expect(mockFetch.mock.calls[1][0]).toBe(
          "/trajectory-gateway/trajectories/loop-1?limit=100&cursor=cursor-1",
        );
        expect(result.facts).toHaveLength(2);
        expect(result.terminal_observed).toBe(true);
        // observed_totals is page-scoped on the wire — merged totals sum
        // both pages.
        expect(result.observed_totals.tokens_in).toBe(15);
        expect(result.next_cursor).toBeUndefined();
      });

      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("stops paginating and leaves next_cursor set if a cursor repeats", async () => {
        const looping = createMockTrajectoryPage({
          facts: [
            {
              kind: "tool.completed",
              causal_iteration: 1,
              causal_phase: "tool_result",
              causal_ordinal: 0,
            },
          ],
          next_cursor: "cursor-loop",
        });
        mockFetch
          .mockResolvedValueOnce(pageOk(looping))
          .mockResolvedValueOnce(pageOk(looping));

        const result = await agentApi[method]("loop-1");

        // First page fetched with no cursor, second with "cursor-loop";
        // that page also claims next_cursor "cursor-loop" again — the
        // cycle guard must stop instead of looping forever.
        expect(mockFetch).toHaveBeenCalledTimes(2);
        expect(result.facts).toHaveLength(2);
        expect(result.next_cursor).toBe("cursor-loop");
      });

      // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
      it("stops paginating once the fact cap is reached, leaving next_cursor set", async () => {
        // TRAJECTORY_FACT_CAP is 500 — a single page already at that size
        // (with more available) must not trigger a second fetch.
        const bigFact: LoopTrajectory["facts"][number] = {
          kind: "tool.completed",
          causal_iteration: 1,
          causal_phase: "tool_result",
          causal_ordinal: 0,
        };
        const cappedPage = createMockTrajectoryPage({
          facts: Array.from({ length: 500 }, () => bigFact),
          next_cursor: "cursor-more",
        });
        mockFetch.mockResolvedValueOnce(pageOk(cappedPage));

        const result = await agentApi[method]("loop-1");

        expect(mockFetch).toHaveBeenCalledTimes(1);
        expect(result.facts).toHaveLength(500);
        expect(result.next_cursor).toBe("cursor-more");
      });
    },
  );

  // =========================================================================
  // AgentApiError class
  // =========================================================================

  describe("AgentApiError", () => {
    it("should create error with message and status code", () => {
      const error = new AgentApiError("Test error", 500);

      expect(error.message).toBe("Test error");
      expect(error.statusCode).toBe(500);
      expect(error.details).toBeUndefined();
      expect(error.name).toBe("AgentApiError");
    });

    it("should create error with details", () => {
      const details = { field: "type", reason: "invalid" };
      const error = new AgentApiError("Validation failed", 400, details);

      expect(error.message).toBe("Validation failed");
      expect(error.statusCode).toBe(400);
      expect(error.details).toEqual(details);
    });

    it("should be instanceof Error", () => {
      const error = new AgentApiError("Test", 500);

      expect(error).toBeInstanceOf(Error);
      expect(error).toBeInstanceOf(AgentApiError);
    });
  });
});
