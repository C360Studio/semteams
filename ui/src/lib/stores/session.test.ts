import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const ada = { sign_in: "on", person: { id: "ada", name: "Ada" }, all_programs: "write", programs: {} };
const ben = { ...ada, person: { id: "ben", name: "Ben" } };
const backend = vi.fn<typeof fetch>();
const reload = vi.fn();
let session: typeof import("./session.svelte").session;
let unwatch: (() => void) | undefined;

beforeEach(async () => {
  vi.resetModules();
  backend.mockReset();
  reload.mockReset();
  vi.stubGlobal("fetch", backend);
  vi.stubGlobal("location", { href: "http://semteams.test/work", origin: "http://semteams.test", reload });
  ({ session } = await import("./session.svelte"));
});

afterEach(() => {
  unwatch?.();
  unwatch = undefined;
  vi.unstubAllGlobals();
});

const signedOut = () => Response.json({ code: "NOT_SIGNED_IN" }, { status: 401 });
async function signIn(as: unknown = ada) {
  backend.mockResolvedValueOnce(Response.json(as));
  await session.check();
}

describe("who is signed in", () => {
  // spec: sign-in / Only a listed account gets a session
  it("is not known until the backend answers, and then has the answer's name and roles", async () => {
    expect(session.phase).toBe("checking");
    await signIn();
    expect(session.phase).toBe("signed-in");
    expect(session.person).toEqual(ada.person);
    expect([session.allows("read"), session.allows("write"), session.allows("admin")]).toEqual([true, true, false]);
  });

  // spec: sign-in / Only a listed account gets a session
  it("is nobody on 401", async () => {
    backend.mockResolvedValue(signedOut());
    await session.check();
    expect(session.phase).toBe("signed-out");
    expect(session.allows("read")).toBe(false);
  });

  // spec: sign-in / Only a listed account gets a session
  it("gives a role on single programs nothing on all programs", async () => {
    await signIn({ ...ada, all_programs: undefined, programs: { "*": "admin", all_programs: "admin" } });
    expect(session.phase).toBe("signed-in");
    expect(session.allows("read")).toBe(false);
  });

  // spec: sign-in / Only a listed account gets a session
  it.each<[string, () => Promise<Response>]>([
    ["is unreachable", () => Promise.reject(new TypeError("Failed to fetch"))],
    ["answers 502", async () => new Response("", { status: 502 })],
    ["answers a page", async () => new Response("<html>")],
    ["answers the wrong shape", async () => Response.json({ sign_in: "maybe" })],
  ])("is unavailable when the backend %s, and someone signed in keeps working", async (_name, reply) => {
    backend.mockImplementation(reply);
    await session.check();
    expect(session.phase).toBe("unavailable");

    backend.mockReset();
    await signIn();
    backend.mockImplementation(reply);
    await session.check();
    expect(session.phase).toBe("signed-in");
  });

  // spec: sign-in / Only a listed account gets a session
  it("starts the page again when another person has signed in, also after this session ended", async () => {
    await signIn();
    await signIn(ada);
    expect(reload).not.toHaveBeenCalled();
    backend.mockResolvedValueOnce(signedOut());
    await session.check();
    await signIn(ben);
    expect(reload).toHaveBeenCalledOnce();
    expect(session.person).toBeNull();
  });
});

describe("signing out", () => {
  // spec: sign-in / Only a listed account gets a session
  it("posts to the backend and ends the session here", async () => {
    await signIn();
    backend.mockResolvedValueOnce(new Response(null, { status: 204 }));
    await session.signOut();
    expect(backend).toHaveBeenLastCalledWith("/auth/logout", { method: "POST" });
    expect(session.phase).toBe("signed-out");
  });

  // spec: sign-in / Only a listed account gets a session
  it("says so when it did not work, and does not pretend", async () => {
    await signIn();
    for (const reply of [() => Promise.reject(new TypeError("down")), async () => new Response("", { status: 502 })]) {
      backend.mockImplementationOnce(reply);
      await session.signOut();
      expect(session.phase).toBe("signed-in");
      expect(session.signOutFailed).toBe(true);
    }
  });

  // spec: sign-in / Only a listed account gets a session
  it("is not undone by an older answer that arrives late", async () => {
    await signIn();
    let answerLate: (r: Response) => void = () => {};
    backend.mockReturnValueOnce(new Promise((done) => (answerLate = done)));
    const checking = session.check();
    backend.mockResolvedValueOnce(new Response(null, { status: 204 }));
    await session.signOut();
    answerLate(Response.json(ada));
    await checking;
    expect(session.phase).toBe("signed-out");
  });
});

describe("a session that ends while working", () => {
  // spec: sign-in / Every backend request has a verified person and role
  it("is noticed from any request to this site, and the caller still gets the answer", async () => {
    await signIn();
    unwatch = session.watch();
    backend.mockResolvedValueOnce(new Response("", { status: 403 }));
    await window.fetch("/teams-dispatch/loops");
    expect(session.phase).toBe("signed-in");

    backend.mockResolvedValueOnce(signedOut());
    expect((await window.fetch(new URL("http://semteams.test/api/work/portfolio"))).status).toBe(401);
    expect(session.phase).toBe("signed-out");
  });

  // spec: sign-in / Every backend request has a verified person and role
  it("is not read from another site's 401", async () => {
    await signIn();
    unwatch = session.watch();
    backend.mockResolvedValueOnce(signedOut());
    await window.fetch("https://elsewhere.test/x");
    expect(session.phase).toBe("signed-in");
  });

  // spec: sign-in / Every backend request has a verified person and role
  it("is asked about again when the person returns to the tab, until the watch stops", async () => {
    await signIn();
    unwatch = session.watch();
    backend.mockResolvedValue(signedOut());
    document.dispatchEvent(new Event("visibilitychange"));
    await vi.waitFor(() => expect(session.phase).toBe("signed-out"));

    unwatch();
    backend.mockClear();
    document.dispatchEvent(new Event("visibilitychange"));
    expect(backend).not.toHaveBeenCalled();
    expect(window.fetch).toBe(backend);
  });
});
