// @vitest-environment node
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { MockInstance } from "vitest";

vi.mock("$env/dynamic/private", async () => ({
  env: (await import("./testkit")).mockEnv,
}));

// The bundled fixture sets are valid by construction, so reaching the
// FIXTURE_INVALID path through the service needs a stand-in for their items.
const fixtureOverride = vi.hoisted(() => ({ items: undefined as unknown }));
vi.mock("./fixtureSource", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./fixtureSource")>();
  return {
    ...actual,
    loadFixtureSet: (name: string) => {
      const set = actual.loadFixtureSet(name);
      return set && fixtureOverride.items !== undefined ? { ...set, items: fixtureOverride.items } : set;
    },
  };
});

import { WORK_ITEM_REF_UNMATCHED_REASON } from "./overlays";
import {
  getItem,
  getItems,
  getPortfolio,
  getRuns,
  RUNS_NEED_ALL_PROGRAMS_REASON,
  WORK_PROBLEM_MESSAGE,
} from "./service";
import { callerWith, fakeBackend, operator, requestedUrls, setEnv, stubBackend, triple } from "./testkit";

let dir: string;
// Config problems are logged server-side; capture them so they neither clutter
// the run nor go unasserted.
let logged: MockInstance<typeof console.error>;

beforeEach(async () => {
  logged = vi.spyOn(console, "error").mockImplementation(() => {});
  dir = await mkdtemp(join(tmpdir(), "work-portfolio-"));
});

afterEach(async () => {
  setEnv({});
  fixtureOverride.items = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  await rm(dir, { recursive: true, force: true });
});

const validDocument = {
  programs: [
    {
      id: "c360",
      name: "c360",
      projects: [
        {
          id: "semteams",
          name: "SemTeams",
          repositories: [
            { owner: "C360Studio", name: "semteams" },
          ],
        },
      ],
    },
  ],
};

async function useDocument(document: unknown): Promise<string> {
  const path = join(dir, "portfolio.json");
  await writeFile(path, typeof document === "string" ? document : JSON.stringify(document));
  setEnv({
    WORK_SOURCE: "github",
    SEMTEAMS_PORTFOLIO_PATH: path,
    GITHUB_API_URL: "http://github.test",
    GITHUB_TOKEN: "ghp_secret",
  });
  return path;
}

describe("github source", () => {
  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("serves the operator's portfolio document and names github as the source", async () => {
    await useDocument(validDocument);
    const { status, body } = await getPortfolio(operator);
    expect(status).toBe(200);
    expect(body).toMatchObject({ source: "github", programs: [{ id: "c360" }] });
  });

  // spec: observable-work / Structured builder claim, review parity, and decision/hold gate overlays
  it("enumerates GitHub issues, PR claims, and review records through /api/work/items", async () => {
    await useDocument(validDocument);
    stubBackend((url) => {
      if (url.pathname === "/repos/C360Studio/semteams/issues") {
        return new Response(
          JSON.stringify([
            {
              number: 296,
              title: "Read-only work board",
              body: "Blocked by #290\n- [ ] #291 child",
              state: "open",
              labels: [{ name: "area:ui" }, { name: "status:needs-decision" }],
              assignees: [{ login: "coby" }],
              milestone: { title: "v0.2.0" },
            },
            {
              number: 318,
              title: "PR returned in issues endpoint should be ignored",
              state: "open",
              pull_request: { url: "https://api.github.com/repos/C360Studio/semteams/pulls/318" },
            },
          ]),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/repos/C360Studio/semteams/pulls") {
        return new Response(
          JSON.stringify([
            {
              number: 318,
              title: "ui(work): inline drawer (#296)",
              body: "Closes #296\n\nimplemented-by: Vega\nstop-point: Ready for review",
              state: "open",
              draft: false,
              head: { ref: "gemini/work-inline-drawer", sha: "0d948aaceb506471642117aa7236d3bda35cb4ed" },
            },
          ]),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/repos/C360Studio/semteams/issues/318/comments") {
        return new Response(
          JSON.stringify([
            {
              body: "<!-- semteams-review-record -->\ncommit: 0d948aac\nverdict: pass\nreviewer-lane: svelte-reviewer\nreviewed-by: svelte-reviewer",
            },
          ]),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response(JSON.stringify({ message: "not found" }), { status: 404 });
    });

    const { status, body } = await getItems(operator, "c360studio/semteams");
    expect(status).toBe(200);
    expect(body).toMatchObject({
      lookup: "complete",
      repository: "C360Studio/semteams",
      columns: ["Todo", "In Progress", "Done"],
      items: [
        {
          ref: "C360Studio/semteams#296",
          number: 296,
          column: "In Progress",
          claim: {
            state: "known",
            value: {
              kind: "agent-pr",
              agent_vendor: "gemini",
              holder: "Vega",
              pull_request: "C360Studio/semteams#318",
              stop_point: "Ready for review",
            },
          },
          review: {
            state: "known",
            value: {
              pull_request: "C360Studio/semteams#318",
              status: "current",
              reviewer_lane: "svelte-reviewer",
            },
          },
          gate: {
            state: "known",
            value: [
              { kind: "needs-decision" },
              { kind: "blocked", ref: "C360Studio/semteams#290" },
            ],
          },
        },
      ],
    });
  });

  // spec: observable-work / Explicit unknown overlays over scoped reads
  it("answers failed for items when GitHub returns an error, never an empty complete list", async () => {
    await useDocument(validDocument);
    stubBackend(() => new Response(JSON.stringify({ message: "rate limit" }), { status: 403 }));
    const { status, body } = await getItems(operator, "c360studio/semteams");
    expect(status).toBe(200);
    expect(body).toMatchObject({
      lookup: "failed",
      reason: "GET /repos/C360Studio/semteams/issues answered 403",
      repository: "C360Studio/semteams",
      items: [],
    });
  });

  // spec: observable-work / Explicit unknown overlays over scoped reads
  it("answers failed for one item when GitHub errors, and 404 when GitHub answers 404", async () => {
    await useDocument(validDocument);
    stubBackend(() => new Response(JSON.stringify({ message: "unavailable" }), { status: 502 }));
    const failed = await getItem(operator, "C360Studio", "semteams", "296");
    expect(failed.status).toBe(200);
    expect(failed.body).toEqual({
      lookup: "failed",
      reason: "GET /repos/C360Studio/semteams/issues/296 answered 502",
    });

    stubBackend(() => new Response(JSON.stringify({ message: "not found" }), { status: 404 }));
    const missing = await getItem(operator, "C360Studio", "semteams", "296");
    expect(missing.status).toBe(404);
    expect(missing.body).toMatchObject({ code: "ITEM_NOT_FOUND" });
  });

  // spec: observable-work / Linked runs are the runs recorded for the item
  it("resolves linked runs through run.issue.ref in lower case, and reports partial when unmatched", async () => {
    await useDocument(validDocument);
    const loopId = "loop_296";
    const loopEntity = `c360.semteams.agentic-loop.agent.execution.${loopId}`;
    const runEntity = `c360.semteams.chain.agent.execution.${loopId}`;

    stubBackend((url) => {
      if (url.hostname === "github.test") {
        if (url.pathname === "/repos/C360Studio/semteams/issues/296") {
          return new Response(
            JSON.stringify({ number: 296, title: "Item 296", state: "open", labels: [], assignees: [] }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          );
        }
        return new Response(JSON.stringify([]), { status: 200, headers: { "Content-Type": "application/json" } });
      }
      return fakeBackend({
        triples: [
          triple(loopEntity, "run.issue.ref", "c360studio/semteams#296"),
          triple(runEntity, "run.issue.ref", "c360studio/semteams#296"),
          triple(runEntity, "agent.run.phase", "executing"),
          triple(runEntity, "agent.run.handoff", loopId),
        ],
        loops: { [loopId]: { loop_id: loopId, state: "executing" } },
      })(url);
    });
    const matched = await getRuns(operator, "C360Studio", "semteams", "296");
    expect(matched.status).toBe(200);
    expect(matched.body).toMatchObject({
      lookup: "complete",
      runs: [
        {
          run_entity_id: runEntity,
          coordinator_loop_id: loopId,
          lookup: "complete",
          execution_stage: { state: "known", value: "executing" },
          needs_you: { state: "known", value: false },
        },
      ],
    });

    stubBackend((url) => {
      if (url.hostname === "github.test") {
        if (url.pathname === "/repos/C360Studio/semteams/issues/296") {
          return new Response(
            JSON.stringify({ number: 296, title: "Item 296", state: "open", labels: [], assignees: [] }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          );
        }
        return new Response(JSON.stringify([]), { status: 200, headers: { "Content-Type": "application/json" } });
      }
      return fakeBackend({ triples: [] })(url);
    });
    const unmatched = await getRuns(operator, "C360Studio", "semteams", "296");
    expect(unmatched.status).toBe(200);
    expect(unmatched.body).toEqual({
      lookup: "partial",
      reason: WORK_ITEM_REF_UNMATCHED_REASON,
      runs: [],
    });
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("hydrates GitHub Projects v2 columns and pm_status through /api/work/items when project_board is configured", async () => {
    await useDocument({
      programs: [
        {
          id: "c360",
          name: "c360",
          projects: [
            {
              id: "semteams",
              name: "SemTeams",
              repositories: [
                {
                  owner: "C360Studio",
                  name: "semteams",
                  project_board: {
                    owner: "C360Studio",
                    number: 4,
                    status_field: "Status",
                    priority_field: "Priority",
                  },
                },
              ],
            },
          ],
        },
      ],
    });

    stubBackend((url) => {
      if (url.pathname === "/graphql") {
        return new Response(
          JSON.stringify({
            data: {
              organization: {
                projectV2: {
                  fields: {
                    nodes: [
                      {
                        __typename: "ProjectV2SingleSelectField",
                        name: "Status",
                        options: [
                          { name: "Todo" },
                          { name: "In Progress" },
                          { name: "In Review" },
                          { name: "Done" },
                        ],
                      },
                    ],
                  },
                  items: {
                    pageInfo: { hasNextPage: false },
                    nodes: [
                      {
                        content: {
                          __typename: "Issue",
                          number: 296,
                          repository: { nameWithOwner: "C360Studio/semteams" },
                        },
                        fieldValues: {
                          nodes: [
                            {
                              __typename: "ProjectV2ItemFieldSingleSelectValue",
                              name: "In Review",
                              field: { name: "Status" },
                            },
                            {
                              __typename: "ProjectV2ItemFieldSingleSelectValue",
                              name: "P0",
                              field: { name: "Priority" },
                            },
                          ],
                        },
                      },
                    ],
                  },
                },
              },
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/repos/C360Studio/semteams/issues") {
        return new Response(
          JSON.stringify([
            {
              number: 296,
              title: "Read-only work board",
              state: "open",
              labels: [],
              assignees: [{ login: "coby" }],
            },
          ]),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/repos/C360Studio/semteams/pulls") {
        return new Response(JSON.stringify([]), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response(JSON.stringify({ message: "not found" }), { status: 404 });
    });

    const { status, body } = await getItems(operator, "c360studio/semteams");
    expect(status).toBe(200);
    expect(body).toMatchObject({
      lookup: "complete",
      columns: ["Todo", "In Progress", "In Review", "Done"],
      items: [
        {
          ref: "C360Studio/semteams#296",
          column: "In Review",
          pm_status: "In Review",
          priority: "P0",
        },
      ],
    });
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("still scopes to configured repositories", async () => {
    await useDocument(validDocument);
    expect((await getItems(operator, "someone/else")).status).toBe(404);
    expect((await getRuns(operator, "someone", "else", "1")).status).toBe(404);
  });
});

describe("invalid or missing portfolio document refuses the work API", () => {
  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("answers 503 with every validation issue on all four endpoints", async () => {
    await useDocument({
      programs: [
        { id: "c360", name: "c360", projects: [{ id: "x", name: "x", repositories: [{ owner: "o" }] }] },
        { id: "c360", name: "dup", projects: [] },
      ],
    });
    const results = [
      await getPortfolio(operator),
      await getItems(operator, "o/r"),
      await getItem(operator, "o", "r", "1"),
      await getRuns(operator, "o", "r", "1"),
    ];
    for (const { status, body } of results) {
      expect(status).toBe(503);
      expect(body).toMatchObject({ code: "PORTFOLIO_INVALID" });
      const issues = (body as { issues: { path: string; message: string }[] }).issues.map((i) => `${i.path}: ${i.message}`);
      expect(issues).toContain("$.programs[0].projects[0].repositories[0].name: required, must be a non-empty string");
      expect(issues).toContain('$.programs[1].id: duplicate program id "c360"');
    }
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("answers 503 when SEMTEAMS_PORTFOLIO_PATH is missing in github mode", async () => {
    setEnv({ WORK_SOURCE: "github" });
    const { status, body } = await getPortfolio(operator);
    expect(status).toBe(503);
    expect(body).toMatchObject({ code: "PORTFOLIO_PATH_REQUIRED" });
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("answers 503 for an unreadable file and for malformed JSON", async () => {
    setEnv({ WORK_SOURCE: "github", SEMTEAMS_PORTFOLIO_PATH: join(dir, "absent.json") });
    expect(await getPortfolio(operator)).toMatchObject({ status: 503, body: { code: "PORTFOLIO_UNREADABLE" } });
    await useDocument("{ not json");
    expect(await getPortfolio(operator)).toMatchObject({ status: 503, body: { code: "PORTFOLIO_UNREADABLE" } });
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("logs the path and the raw read/parse error server-side and never sends them", async () => {

    setEnv({ WORK_SOURCE: "github", SEMTEAMS_PORTFOLIO_PATH: join(dir, "absent.json") });
    const missing = await getPortfolio(operator);
    const path = await useDocument("{ not json");
    const malformed = await getPortfolio(operator);

    for (const result of [missing, malformed]) {
      expect(result.status).toBe(503);
      const wire = JSON.stringify(result.body);
      expect(wire).not.toContain(dir);
      expect(wire).not.toContain("ENOENT");
      expect(wire).not.toMatch(/JSON|Unexpected|position/);
      expect(Object.keys(result.body).sort()).toEqual(["code", "error"]);
    }

    const lines = logged.mock.calls.map((call) => call.join(" "));
    expect(lines.some((l) => l.includes("PORTFOLIO_UNREADABLE") && l.includes(join(dir, "absent.json")) && l.includes("ENOENT"))).toBe(true);
    expect(lines.some((l) => l.includes(path) && /JSON|Unexpected|position/.test(l))).toBe(true);
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("keeps the document path out of the invalid-document 503 while still naming every issue", async () => {
    const path = await useDocument({ programs: [{ id: "p" }] });
    const { status, body } = await getPortfolio(operator);
    expect(status).toBe(503);
    expect(JSON.stringify(body)).not.toContain(path);
    expect(body).toMatchObject({ code: "PORTFOLIO_INVALID" });
    expect((body as { issues: unknown[] }).issues.length).toBeGreaterThan(0);
    expect(logged.mock.calls.some((call) => call.join(" ").includes(path))).toBe(true);
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("does not echo an unrecognised WORK_SOURCE value back to the browser", async () => {
    setEnv({ WORK_SOURCE: "gitlab-secret-token" });
    const { status, body } = await getPortfolio(operator);
    expect(status).toBe(503);
    expect(body).toMatchObject({ code: "WORK_CONFIG_INVALID" });
    expect(JSON.stringify(body)).not.toContain("gitlab-secret-token");
    expect(logged.mock.calls.some((call) => call.join(" ").includes("gitlab-secret-token"))).toBe(true);
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("answers 503 FIXTURE_INVALID with the issues when a fixture's fields are mistyped", async () => {
    setEnv({ WORK_SOURCE: "fixture" });
    // A non-string pm_status used to throw at read time and surface as a 500.
    fixtureOverride.items = {
      "c360studio/semteams": { items: [{ number: 1, title: "t", state: "open", pm_status: 5 }] },
    };
    for (const result of [
      await getPortfolio(operator),
      await getItems(operator, "c360studio/semteams"),
      await getItem(operator, "c360studio", "semteams", "1"),
      await getRuns(operator, "c360studio", "semteams", "1"),
    ]) {
      expect(result.status).toBe(503);
      expect(result.body).toMatchObject({
        code: "FIXTURE_INVALID",
        issues: [{ path: "$[c360studio/semteams].items[0].pm_status", message: "must be a string" }],
      });
    }
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("does not let a stray SEMTEAMS_PORTFOLIO_PATH override a fixture set", async () => {
    setEnv({ WORK_SOURCE: "fixture", SEMTEAMS_PORTFOLIO_PATH: join(dir, "absent.json") });
    const { status, body } = await getPortfolio(operator);
    expect(status).toBe(200);
    expect(body).toMatchObject({ source: "fixture" });
  });
});

describe("unconfigured work source", () => {
  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("serves an empty portfolio marked unconfigured", async () => {
    setEnv({});
    expect(await getPortfolio(operator)).toEqual({ status: 200, body: { source: "unconfigured", programs: [] } });
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("answers 503 WORK_SOURCE_UNCONFIGURED on items, item and runs, not a 404 about a repository", async () => {
    setEnv({});
    const fetchMock = stubBackend(fakeBackend({}));
    for (const result of [
      await getItems(operator, "c360studio/semteams"),
      await getItem(operator, "c360studio", "semteams", "1"),
      await getRuns(operator, "c360studio", "semteams", "1"),
    ]) {
      expect(result.status).toBe(503);
      expect(result.body).toMatchObject({ code: "WORK_SOURCE_UNCONFIGURED" });
    }
    expect(fetchMock).not.toHaveBeenCalled();
  });

  // spec: observable-work / Work lens over GitHub issue-backed work items
  it("still answers a parameter error as 400 before looking at configuration", async () => {
    setEnv({});
    expect((await getItems(operator, null)).status).toBe(400);
    expect((await getItem(operator, "o", "r", "x")).status).toBe(400);
    expect((await getRuns(operator, "o", "r", "x")).status).toBe(400);
  });
});

// A portfolio with two programs: the reader may see the first one only.
const twoPrograms = {
  programs: [
    { id: "one", name: "One", projects: [{ id: "p1", name: "P1", repositories: [{ owner: "acme", name: "open" }] }] },
    {
      id: "two",
      name: "Two",
      projects: [
        { id: "p2", name: "Secret project", repositories: [{ owner: "acme", name: "hidden" }, { owner: "acme", name: "open" }] },
      ],
    },
  ],
};
const reader = callerWith({ programs: { one: "read" } });

describe("a person with a role on one program", () => {
  function githubWithEveryItem() {
    return stubBackend((url) =>
      url.pathname.endsWith("/issues/1")
        ? Response.json({ number: 1, title: "One", state: "open", labels: [], assignees: [] })
        : Response.json([]),
    );
  }

  // spec: sign-in / Work shows only the programs a person may read
  it("sees that program only", async () => {
    await useDocument(twoPrograms);
    const { status, body } = await getPortfolio(reader);
    expect(status).toBe(200);
    expect(body).toEqual({ source: "github", programs: [twoPrograms.programs[0]] });
    expect((await getPortfolio(operator)).body).toEqual({ source: "github", programs: twoPrograms.programs });
  });

  // spec: sign-in / Work shows only the programs a person may read
  it("gets the answer of an unknown repository for one that only a hidden program has", async () => {
    await useDocument(twoPrograms);
    const fetchMock = githubWithEveryItem();
    const answers = (name: string) =>
      Promise.all([getItems(reader, `acme/${name}`), getItem(reader, "acme", name, "1"), getRuns(reader, "acme", name, "1")]);
    const hidden = await answers("hidden");
    const unknown = await answers("absent");
    expect(hidden.map((a) => a.status)).toEqual([404, 404, 404]);
    expect(JSON.stringify(hidden).replaceAll("hidden", "absent")).toBe(JSON.stringify(unknown));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  // spec: sign-in / Work shows only the programs a person may read
  it("can read a repository that a hidden program lists too", async () => {
    await useDocument(twoPrograms);
    githubWithEveryItem();
    expect((await getItem(reader, "acme", "open", "1")).status).toBe(200);
  });

  // spec: sign-in / Work shows only the programs a person may read
  it("gets an empty portfolio, not an error, when its program is not in the document", async () => {
    await useDocument(twoPrograms);
    const gone = callerWith({ programs: { three: "admin" } });
    expect((await getPortfolio(gone)).body).toEqual({ source: "github", programs: [] });
  });

  // spec: sign-in / Work shows only the programs a person may read
  it("gets one program for a role on an id that reads like a wildcard or an object key", async () => {
    await useDocument({
      programs: ["*", "constructor", "all_programs"].map((id) => ({ id, name: id, projects: [] })),
    });
    const ids = async (programs: Record<string, "admin">) =>
      ((await getPortfolio(callerWith({ programs }))).body as { programs: { id: string }[] }).programs.map((p) => p.id);
    expect(await ids({ "*": "admin" })).toEqual(["*"]);
    expect(await ids({ all_programs: "admin" })).toEqual(["all_programs"]);
    expect(await ids({})).toEqual([]);
  });

  // spec: sign-in / Work shows only the programs a person may read
  it("is told only the code of a mistake in a hidden program, and the log has the rest", async () => {
    await useDocument({
      programs: [twoPrograms.programs[0], { id: "two", name: "Two", projects: [{ id: "p2", name: "Secret project" }, { id: "p2", name: "Again", repositories: [] }] }],
    });
    for (const { status, body } of [
      await getPortfolio(reader),
      await getItems(reader, "acme/open"),
      await getItem(reader, "acme", "open", "1"),
      await getRuns(reader, "acme", "open", "1"),
    ]) {
      expect(status).toBe(503);
      expect(body).toEqual({ code: "PORTFOLIO_INVALID", error: WORK_PROBLEM_MESSAGE });
    }
    expect(logged.mock.calls.join()).toContain('duplicate project id "p2"');
    expect((await getPortfolio(operator)).body).toHaveProperty("issues");
  });

  // spec: sign-in / Work shows only the programs a person may read
  it("gets unknown with a reason for an item's runs, never none, and the backend is not asked", async () => {
    await useDocument(twoPrograms);
    const github = githubWithEveryItem();
    expect(await getRuns(reader, "acme", "open", "1")).toEqual({
      status: 200,
      body: { lookup: "failed", reason: RUNS_NEED_ALL_PROGRAMS_REASON, runs: [] },
    });
    expect(new Set(requestedUrls(github).map((u) => u.host))).toEqual(new Set(["github.test"]));

    // Fixture item 311 declares no run, so an operator is told there is none.
    setEnv({ WORK_SOURCE: "fixture" });
    const fixtureReader = callerWith({ programs: { c360: "read" } });
    expect((await getRuns(operator, "c360studio", "semteams", "311")).body).toEqual({ lookup: "complete", runs: [] });
    expect((await getRuns(fixtureReader, "c360studio", "semteams", "311")).body).toMatchObject({ lookup: "failed" });
  });
});

describe("who the work API reads as", () => {
  // spec: sign-in / Work shows only the programs a person may read
  it("sends the caller's cookie to the backend, and never to GitHub", async () => {
    await useDocument(validDocument);
    const fetchMock = stubBackend((url) => {
      if (url.pathname.endsWith("/issues/1")) return Response.json({ number: 1, title: "t", state: "open", labels: [], assignees: [] });
      if (url.host === "github.test") return Response.json([]);
      return fakeBackend({
        triples: [triple("a.b.chain.agent.execution.r1", "run.issue.ref", "c360studio/semteams#1"), triple("a.b.chain.agent.execution.r1", "agent.run.handoff", "r1")],
        loops: { r1: { state: "complete" } },
      })(url);
    });
    await getRuns(operator, "C360Studio", "semteams", "1");
    const calls = fetchMock.mock.calls as unknown as [string, RequestInit | undefined][];
    const cookies = calls.map(([url, init]) => ({
      path: new URL(url).pathname,
      github: new URL(url).host === "github.test",
      cookie: new Headers(init?.headers).get("cookie"),
    }));
    expect(cookies.filter((c) => c.github && c.cookie !== null)).toEqual([]);
    const backend = cookies.filter((c) => !c.github);
    expect(backend.map((c) => c.path)).toContain("/graph/triples");
    expect(backend.map((c) => c.path)).toContain("/teams-dispatch/loops/r1");
    expect(new Set(backend.map((c) => c.cookie))).toEqual(new Set([operator.cookie]));
  });

  // spec: sign-in / Work shows only the programs a person may read
  it("answers 401 with no work data when no caller was set", async () => {
    setEnv({ WORK_SOURCE: "fixture" });
    for (const result of [
      await getPortfolio(undefined),
      await getItems(undefined, "c360studio/semteams"),
      await getItem(undefined, "c360studio", "semteams", "311"),
      await getRuns(undefined, "c360studio", "semteams", "311"),
    ]) {
      expect(result).toEqual({ status: 401, body: { code: "NOT_SIGNED_IN", error: "not signed in" } });
    }
  });
});
