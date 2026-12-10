import { describe, it, expect } from "vitest";
import {
  transformBackendEntities,
  transformPathSearchResult,
} from "./graphTransform";

describe("graphTransform", () => {
  describe("transformBackendEntities", () => {
    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should transform backend entities to GraphEntity array", () => {
      const backendResult = {
        entities: [
          {
            id: "c360.ops.gcs.robotics.drone.001",
            triples: [
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.property.name",
                object: "Drone 001",
              },
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.property.status",
                object: "active",
              },
            ],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result).toHaveLength(1);
      expect(result[0].id).toBe("c360.ops.gcs.robotics.drone.001");
      expect(result[0].idParts).toEqual({
        org: "c360",
        platform: "ops",
        domain: "robotics",
        system: "gcs",
        type: "drone",
        instance: "001",
      });
      expect(result[0].properties).toHaveLength(2);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should convert triples with literal objects to properties", () => {
      const backendResult = {
        entities: [
          {
            id: "c360.ops.gcs.robotics.drone.001",
            triples: [
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.property.name",
                object: "Drone 001",
              },
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "telemetry.sensor.altitude",
                object: 150.5,
              },
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.status.active",
                object: true,
              },
            ],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result[0].properties).toHaveLength(3);
      expect(result[0].properties[0]).toMatchObject({
        predicate: "core.property.name",
        object: "Drone 001",
      });
      expect(result[0].properties[1]).toMatchObject({
        predicate: "telemetry.sensor.altitude",
        object: 150.5,
      });
      expect(result[0].properties[2]).toMatchObject({
        predicate: "core.status.active",
        object: true,
      });
      expect(result[0].outgoing).toHaveLength(0);
      expect(result[0].incoming).toHaveLength(0);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should convert triples with 6-part entity IDs to relationships", () => {
      const backendResult = {
        entities: [
          {
            id: "c360.ops.gcs.robotics.drone.001",
            triples: [
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "fleet.membership.current",
                object: "c360.ops.gcs.robotics.fleet.alpha",
              },
            ],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result[0].properties).toHaveLength(0);
      expect(result[0].outgoing).toHaveLength(1);
      expect(result[0].outgoing[0]).toMatchObject({
        sourceId: "c360.ops.gcs.robotics.drone.001",
        targetId: "c360.ops.gcs.robotics.fleet.alpha",
        predicate: "fleet.membership.current",
      });
      expect(result[0].outgoing[0].id).toBe(
        "c360.ops.gcs.robotics.drone.001:fleet.membership.current:c360.ops.gcs.robotics.fleet.alpha",
      );
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should handle entities with no triples", () => {
      const backendResult = {
        entities: [
          {
            id: "c360.ops.gcs.robotics.drone.001",
            triples: [],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result).toHaveLength(1);
      expect(result[0].properties).toHaveLength(0);
      expect(result[0].outgoing).toHaveLength(0);
      expect(result[0].incoming).toHaveLength(0);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should distinguish between entity references and literal strings", () => {
      const backendResult = {
        entities: [
          {
            id: "c360.ops.gcs.robotics.drone.001",
            triples: [
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.property.manufacturer",
                object: "DJI Enterprise",
              },
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.property.model",
                object: "M30T",
              },
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "fleet.membership.current",
                object: "c360.ops.gcs.robotics.fleet.alpha",
              },
            ],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result[0].properties).toHaveLength(2);
      expect(result[0].properties.map((p) => p.predicate)).toContain(
        "core.property.manufacturer",
      );
      expect(result[0].properties.map((p) => p.predicate)).toContain(
        "core.property.model",
      );

      expect(result[0].outgoing).toHaveLength(1);
      expect(result[0].outgoing[0].predicate).toBe("fleet.membership.current");
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should handle malformed entity IDs (less than 6 parts)", () => {
      const backendResult = {
        entities: [
          {
            id: "invalid.id",
            triples: [
              {
                subject: "invalid.id",
                predicate: "core.property.name",
                object: "Invalid Entity",
              },
            ],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result).toHaveLength(1);
      expect(result[0].id).toBe("invalid.id");
      expect(result[0].idParts).toMatchObject({
        org: "invalid",
        platform: "id",
        domain: "unknown",
        system: "unknown",
        type: "unknown",
        instance: "unknown",
      });
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should handle entity references that are not in the entities list", () => {
      const backendResult = {
        entities: [
          {
            id: "c360.ops.gcs.robotics.drone.001",
            triples: [
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "fleet.membership.current",
                object: "c360.ops.gcs.robotics.fleet.beta",
              },
            ],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result).toHaveLength(1);
      expect(result[0].outgoing).toHaveLength(1);
      expect(result[0].outgoing[0].targetId).toBe(
        "c360.ops.gcs.robotics.fleet.beta",
      );
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should handle numeric and boolean object values correctly", () => {
      const backendResult = {
        entities: [
          {
            id: "c360.ops.gcs.robotics.drone.001",
            triples: [
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "telemetry.sensor.battery",
                object: 85,
              },
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "telemetry.sensor.temperature",
                object: 22.5,
              },
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.status.armed",
                object: false,
              },
            ],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result[0].properties).toHaveLength(3);
      expect(result[0].properties[0].object).toBe(85);
      expect(result[0].properties[1].object).toBe(22.5);
      expect(result[0].properties[2].object).toBe(false);
      expect(result[0].outgoing).toHaveLength(0);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should not create relationships for non-6-part string objects", () => {
      const backendResult = {
        entities: [
          {
            id: "c360.ops.gcs.robotics.drone.001",
            triples: [
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.property.notes",
                object: "some.string.with.dots.but.not.six",
              },
              {
                subject: "c360.ops.gcs.robotics.drone.001",
                predicate: "core.property.shortId",
                object: "abc.def",
              },
            ],
          },
        ],
      };

      const result = transformBackendEntities(backendResult.entities);

      expect(result[0].properties).toHaveLength(2);
      expect(result[0].outgoing).toHaveLength(0);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("should return empty array for no entities", () => {
      expect(transformBackendEntities([])).toEqual([]);
    });
  });

  describe("transformPathSearchResult", () => {
    const DRONE1 = "c360.ops.gcs.robotics.drone.001";
    const DRONE2 = "c360.ops.gcs.robotics.drone.002";
    const FLEET = "c360.ops.gcs.robotics.fleet.alpha";

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("builds ID-only entities with relationships from path steps", () => {
      const result = transformPathSearchResult({
        entities: [
          { id: DRONE1, depth: 0 },
          { id: FLEET, depth: 1 },
        ],
        paths: [[{ from: DRONE1, predicate: "fleet.membership.current", to: FLEET }]],
        truncated: false,
      });

      expect(result.map((e) => e.id)).toEqual([DRONE1, FLEET]);
      const drone = result.find((e) => e.id === DRONE1)!;
      const fleet = result.find((e) => e.id === FLEET)!;
      expect(drone.properties).toEqual([]);
      expect(drone.idParts.type).toBe("drone");
      expect(drone.outgoing).toHaveLength(1);
      expect(drone.outgoing[0]).toMatchObject({
        id: `${DRONE1}:fleet.membership.current:${FLEET}`,
        sourceId: DRONE1,
        targetId: FLEET,
        predicate: "fleet.membership.current",
      });
      expect(drone.incoming).toEqual([]);
      expect(fleet.incoming).toEqual(drone.outgoing);
      expect(fleet.outgoing).toEqual([]);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("yields one relationship for a step shared by several paths", () => {
      const shared = { from: DRONE1, predicate: "fleet.membership.current", to: FLEET };
      const result = transformPathSearchResult({
        entities: [
          { id: DRONE1, depth: 0 },
          { id: FLEET, depth: 1 },
          { id: DRONE2, depth: 2 },
        ],
        paths: [
          [shared],
          [shared, { from: FLEET, predicate: "fleet.member.drone", to: DRONE2 }],
        ],
        truncated: false,
      });

      const drone1 = result.find((e) => e.id === DRONE1)!;
      const fleet = result.find((e) => e.id === FLEET)!;
      const drone2 = result.find((e) => e.id === DRONE2)!;
      expect(drone1.outgoing).toHaveLength(1);
      expect(fleet.incoming).toHaveLength(1);
      expect(fleet.outgoing.map((r) => r.targetId)).toEqual([DRONE2]);
      expect(drone2.incoming.map((r) => r.sourceId)).toEqual([FLEET]);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("adds step endpoints missing from entities and tolerates absent depth", () => {
      const result = transformPathSearchResult({
        entities: [{ id: DRONE1 }],
        paths: [[{ from: DRONE1, predicate: "fleet.membership.current", to: FLEET }]],
        truncated: true,
      });

      expect(result.map((e) => e.id)).toEqual([DRONE1, FLEET]);
      expect(result[1].incoming[0].sourceId).toBe(DRONE1);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("handles a self-referential step", () => {
      const result = transformPathSearchResult({
        entities: [{ id: DRONE1, depth: 0 }],
        paths: [[{ from: DRONE1, predicate: "core.relationship.parent", to: DRONE1 }]],
        truncated: false,
      });

      expect(result).toHaveLength(1);
      expect(result[0].outgoing).toHaveLength(1);
      expect(result[0].incoming).toHaveLength(1);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("keeps distinct predicates between the same entities apart", () => {
      const result = transformPathSearchResult({
        entities: [
          { id: DRONE1, depth: 0 },
          { id: FLEET, depth: 1 },
        ],
        paths: [
          [{ from: DRONE1, predicate: "fleet.membership.current", to: FLEET }],
          [{ from: DRONE1, predicate: "fleet.membership.previous", to: FLEET }],
        ],
        truncated: false,
      });

      const drone = result.find((e) => e.id === DRONE1)!;
      expect(drone.outgoing.map((r) => r.predicate)).toEqual([
        "fleet.membership.current",
        "fleet.membership.previous",
      ]);
    });

    // spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
    it("returns an empty array for an empty result", () => {
      expect(
        transformPathSearchResult({ entities: [], paths: [], truncated: false }),
      ).toEqual([]);
    });
  });
});
