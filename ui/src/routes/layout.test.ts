import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { screen } from "@testing-library/svelte";
import userEvent from "@testing-library/user-event";

const pageMock = vi.hoisted(() => ({
  route: { id: "/" as string | null },
  url: new URL("http://localhost/?task=t1"),
}));
vi.mock("$app/state", () => ({ page: pageMock }));

const backend = vi.fn<typeof fetch>();
const started = vi.fn();
const stopped = vi.fn();
// Loaded anew for each test, as a page load does, with the Svelte they share.
let Layout: typeof import("./+layout.svelte").default;
let testing: typeof import("@testing-library/svelte");
let svelte: typeof import("svelte");

beforeEach(async () => {
  vi.resetModules();
  backend.mockReset();
  started.mockReset();
  stopped.mockReset();
  pageMock.route.id = "/";
  vi.stubGlobal("fetch", backend);
  const { agentStore } = await import("$lib/stores/agentStore.svelte");
  const { systemStatus } = await import("$lib/stores/systemStatus.svelte");
  const { runStatus } = await import("$lib/stores/runStatus.svelte");
  const { controlsStore } = await import("$lib/stores/controlsStore.svelte");
  vi.spyOn(agentStore, "connect").mockImplementation(() => started("agentStore"));
  vi.spyOn(agentStore, "disconnect").mockImplementation(() => stopped("agentStore"));
  for (const [name, store] of Object.entries({ systemStatus, runStatus, controlsStore })) {
    vi.spyOn(store, "start").mockImplementation(() => started(name));
    vi.spyOn(store, "stop").mockImplementation(() => stopped(name));
  }
  svelte = await import("svelte");
  testing = await import("@testing-library/svelte");
  Layout = (await import("./+layout.svelte")).default;
});

afterEach(() => {
  testing.cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const everyStore = ["agentStore", "systemStatus", "runStatus", "controlsStore"];
const names = (mock: typeof started) => mock.mock.calls.map(([name]) => name);
const signedOut = () => Response.json({ code: "NOT_SIGNED_IN" }, { status: 401 });

function open(answer: Response | Promise<Response>) {
  backend.mockImplementation(async () => (await answer).clone());
  const children = svelte.createRawSnippet(() => ({ render: () => `<p data-testid="page">the page</p>` }));
  return testing.render(Layout, { children });
}

function person(roles: object, signIn = "on") {
  return Response.json({ sign_in: signIn, person: { id: "ada", name: "Ada" }, programs: {}, ...roles });
}

describe("the page before there is a session", () => {
  // spec: sign-in / Only a listed account gets a session
  it("shows a sign-in screen, puts focus on its button, and starts no store", async () => {
    open(signedOut());
    const signIn = await screen.findByTestId("sign-in");
    expect(signIn).toHaveFocus();
    expect(signIn).toHaveAccessibleName("Sign in");
    expect(signIn).toHaveAttribute("href", "/auth/login?return_to=%2F%3Ftask%3Dt1");
    expect(screen.queryByTestId("page")).not.toBeInTheDocument();
    expect(screen.queryByTestId("top-nav")).not.toBeInTheDocument();
    expect(screen.queryByTestId("chat-input")).not.toBeInTheDocument();
    expect(started).not.toHaveBeenCalled();
  });

  // spec: sign-in / Only a listed account gets a session
  it("starts nothing while the answer is on its way", async () => {
    open(new Promise(() => {}));
    expect(screen.getByTestId("sign-in-screen")).toHaveAttribute("data-phase", "checking");
    expect(screen.queryByTestId("sign-in")).not.toBeInTheDocument();
    expect(started).not.toHaveBeenCalled();
  });

  // spec: sign-in / Only a listed account gets a session
  it("offers another try when the backend does not answer", async () => {
    open(new Response("", { status: 502 }));
    const retry = await screen.findByTestId("session-retry");
    expect(retry).toHaveFocus();
    backend.mockResolvedValue(person({ all_programs: "read" }));
    await userEvent.click(retry);
    expect(await screen.findByTestId("page")).toBeInTheDocument();
  });
});

describe("the page with a session", () => {
  // spec: sign-in / Only a listed account gets a session
  it("shows the name and a sign-out button, and signing out brings the sign-in screen back", async () => {
    open(person({ all_programs: "write" }));
    expect(await screen.findByTestId("person-name")).toHaveTextContent("Ada");
    expect(screen.getByTestId("page")).toBeInTheDocument();
    expect(screen.getByTestId("chat-input")).toBeInTheDocument();
    expect(screen.queryByTestId("sign-in-off")).not.toBeInTheDocument();
    expect(names(started)).toEqual(everyStore);

    backend.mockResolvedValue(new Response(null, { status: 204 }));
    await userEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(await screen.findByTestId("sign-in")).toHaveFocus();
    expect(screen.queryByTestId("page")).not.toBeInTheDocument();
    expect(names(stopped)).toEqual(everyStore);
  });

  // spec: sign-in / Only a listed account gets a session
  it("keeps the page and says so when signing out fails", async () => {
    open(person({ all_programs: "write" }));
    await screen.findByTestId("person-name");
    backend.mockRejectedValue(new TypeError("down"));
    await userEvent.click(screen.getByTestId("sign-out"));
    expect(await screen.findByTestId("sign-out-failed")).toHaveAttribute("role", "alert");
    expect(screen.getByTestId("page")).toBeInTheDocument();
  });

  // spec: sign-in / Only a listed account gets a session
  it("brings the sign-in screen back on a 401 while working", async () => {
    open(person({ all_programs: "read" }));
    await screen.findByTestId("page");
    backend.mockResolvedValue(signedOut());
    await window.fetch("/teams-dispatch/loops");
    expect(await screen.findByTestId("sign-in")).toHaveFocus();
    expect(names(stopped)).toEqual(everyStore);
  });
});

describe("what each role is shown", () => {
  // spec: sign-in / Every backend request has a verified person and role
  it("gives a reader the runs, and no chat bar or admin link", async () => {
    open(person({ all_programs: "read" }));
    expect(await screen.findByTestId("page")).toBeInTheDocument();
    expect(screen.getByTestId("global-status")).toBeInTheDocument();
    expect(screen.queryByTestId("chat-input")).not.toBeInTheDocument();
    expect(screen.queryByTestId("admin-link")).not.toBeInTheDocument();
  });

  // spec: sign-in / Every backend request has a verified person and role
  it("gives an admin the admin link", async () => {
    open(person({ all_programs: "admin" }));
    expect(await screen.findByTestId("admin-link")).toBeInTheDocument();
  });

  // spec: sign-in / Every backend request has a verified person and role
  it("gives someone with one program Work only, and reads no runs for them", async () => {
    const view = open(person({ programs: { one: "admin" } }));
    expect(await screen.findByTestId("needs-all-programs")).toBeInTheDocument();
    expect(screen.queryByTestId("page")).not.toBeInTheDocument();
    expect(screen.queryByTestId("chat-input")).not.toBeInTheDocument();
    expect(screen.queryByTestId("global-status")).not.toBeInTheDocument();
    expect(started).not.toHaveBeenCalled();
    view.unmount();

    pageMock.route.id = "/work";
    open(person({ programs: { one: "admin" } }));
    expect(await screen.findByTestId("page")).toBeInTheDocument();
    expect(started).not.toHaveBeenCalled();
  });
});

// spec: sign-in / Sign-in is set up or switched off on purpose
it("says that sign-in is off, with no sign-out button", async () => {
  open(person({ all_programs: "admin" }, "off"));
  expect(await screen.findByTestId("sign-in-off")).toHaveTextContent("Sign-in is off");
  expect(screen.queryByTestId("sign-out")).not.toBeInTheDocument();
  expect(screen.getByTestId("page")).toBeInTheDocument();
});
