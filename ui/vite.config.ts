import type { IncomingMessage } from "node:http";
import { sveltekit } from "@sveltejs/kit/vite";
import { loadEnv } from "vite";
import type { ProxyOptions } from "vite";
import { defineConfig } from "vitest/config";

// Vite prints the address of a request that fails, and with DEBUG of every one,
// and a sign-in reply has its code and state there. Vite calls `bypass` before it
// prints anything, so from there on its request has no query. Only the request
// that goes to the backend gets the query back.
function signInProxy(backendHost: string): ProxyOptions {
  const addresses = new WeakMap<IncomingMessage, string>();
  return {
    target: `http://${backendHost}`,
    changeOrigin: true,
    bypass(request) {
      const address = request.url ?? "/";
      addresses.set(request, address);
      request.url = address.split("?", 1)[0];
    },
    configure(proxy) {
      proxy.on("proxyReq", (toBackend, request) => {
        toBackend.path = addresses.get(request) ?? toBackend.path;
      });
    },
  };
}

export default defineConfig(({ mode }) => ({
  plugins: [sveltekit()],
  server: {
    // Caddy normally sends these to the backend. On Vite's own port (`task dev`,
    // `task dev:docker`) the page must still learn who is signed in.
    proxy: { "/auth": signInProxy(loadEnv(mode, process.cwd(), "BACKEND_HOST").BACKEND_HOST || "localhost:8080") },
  },
  test: {
    include: ["src/**/*.{test,spec}.{js,ts}"],
    environment: "jsdom",
    globals: true,
    setupFiles: ["src/tests/setup.ts"],
    typecheck: {
      tsconfig: "./tsconfig.vitest.json",
    },
  },
  resolve: {
    conditions: ["browser"],
  },
}));
