// GraphQL API client
// Handles GraphQL queries for knowledge graph operations

import type { BackendEntity, PathSearchResult } from "$lib/types/graph";

const GRAPHQL_ENDPOINT = "/graphql";

interface GraphQLErrorEntry {
  message: string;
  path?: string[];
  extensions?: { class?: unknown; code?: unknown };
}

/**
 * A failed graph query. `errorClass` and `code` come from
 * `errors[0].extensions.class` / `.code`, which both the frozen gateway
 * (`gateway/graph-gateway/component.go:1492-1502` at the SemStreams pin) and
 * SemEngine's (`gateway/graph-gateway/component.go:193-202` at alpha.16) set
 * from the responder's classified error. Classify failures by these (and the
 * HTTP status), never by words in `message`: SemEngine replaces resolver
 * text with `request to <subject> failed`.
 */
export class GraphApiError extends Error {
  public readonly errorClass?: string;
  public readonly code?: string;

  constructor(
    message: string,
    public statusCode: number,
    public details?: unknown,
    classification?: { errorClass?: string; code?: string },
  ) {
    super(message);
    this.name = "GraphApiError";
    this.errorClass = classification?.errorClass;
    this.code = classification?.code;
  }
}

/**
 * True when a graph query failed by running out of time: HTTP 504 (both
 * gateways answer a query past their deadline with 504 "request timeout"),
 * or an error whose class is `timeout` or whose code names a timeout or
 * deadline.
 */
export function isGraphTimeout(error: GraphApiError): boolean {
  if (error.statusCode === 504) return true;
  if (error.errorClass === "timeout") return true;
  return /timeout|deadline/i.test(error.code ?? "");
}

interface GraphQLRequest {
  query: string;
  variables: Record<string, unknown>;
}

interface GraphQLResponse<T> {
  data?: T;
  errors?: GraphQLErrorEntry[];
  extensions?: Record<string, unknown>;
}

function classificationOf(entry: GraphQLErrorEntry | undefined): {
  errorClass?: string;
  code?: string;
} {
  const ext = entry?.extensions;
  return {
    errorClass: typeof ext?.class === "string" ? ext.class : undefined,
    code: typeof ext?.code === "string" ? ext.code : undefined,
  };
}

async function executeQuery<T>(
  query: string,
  variables: Record<string, unknown>,
  operationName: string,
): Promise<T> {
  const request: GraphQLRequest = {
    query,
    variables,
  };

  let response: Response;
  try {
    response = await fetch(GRAPHQL_ENDPOINT, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify(request),
    });
  } catch (error) {
    throw new GraphApiError(
      `Network error during ${operationName}: ${error instanceof Error ? error.message : "Unknown error"}`,
      0,
      { originalError: error },
    );
  }

  if (!response.ok) {
    // Both gateways answer a GraphQL error body on 4xx/5xx; keep its
    // message and classification when it decodes.
    const body: GraphQLResponse<T> | undefined = await response
      .json()
      .catch(() => undefined);
    const first = Array.isArray(body?.errors) ? body.errors[0] : undefined;
    throw new GraphApiError(
      typeof first?.message === "string" && first.message !== ""
        ? first.message
        : `${operationName} failed: ${response.statusText}`,
      response.status,
      body?.errors ? { errors: body.errors } : undefined,
      classificationOf(first),
    );
  }

  let data: GraphQLResponse<T>;
  try {
    data = await response.json();
  } catch (error) {
    throw new GraphApiError(
      `Invalid JSON response from ${operationName}`,
      500,
      { originalError: error },
    );
  }

  if (data.errors && data.errors.length > 0) {
    throw new GraphApiError(
      data.errors[0].message,
      200,
      { errors: data.errors },
      classificationOf(data.errors[0]),
    );
  }

  if (!data.data) {
    throw new GraphApiError(`No data in ${operationName} response`, 500);
  }

  return data.data;
}

export const graphApi = {
  /**
   * Execute pathSearch to find entities reachable from `startEntity` and
   * the path steps that reach them. Sends only what SemEngine's
   * `schema.graphql` declares: `direction` (required there; "outgoing" is
   * the frozen graph-query default, `processor/graph-query/pathrag.go:122-125`,
   * so results do not change), `predicates` only when set, and selects
   * `entities { id depth }`, `paths { from predicate to }`, `truncated`.
   * `depth` is absent on the frozen pin until #404.
   */
  async pathSearch(
    startEntity: string,
    options: {
      direction?: "outgoing" | "incoming" | "both";
      maxDepth?: number;
      maxNodes?: number;
      predicates?: string[];
    } = {},
  ): Promise<PathSearchResult> {
    const query = `
      query PathSearch($startEntity: String!, $direction: String!, $maxDepth: Int!, $maxNodes: Int, $predicates: [String]) {
        pathSearch(startEntity: $startEntity, direction: $direction, maxDepth: $maxDepth, maxNodes: $maxNodes, predicates: $predicates) {
          entities {
            id
            depth
          }
          paths {
            from
            predicate
            to
          }
          truncated
        }
      }
    `;

    const variables: Record<string, unknown> = {
      startEntity,
      direction: options.direction ?? "outgoing",
      maxDepth: options.maxDepth ?? 3,
      maxNodes: options.maxNodes ?? 100,
    };
    if (options.predicates && options.predicates.length > 0) {
      variables.predicates = options.predicates;
    }

    const data = await executeQuery<{ pathSearch: PathSearchResult | null }>(
      query,
      variables,
      "pathSearch",
    );

    if (!data.pathSearch) {
      throw new GraphApiError("No pathSearch data in response", 500);
    }

    return {
      entities: data.pathSearch.entities ?? [],
      paths: data.pathSearch.paths ?? [],
      truncated: data.pathSearch.truncated ?? false,
    };
  },

  /**
   * Get a single entity by ID.
   */
  async getEntity(id: string): Promise<BackendEntity> {
    // beta.160 graph-query contract closure: entity(id:) returns
    // ExactEntity { entity, kvRevision } — the revision-bearing exact
    // read. We surface only the entity; kvRevision matters to writers
    // doing CAS reconciles, which the UI never does.
    const query = `
      query GetEntity($id: String!) {
        entity(id: $id) {
          entity {
            id
            triples {
              subject
              predicate
              object
            }
          }
          kvRevision
        }
      }
    `;

    const variables = { id };

    const data = await executeQuery<{
      entity: { entity: BackendEntity | null; kvRevision: number } | null;
    }>(query, variables, "getEntity");

    if (!data.entity?.entity) {
      throw new GraphApiError(`Entity ${id} not found`, 404);
    }

    return data.entity.entity;
  },

  /**
   * Get entities matching a prefix.
   */
  async getEntitiesByPrefix(
    prefix: string,
    limit: number = 50,
  ): Promise<BackendEntity[]> {
    // beta.160 graph-query contract closure: entitiesByPrefix returns
    // EntityPage { entities, next_cursor } with an opaque cursor. One
    // page of `limit` matches the pre-160 single-request behavior;
    // callers wanting deeper pages thread next_cursor themselves.
    const query = `
      query GetEntitiesByPrefix($prefix: String!, $limit: Int!) {
        entitiesByPrefix(prefix: $prefix, limit: $limit) {
          entities {
            id
            triples {
              subject
              predicate
              object
            }
          }
          next_cursor
        }
      }
    `;

    const variables = { prefix, limit };

    const data = await executeQuery<{
      entitiesByPrefix: { entities: BackendEntity[]; next_cursor: string };
    }>(query, variables, "getEntitiesByPrefix");

    return data.entitiesByPrefix.entities ?? [];
  },
};
