// @vitest-environment node
import { afterEach, describe, expect, it, vi } from "vitest";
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
    expect(config.server.proxy).toEqual({ "/auth": target });
  });
});
