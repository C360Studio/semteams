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
  "/flows/x/runtime/messages", // messagesApi.ts, used only by RuntimePanel, which nothing imports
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
  return routes.some(({ path }) => (path.endsWith("*") ? address.startsWith(path.slice(0, -1)) : address === path));
}

/**
 * The addresses that one browser file asks for, as the proxy sees them: no
 * query, and "x" for each value filled in at run time. A constant counts as the
 * templates that extend it, and as itself when it is used alone or not at all.
 */
function addresses(source: string): string[] {
  const makesRequests = /\b(fetch|EventSource)\b/.test(source);
  const constant = /\bconst (\w+) = (["'`])(\/[A-Za-z][^"'`\s]*)\2/g;
  const constants = [...source.matchAll(constant)].map(([, name, , value]) => ({ name, value }));
  const rest = source.replace(constant, "");

  const literals = [...rest.matchAll(/["'`](\/[A-Za-z][^"'`\s]*)/g)].map(([, literal]) => literal);
  for (const { name, value } of constants) {
    const extended = [...rest.matchAll(new RegExp(`\\$\\{${name}\\}([^\`\\s]*)`, "g"))].map(([, suffix]) => value + suffix);
    const alone = new RegExp(`\\b${name}\\b`).test(rest.replaceAll(`\${${name}}`, ""));
    literals.push(...extended, ...(alone || extended.length === 0 ? [value] : []));
  }
  return literals
    .map((literal) => literal.replace(/\$\{[^}]*(\}|$)/g, "x").split("?", 1)[0])
    .filter((address) => makesRequests || /^\/[^/]+\/./.test(address))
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
  it("changes the path of GraphQL only, to the one the backend serves it on", () => {
    const changed = backendRoutes(caddyfile).filter(({ body }) => /^\t+(rewrite|uri|method)\b/m.test(body));
    expect(changed.map(({ path }) => path)).toEqual(["/graphql"]);
    expect(changed[0].body).toMatch(/^\t\trewrite \* \/graph-gateway\/graphql$/m);
  });
});

// spec: runtime-composition / The proxy files route every backend path the browser calls
it.each(["Caddyfile", "Caddyfile.dev"])("%s opens only the message list of the message log", (name) => {
  const open = backendRoutes(readFileSync(name, "utf8")).filter(({ path }) => path.startsWith("/message-logger"));
  expect(open.map(({ path }) => path)).toEqual(["/message-logger/entries"]);
});

// Operators call these, and no browser code does, so the first check misses them.
//
// spec: work-entities / A person can link two work entities
it.each(caddyfiles)("%s routes the work graph", (name) => {
  const routes = backendRoutes(readFileSync(name, "utf8"));
  const addresses = ["/work-graph/links", "/work-graph/observation"];
  expect(addresses.filter((address) => !routed(address, routes))).toEqual([]);
});

describe("the check itself", () => {
  const block = (path: string, to = "{$BACKEND_HOST:backend:8080}") => `\thandle ${path} {\n\t\treverse_proxy ${to}\n\t}\n`;

  // spec: runtime-composition / The proxy files route every backend path the browser calls
  it.each([
    // An address nobody routed.
    ['fetch("/new/path")', "/loops/*", ["/new/path"]],
    ['fetch("/new")', "/loops/*", ["/new"]],
    ["request(`/new/${id}/y?limit=5`)", "/loops/*", ["/new/x/y"]],
    ['fetch("/graph")', "/graph/triples", ["/graph"]],
    // A bare path and a route for its children only.
    ['fetch("/facts/all?limit=5")', "/facts/all/*", ["/facts/all"]],
    ['fetch("/facts/all?limit=5")', "/facts/all", []],
    ['const URL = "/facts/all"; fetch(q ? `${URL}?${q}` : URL)', "/facts/all/*", ["/facts/all"]],
    ['const URL = "/facts/all"; fetch(q ? `${URL}?${q}` : URL)', "/facts/all", []],
    // A path with something added and a route for its base only.
    ["fetch(`/pages/${id}?limit=5`)", "/pages/", ["/pages/x"]],
    ["fetch(`/pages/${id}?limit=5`)", "/pages/*", []],
    ['const BASE = "/old/pages"; fetch(`${BASE}/${encodeURIComponent(id)}?${q}`)', "/old/pages", ["/old/pages/x"]],
    ['const BASE = "/old/pages"; fetch(`${BASE}/${encodeURIComponent(id)}?${q}`)', "/old/pages/*", []],
    // A base used both ways needs both.
    ['const BASE = "/flow/all"; fetch(BASE); fetch(`${BASE}/${id}`)', "/flow/all", ["/flow/all/x"]],
    ['const BASE = "/flow/all"; fetch(BASE); fetch(`${BASE}/${id}`)', "/flow/all/*", ["/flow/all"]],
    ['export const BASE = "/flow/all";', "/flow/all/*", ["/flow/all"]],
    // Not a backend address.
    ['fetch("/api/work/items")', "/loops/*", []],
    ['const command = "/research";', "/loops/*", []],
  ])("reads %s against %s", (source, path, expected) => {
    expect(unrouted(source, block(path)).sort()).toEqual(expected);
  });

  // spec: runtime-composition / The proxy files route every backend path the browser calls
  it("does not count a block that goes to the UI server", () => {
    expect(unrouted('fetch("/new/path")', block("/new/*", "{$UI_HOST:ui:3000}"))).toEqual(["/new/path"]);
  });
});
