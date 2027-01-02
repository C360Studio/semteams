// @vitest-environment node
import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

// Every backend path that the browser code calls must be routed in each
// Caddyfile. A path that no `handle` block names goes to the UI server, and the
// page gets a 404 page instead of data.
//
// The check reads text and fails on an address it does not know: route it, or
// add it to notBackend with the reason.
// shortcut: it does not see an address built at run time, or a one-segment
// address in a file that never says fetch or EventSource. Resolve the arguments
// of the calls when the browser code needs either.

const caddyfiles = ["Caddyfile", "Caddyfile.dev", "Caddyfile.e2e"];

// Pages and server routes of the UI itself. /graph is a page too, but it stays
// out: /graph/triples is a backend path.
const servedByUI = /^\/(admin|api|work)(\/|$)/;

const notBackend = new Set([
  "/cancel", // a chat command
  "/ai/generate-flow", // nothing imports aiApi.ts, and no backend serves it
  "/ai/stream-generate-flow", // the same
  "/flows/", // messagesApi.ts, used only by RuntimePanel, which nothing imports
]);

type Route = { path: string; body: string };

/** The `handle` blocks that send a path to the backend. */
function backendRoutes(caddyfile: string): Route[] {
  return [...caddyfile.matchAll(/^\thandle (\/\S*) \{\n([\s\S]*?)^\t\}/gm)]
    .map(([, path, body]) => ({ path, body }))
    .filter(({ body }) => /^\t\treverse_proxy (\{\$(BACKEND|GRAPHQL)_HOST:backend:8080\}|backend:8080)( \{)?$/m.test(body));
}

/** Caddy's path match: exact, or a prefix when it ends in `*`. */
function routed(address: string, routes: Route[]): boolean {
  const matches = (asked: string) =>
    routes.some(({ path }) => (path.endsWith("*") ? asked.startsWith(path.slice(0, -1)) : asked === path));
  // "/teams-dispatch" is a base that the code adds a path to.
  return matches(address) || matches(`${address}/x`);
}

/** Backend addresses in one browser file, each cut at its first `${` or `?`. */
function addresses(source: string): string[] {
  const makesRequests = /\b(fetch|EventSource)\b/.test(source);
  return [...source.matchAll(/["'`](\/[A-Za-z][^"'`\s]*)/g)]
    .map(([, literal]) => literal)
    .filter((literal) => makesRequests || /^\/[^/]+\/./.test(literal))
    .map((literal) => literal.split(/\$\{|\?/, 1)[0])
    .filter((address) => !servedByUI.test(address) && !notBackend.has(address));
}

function unrouted(source: string, caddyfile: string): string[] {
  const routes = backendRoutes(caddyfile);
  return [...new Set(addresses(source))].filter((address) => !routed(address, routes));
}

const browserFiles = readdirSync("src", { recursive: true, encoding: "utf8" }).filter(
  (file) =>
    /\.(ts|svelte)$/.test(file) &&
    !/\.(test|spec)\.ts$|\.generated\.ts$|\.server\.ts$|\+server\.ts$|^tests\/|^lib\/server\//.test(file),
);

describe.each(caddyfiles)("%s", (name) => {
  const caddyfile = readFileSync(name, "utf8");

  // spec: runtime-composition / The proxy files route every backend path the browser calls
  it("routes every backend path the browser calls", () => {
    const missing = browserFiles.flatMap((file) =>
      unrouted(readFileSync(`src/${file}`, "utf8"), caddyfile).map((path) => `src/${file}: ${path}`),
    );
    expect(missing, `${name} sends these to the UI server`).toEqual([]);
  });

  // spec: runtime-composition / The proxy files route every backend path the browser calls
  it("sends GraphQL to the path the backend serves it on", () => {
    const graphql = backendRoutes(caddyfile).find(({ path }) => path === "/graphql");
    expect(graphql?.body).toMatch(/^\t\trewrite \* \/graph-gateway\/graphql$/m);
  });
});

// spec: runtime-composition / The proxy files route every backend path the browser calls
it.each(["Caddyfile", "Caddyfile.dev"])("%s opens only the message list of the message log", (name) => {
  const open = backendRoutes(readFileSync(name, "utf8")).filter(({ path }) => path.startsWith("/message-logger"));
  expect(open.map(({ path }) => path)).toEqual(["/message-logger/entries"]);
});

describe("the check itself", () => {
  const block = (path: string, to: string) => `\thandle ${path} {\n\t\treverse_proxy ${to}\n\t}\n`;
  const caddyfile = block("/loops/*", "{$BACKEND_HOST:backend:8080}") + block("/graph/triples", "backend:8080");

  // spec: runtime-composition / The proxy files route every backend path the browser calls
  it.each([
    ['fetch("/new/path")', ["/new/path"]],
    ['fetch("/new")', ["/new"]],
    ["request(`/new/${id}/x?limit=5`)", ["/new/"]],
    ['const BASE = "/new"; fetch(`${BASE}/x`)', ["/new"]],
    ['fetch("/graph")', ["/graph"]],
    ['fetch("/graph/triples?limit=5")', []],
    ['const BASE = "/loops"; fetch(`${BASE}/${id}`)', []],
    ['fetch("/api/work/items")', []],
    ['const command = "/research";', []],
  ])("reads %s", (source, expected) => {
    expect(unrouted(source, caddyfile)).toEqual(expected);
  });

  // spec: runtime-composition / The proxy files route every backend path the browser calls
  it("does not count a block that goes to the UI server", () => {
    expect(unrouted('fetch("/new/path")', block("/new/*", "{$UI_HOST:ui:3000}"))).toEqual(["/new/path"]);
  });
});
