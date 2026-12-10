// GraphQL data transformation
// Converts backend GraphQL responses to frontend graph structures

import type {
  BackendEntity,
  GraphEntity,
  GraphRelationship,
  PathSearchResult,
  TripleProperty,
} from "$lib/types/graph";
import {
  createRelationshipId,
  isEntityReference,
  parseEntityId,
} from "$lib/types/graph";

function newGraphEntity(id: string): GraphEntity {
  return {
    id,
    idParts: parseEntityId(id),
    properties: [],
    outgoing: [],
    incoming: [],
  };
}

/**
 * Transform backend entities (from `entity` or `entitiesByPrefix`) to
 * GraphEntity array. A triple whose object is a 6-part entity ID becomes an
 * outgoing relationship; any other object becomes a property.
 */
export function transformBackendEntities(
  backendEntities: BackendEntity[],
): GraphEntity[] {
  const entityMap = new Map<string, GraphEntity>();

  for (const backendEntity of backendEntities) {
    const entity = newGraphEntity(backendEntity.id);
    entityMap.set(backendEntity.id, entity);

    for (const triple of backendEntity.triples ?? []) {
      if (isEntityReference(triple.object)) {
        // This is a relationship (object is an entity ID)
        const relationship: GraphRelationship = {
          id: createRelationshipId(
            triple.subject,
            triple.predicate,
            triple.object,
          ),
          sourceId: triple.subject,
          targetId: triple.object,
          predicate: triple.predicate,
          confidence: 1.0, // Default confidence
          timestamp: Date.now(), // Default timestamp
        };
        entity.outgoing.push(relationship);
      } else {
        // This is a property (object is a literal value)
        const property: TripleProperty = {
          predicate: triple.predicate,
          object: triple.object,
          confidence: 1.0, // Default confidence
          source: "unknown", // Default source
          timestamp: Date.now(), // Default timestamp
        };
        entity.properties.push(property);
      }
    }
  }

  return Array.from(entityMap.values());
}

/**
 * Transform a pathSearch result to GraphEntity array. pathSearch answers
 * entity IDs and path steps only (SemEngine `schema.graphql`: `PathEntity
 * { id depth }`, `paths: [[Edge { from predicate to }]]`), so the entities
 * returned here carry no properties: they are ID-only placeholders whose
 * relationships come from the path steps. A step shared by several paths
 * yields one relationship (outgoing on `from`, incoming on `to`). Callers
 * that need details fetch them with `graphApi.getEntity` and must not
 * upsert these placeholders over entities already loaded.
 */
export function transformPathSearchResult(
  result: PathSearchResult,
): GraphEntity[] {
  const entityMap = new Map<string, GraphEntity>();
  const ensure = (id: string): GraphEntity => {
    let entity = entityMap.get(id);
    if (!entity) {
      entity = newGraphEntity(id);
      entityMap.set(id, entity);
    }
    return entity;
  };

  for (const pathEntity of result.entities ?? []) {
    ensure(pathEntity.id);
  }

  const seen = new Set<string>();
  for (const path of result.paths ?? []) {
    for (const step of path ?? []) {
      const id = createRelationshipId(step.from, step.predicate, step.to);
      if (seen.has(id)) continue;
      seen.add(id);
      const relationship: GraphRelationship = {
        id,
        sourceId: step.from,
        targetId: step.to,
        predicate: step.predicate,
        confidence: 1.0, // Default confidence
        timestamp: Date.now(), // Default timestamp
      };
      ensure(step.from).outgoing.push(relationship);
      ensure(step.to).incoming.push(relationship);
    }
  }

  return Array.from(entityMap.values());
}
