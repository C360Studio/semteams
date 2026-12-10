import { describe, it, expect, beforeEach, vi } from "vitest";
import { graphApi, GraphApiError, isGraphTimeout } from "./graphApi";

describe("graphApi", () => {
  // Mock fetch globally
  const mockFetch = vi.fn();
  globalThis.fetch = mockFetch;

  beforeEach(() => {
    mockFetch.mockClear();
  });

  describe("pathSearch", () => {
    const START = "c360.ops.gcs.robotics.drone.001";
    const okPathSearch = (pathSearch: unknown) => ({
      ok: true,
      json: async () => ({ data: { pathSearch } }),
    });
    const sentBody = () => JSON.parse(mockFetch.mock.calls[0][1].body);

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("sends direction outgoing and SemEngine's selection, and returns entities, paths and truncated", async () => {
      const pathSearch = {
        entities: [
          { id: START, depth: 0 },
          { id: "c360.ops.gcs.robotics.fleet.alpha", depth: 1 },
        ],
        paths: [
          [
            {
              from: START,
              predicate: "fleet.membership.current",
              to: "c360.ops.gcs.robotics.fleet.alpha",
            },
          ],
        ],
        truncated: true,
      };
      mockFetch.mockResolvedValueOnce(okPathSearch(pathSearch));

      const result = await graphApi.pathSearch(START, {
        maxDepth: 2,
        maxNodes: 50,
      });

      expect(mockFetch).toHaveBeenCalledWith("/graphql", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: expect.any(String),
      });
      const body = sentBody();
      expect(body.variables).toEqual({
        startEntity: START,
        direction: "outgoing",
        maxDepth: 2,
        maxNodes: 50,
      });
      // Selection is exactly SemEngine's PathSearchResult: no triples, no
      // edges (refused by its schema validation).
      const compact = body.query.replace(/\s+/g, " ");
      expect(compact).toContain(
        "entities { id depth } paths { from predicate to } truncated",
      );
      expect(compact).toContain("direction: $direction");
      expect(compact).not.toMatch(/triples|edges|subject|object/);
      expect(result).toEqual(pathSearch);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("uses defaults and omits predicates when none are set", async () => {
      mockFetch.mockResolvedValueOnce(
        okPathSearch({ entities: [], paths: [], truncated: false }),
      );

      await graphApi.pathSearch(START, { predicates: [] });

      expect(sentBody().variables).toEqual({
        startEntity: START,
        direction: "outgoing",
        maxDepth: 3,
        maxNodes: 100,
      });
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("sends direction and predicates when set", async () => {
      mockFetch.mockResolvedValueOnce(
        okPathSearch({ entities: [], paths: [], truncated: false }),
      );

      await graphApi.pathSearch(START, {
        direction: "both",
        maxDepth: 1,
        maxNodes: 20,
        predicates: ["fleet.membership.current"],
      });

      expect(sentBody().variables).toEqual({
        startEntity: START,
        direction: "both",
        maxDepth: 1,
        maxNodes: 20,
        predicates: ["fleet.membership.current"],
      });
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("reads the frozen pin's answer, which has no depth and extra fields", async () => {
      // The frozen gateway forwards graph-query's JSON verbatim:
      // entities { id type score }, no depth.
      mockFetch.mockResolvedValueOnce(
        okPathSearch({
          entities: [{ id: START, type: "drone", score: 1 }],
          paths: [],
          truncated: false,
        }),
      );

      const result = await graphApi.pathSearch(START);

      expect(result.entities.map((e) => e.id)).toEqual([START]);
      expect(result.entities[0].depth).toBeUndefined();
      expect(result.paths).toEqual([]);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("throws GraphApiError when pathSearch is null", async () => {
      mockFetch.mockResolvedValueOnce(okPathSearch(null));

      await expect(graphApi.pathSearch(START)).rejects.toThrow(GraphApiError);
    });

    it("should throw GraphApiError on network failure", async () => {
      mockFetch.mockRejectedValueOnce(new Error("Network error"));

      await expect(
        graphApi.pathSearch("c360.ops.gcs.robotics.drone.001"),
      ).rejects.toThrow(GraphApiError);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should throw GraphApiError on non-200 response", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 500,
        statusText: "Internal Server Error",
        json: async () => ({}),
      });

      try {
        await graphApi.pathSearch("c360.ops.gcs.robotics.drone.001");
        expect.fail("Should have thrown GraphApiError");
      } catch (error) {
        expect(error).toBeInstanceOf(GraphApiError);
        expect((error as GraphApiError).statusCode).toBe(500);
        expect((error as GraphApiError).message).toContain("pathSearch failed");
      }
    });

    it("should throw GraphApiError on GraphQL errors in response", async () => {
      const mockResponse = {
        errors: [
          {
            message: "Entity not found",
            path: ["pathSearch"],
          },
        ],
      };

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => mockResponse,
      });

      try {
        await graphApi.pathSearch("invalid.entity.id");
        expect.fail("Should have thrown GraphApiError");
      } catch (error) {
        expect(error).toBeInstanceOf(GraphApiError);
        expect((error as GraphApiError).message).toContain("Entity not found");
      }
    });

    it("should handle malformed JSON response", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => {
          throw new Error("Invalid JSON");
        },
      });

      await expect(
        graphApi.pathSearch("c360.ops.gcs.robotics.drone.001"),
      ).rejects.toThrow(GraphApiError);
    });
  });

  describe("error classification", () => {
    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("carries errors[0].extensions class and code from a 200 GraphQL error", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        status: 200,
        json: async () => ({
          data: { entity: null },
          errors: [
            {
              message: "request to graph.query.entity failed",
              path: ["entity"],
              extensions: { class: "timeout", code: "deadline_exceeded" },
            },
          ],
        }),
      });

      const error = await graphApi
        .getEntity("c360.ops.gcs.robotics.drone.001")
        .catch((e: unknown) => e);

      expect(error).toBeInstanceOf(GraphApiError);
      expect(error).toMatchObject({
        message: "request to graph.query.entity failed",
        statusCode: 200,
        errorClass: "timeout",
        code: "deadline_exceeded",
      });
      expect(isGraphTimeout(error as GraphApiError)).toBe(true);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("keeps the GraphQL error body of a non-200 answer", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 400,
        statusText: "Bad Request",
        json: async () => ({
          errors: [
            {
              message: "Cannot query field \"edges\" on type \"PathSearchResult\".",
              extensions: { class: "invalid" },
            },
          ],
        }),
      });

      const error = (await graphApi
        .pathSearch("c360.ops.gcs.robotics.drone.001")
        .catch((e: unknown) => e)) as GraphApiError;

      expect(error.statusCode).toBe(400);
      expect(error.errorClass).toBe("invalid");
      expect(error.code).toBeUndefined();
      expect(error.message).toContain('Cannot query field "edges"');
      expect(isGraphTimeout(error)).toBe(false);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("treats HTTP 504 as a timeout", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 504,
        statusText: "Gateway Timeout",
        json: async () => ({ errors: [{ message: "request timeout" }] }),
      });

      const error = (await graphApi
        .getEntitiesByPrefix("")
        .catch((e: unknown) => e)) as GraphApiError;

      expect(error.statusCode).toBe(504);
      expect(error.errorClass).toBeUndefined();
      expect(isGraphTimeout(error)).toBe(true);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("does not classify a timeout from message text", () => {
      const byMessage = new GraphApiError("query timeout exceeded", 200, undefined, {
        errorClass: "transient",
      });
      const byCode = new GraphApiError("request to graph.query.prefix failed", 200, undefined, {
        code: "request_timeout",
      });

      expect(isGraphTimeout(byMessage)).toBe(false);
      expect(isGraphTimeout(byCode)).toBe(true);
    });
  });

  describe("getEntity", () => {
    it("should fetch single entity by ID", async () => {
      // beta.160: entity(id:) returns ExactEntity { entity, kvRevision } —
      // the revision-bearing exact read. getEntity unwraps the nested
      // entity and drops kvRevision (the UI never does CAS reconciles).
      const mockResponse = {
        data: {
          entity: {
            entity: {
              id: "c360.ops.gcs.robotics.drone.001",
              triples: [
                {
                  subject: "c360.ops.gcs.robotics.drone.001",
                  predicate: "core.property.name",
                  object: "Drone 001",
                },
              ],
            },
            kvRevision: 7,
          },
        },
      };

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => mockResponse,
      });

      const result = await graphApi.getEntity(
        "c360.ops.gcs.robotics.drone.001",
      );

      expect(mockFetch).toHaveBeenCalledWith("/graphql", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
        },
        body: expect.stringContaining("entity(id:"),
      });

      const body = JSON.parse(mockFetch.mock.calls[0][1].body);
      expect(body.variables).toEqual({
        id: "c360.ops.gcs.robotics.drone.001",
      });

      expect(result).toEqual(mockResponse.data.entity.entity);
    });

    it("should throw GraphApiError when entity not found", async () => {
      const mockResponse = {
        data: {
          entity: { entity: null, kvRevision: 0 },
        },
      };

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => mockResponse,
      });

      try {
        await graphApi.getEntity("nonexistent.entity.id");
        expect.fail("Should have thrown GraphApiError");
      } catch (error) {
        expect(error).toBeInstanceOf(GraphApiError);
        expect((error as GraphApiError).message).toContain("not found");
        expect((error as GraphApiError).statusCode).toBe(404);
      }
    });

    it("should throw GraphApiError when entity is absent from the response entirely", async () => {
      const mockResponse = { data: { entity: null } };

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => mockResponse,
      });

      await expect(
        graphApi.getEntity("nonexistent.entity.id"),
      ).rejects.toMatchObject({
        name: "GraphApiError",
        statusCode: 404,
      });
    });

    it("should throw GraphApiError on network failure", async () => {
      mockFetch.mockRejectedValueOnce(new Error("Connection refused"));

      await expect(
        graphApi.getEntity("c360.ops.gcs.robotics.drone.001"),
      ).rejects.toThrow(GraphApiError);
    });

    it("should throw GraphApiError on non-200 response", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 403,
        statusText: "Forbidden",
        json: async () => ({}),
      });

      try {
        await graphApi.getEntity("c360.ops.gcs.robotics.drone.001");
        expect.fail("Should have thrown GraphApiError");
      } catch (error) {
        expect(error).toBeInstanceOf(GraphApiError);
        expect((error as GraphApiError).statusCode).toBe(403);
      }
    });
  });

  describe("getEntitiesByPrefix", () => {
    it("should fetch entities matching prefix with limit", async () => {
      // beta.160: entitiesByPrefix returns EntityPage { entities,
      // next_cursor }. getEntitiesByPrefix fetches one page (`limit`
      // matches — pre-160 behavior) and returns just the entities.
      const mockResponse = {
        data: {
          entitiesByPrefix: {
            entities: [
              {
                id: "c360.ops.gcs.robotics.drone.001",
                triples: [],
              },
              {
                id: "c360.ops.gcs.robotics.drone.002",
                triples: [],
              },
            ],
            next_cursor: "",
          },
        },
      };

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => mockResponse,
      });

      const result = await graphApi.getEntitiesByPrefix(
        "c360.ops.gcs.robotics.drone",
        10,
      );

      expect(mockFetch).toHaveBeenCalledWith("/graphql", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
        },
        body: expect.stringContaining("entitiesByPrefix"),
      });

      const body = JSON.parse(mockFetch.mock.calls[0][1].body);
      expect(body.variables).toEqual({
        prefix: "c360.ops.gcs.robotics.drone",
        limit: 10,
      });

      expect(result).toEqual(mockResponse.data.entitiesByPrefix.entities);
    });

    it("should use default limit if not provided", async () => {
      const mockResponse = {
        data: {
          entitiesByPrefix: { entities: [], next_cursor: "" },
        },
      };

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => mockResponse,
      });

      await graphApi.getEntitiesByPrefix("c360.ops");

      const body = JSON.parse(mockFetch.mock.calls[0][1].body);
      expect(body.variables).toEqual({
        prefix: "c360.ops",
        limit: 50,
      });
    });

    it("should handle empty results", async () => {
      const mockResponse = {
        data: {
          entitiesByPrefix: { entities: [], next_cursor: "" },
        },
      };

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => mockResponse,
      });

      const result = await graphApi.getEntitiesByPrefix("nonexistent.prefix");

      expect(result).toEqual([]);
    });

    it("should handle an absent entities array", async () => {
      const mockResponse = {
        data: {
          entitiesByPrefix: { next_cursor: "" },
        },
      };

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => mockResponse,
      });

      const result = await graphApi.getEntitiesByPrefix("nonexistent.prefix");

      expect(result).toEqual([]);
    });

    it("should throw GraphApiError on network failure", async () => {
      mockFetch.mockRejectedValueOnce(new Error("Timeout"));

      await expect(
        graphApi.getEntitiesByPrefix("c360.ops.robotics"),
      ).rejects.toThrow(GraphApiError);
    });

    it("should throw GraphApiError on non-200 response", async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 400,
        statusText: "Bad Request",
        json: async () => ({ error: "Invalid prefix" }),
      });

      try {
        await graphApi.getEntitiesByPrefix("invalid prefix with spaces");
        expect.fail("Should have thrown GraphApiError");
      } catch (error) {
        expect(error).toBeInstanceOf(GraphApiError);
        expect((error as GraphApiError).statusCode).toBe(400);
      }
    });
  });

  describe("GraphApiError", () => {
    it("should create error with message and status code", () => {
      const error = new GraphApiError("Test error", 500);

      expect(error.message).toBe("Test error");
      expect(error.statusCode).toBe(500);
      expect(error.details).toBeUndefined();
      expect(error.name).toBe("GraphApiError");
    });

    it("should create error with details", () => {
      const details = { query: "pathSearch", reason: "timeout" };
      const error = new GraphApiError("Query failed", 504, details);

      expect(error.message).toBe("Query failed");
      expect(error.statusCode).toBe(504);
      expect(error.details).toEqual(details);
    });

    it("should be instanceof Error", () => {
      const error = new GraphApiError("Test", 500);

      expect(error).toBeInstanceOf(Error);
      expect(error).toBeInstanceOf(GraphApiError);
    });
  });
});
