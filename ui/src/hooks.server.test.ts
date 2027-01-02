// @vitest-environment node
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("$env/dynamic/private", async () => ({
  env: (await import("$lib/server/work/testkit")).mockEnv,
}));

import { handle, handleFetch } from "./hooks.server";
import { setEnv } from "$lib/server/work/testkit";

const answer = { sign_in: "on", person: { id: "ada", name: "Ada" }, all_programs: "read", programs: {} };
const backend = vi.fn<typeof fetch>();
const resolve = vi.fn(async () => new Response("work data"));

beforeEach(() => {
  setEnv({ BACKEND_HOST: "backend:8080" });
  vi.stubGlobal("fetch", backend);
  vi.spyOn(console, "error").mockImplementation(() => {});
  vi.spyOn(console, "log").mockImplementation(() => {});
  backend.mockReset();
  resolve.mockClear();
});

afterEach(() => {
  setEnv({});
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function eventFor(routeId: string | null, path: string, cookie?: string) {
  const url = new URL(path, "https://semteams.test");
  return {
    route: { id: routeId },
    url,
    locals: {} as App.Locals,
    request: new Request(url, { headers: cookie ? { cookie } : {} }),
  };
}

async function request(routeId: string | null, path: string, cookie?: string) {
  const event = eventFor(routeId, path, cookie);
  const response = await handle({ event, resolve } as unknown as Parameters<typeof handle>[0]);
  return { response, event };
}

describe("the session check in front of /api/*", () => {
  // spec: sign-in / Work shows only the programs a person may read
  it("runs the route as the person the backend names", async () => {
    backend.mockResolvedValue(Response.json(answer));
    const { response, event } = await request("/api/work/portfolio", "/api/work/portfolio", "semteams_session=t");
    expect(await response.text()).toBe("work data");
    expect(event.locals.caller).toEqual({ session: answer, cookie: "semteams_session=t" });
    const [url, init] = backend.mock.calls[0];
    expect(url).toBe("http://backend:8080/auth/session");
    expect(new Headers(init?.headers).get("cookie")).toBe("semteams_session=t");
  });

  // spec: sign-in / Work shows only the programs a person may read
  it.each([
    ["/api/work/portfolio", "/api/work/portfolio"],
    ["/api/ai/chat", "/api/ai/chat"],
    ["/api/work/portfolio", "/%61pi/work/portfolio"],
  ])("answers 401 for %s at %s without a session, and the route does not run", async (routeId, path) => {
    backend.mockResolvedValue(Response.json({ code: "NOT_SIGNED_IN" }, { status: 401 }));
    const { response } = await request(routeId, path);
    expect(response.status).toBe(401);
    expect(response.headers.get("Cache-Control")).toBe("no-store");
    expect(resolve).not.toHaveBeenCalled();
  });

  // spec: sign-in / Work shows only the programs a person may read
  it.each<[string, () => Promise<Response>]>([
    ["cannot be reached", () => Promise.reject(new Error("connect ECONNREFUSED"))],
    ["answers 502", async () => new Response("", { status: 502 })],
    ["answers 403", async () => new Response("", { status: 403 })],
    ["answers a page, not JSON", async () => new Response("<html>")],
    ["answers a role it does not know", async () => Response.json({ ...answer, all_programs: "owner" })],
    ["answers a program role it does not know", async () => Response.json({ ...answer, programs: { a: 1 } })],
    ["answers no person", async () => Response.json({ sign_in: "on", programs: {} })],
  ])("answers 503 with no work data when the backend %s", async (_name, reply) => {
    backend.mockImplementation(reply);
    const { response } = await request("/api/work/portfolio", "/api/work/portfolio", "semteams_session=t");
    expect(response.status).toBe(503);
    expect(await response.json()).toMatchObject({ code: "SESSION_CHECK_FAILED" });
    expect(resolve).not.toHaveBeenCalled();
  });

  // spec: sign-in / Work shows only the programs a person may read
  it("leaves page shells alone, which hold no data", async () => {
    for (const [routeId, path] of [["/work", "/work"], [null, "/api/absent"]] as const) {
      await request(routeId, path);
    }
    expect(resolve).toHaveBeenCalledTimes(2);
    expect(backend).not.toHaveBeenCalled();
  });
});

describe("backend reads while a page is rendered", () => {
  const read = async (target: string, cookie?: string) => {
    const fetchInside = vi.fn(async (_request: Request) => new Response("{}"));
    await handleFetch({
      event: eventFor("/admin/flows", "/admin/flows", cookie),
      request: new Request(target),
      fetch: fetchInside,
    } as unknown as Parameters<typeof handleFetch>[0]);
    const sent = fetchInside.mock.calls[0][0];
    return { url: sent.url, cookie: sent.headers.get("cookie") };
  };

  // spec: sign-in / Every backend request has a verified person and role
  it("go to the backend with the caller's cookie", async () => {
    expect(await read("https://semteams.test/components/list", "semteams_session=t")).toEqual({
      url: "http://backend:8080/components/list",
      cookie: "semteams_session=t",
    });
    expect((await read("https://semteams.test/components/list")).cookie).toBeNull();
  });

  // spec: sign-in / Every backend request has a verified person and role
  it("never send the cookie to another site, whatever its path", async () => {
    expect(await read("https://elsewhere.test/components/list", "semteams_session=t")).toEqual({
      url: "https://elsewhere.test/components/list",
      cookie: null,
    });
  });
});
