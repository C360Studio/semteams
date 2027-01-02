// @vitest-environment node
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { stripVTControlCharacters } from "node:util";
import { afterEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { resolveConfig } from "vite";

afterEach(() => vi.unstubAllEnvs());

describe("the Vite server without Caddy", () => {
  // `task dev` and `task dev:docker` open Vite's own port, where the page still
  // has to ask the backend who is signed in.
  //
  // spec: sign-in / Only a listed account gets a session
  it.each([
    ["backend.example:9000", "http://backend.example:9000"],
    ["", "http://localhost:8080"],
  ])("sends sign-in requests to BACKEND_HOST %j", async (host, target) => {
    vi.stubEnv("BACKEND_HOST", host);
    const config = await resolveConfig({ configFile: "vite.config.ts", logLevel: "silent" }, "serve");
    expect(config.server.proxy).toMatchObject({ "/auth": { target } });
  });

  // A callback's address holds the code and the state. This starts Vite as `task
  // dev` and as Dockerfile.dev start it, and reads everything that it prints.
  //
  // spec: sign-in / Sign-in trusts only a verified reply to this browser
  it.each([
    ["task dev", [], ""],
    ["task dev", [], "vite:proxy,vite:time"],
    ["dev:docker", ["--host", "0.0.0.0"], ""],
    ["dev:docker", ["--host", "0.0.0.0"], "vite:proxy,vite:time"],
  ])("%s %j prints no callback value with DEBUG=%j", { timeout: 30_000 }, async (_name, args, debug) => {
    const asked: string[] = [];
    const backend = createServer((request, response) => {
      asked.push(`${request.method} ${request.url}`);
      response.writeHead(request.url?.includes("refused") ? 403 : 303, { Location: "/work", "Set-Cookie": "s=1" }).end();
    });
    await new Promise<void>((resolve) => backend.listen(0, "127.0.0.1", resolve));
    onTestFinished(() => void backend.close());

    const vite = spawn(process.execPath, ["node_modules/vite/bin/vite.js", "dev", "--port", "0", ...args], {
      env: { ...process.env, DEBUG: debug, BACKEND_HOST: `127.0.0.1:${(backend.address() as AddressInfo).port}` },
    });
    onTestFinished(() => void vite.kill());
    let printed = "";
    for (const stream of [vite.stdout, vite.stderr]) {
      stream.on("data", (data: Buffer) => (printed += stripVTControlCharacters(data.toString())));
    }
    const port = await vi.waitFor(
      () => /Local: +http:\/\/localhost:(\d+)/.exec(printed)?.[1] ?? expect.fail(`Vite did not start:\n${printed}`),
      { timeout: 20_000 },
    );

    const callback = "/auth/callback?code=MARKED-CODE&state=MARKED-STATE";
    const ask = (path: string) => fetch(`http://localhost:${port}${path}`, { redirect: "manual" });
    const success = await ask(callback);
    expect([success.status, success.headers.get("location"), success.headers.get("set-cookie")]).toEqual([303, "/work", "s=1"]);
    expect((await ask(`${callback}&refused=yes`)).status).toBe(403);
    expect(asked).toEqual([`GET ${callback}`, `GET ${callback}&refused=yes`]);

    await new Promise((resolve) => {
      backend.close(resolve);
      backend.closeAllConnections();
    });
    expect((await ask(callback)).status).toBe(500);

    // The lines are there, so the output that was read is the one that matters.
    await vi.waitFor(() => expect(printed).toContain("http proxy error: /auth/callback"));
    if (debug) expect(printed.match(/vite:proxy \/auth\/callback/g)).toHaveLength(3);
    expect(printed).not.toContain("MARKED");
  });
});
